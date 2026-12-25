package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

const (
	// Time allowed to write a message to the peer.
	writeWait = 10 * time.Second

	// Time allowed to read the next pong message from the peer.
	pongWait = 60 * time.Second

	// Send pings to peer with this period. Must be less than pongWait.
	pingPeriod = (pongWait * 9) / 10

	// 20MB maximum message size allowed from peer.
	maxMessageSize = 20971520
	maxQueuedBytes = 2 * maxMessageSize
)

var socketSlots = make(chan struct{}, 128)
var roomTokenPattern = regexp.MustCompile(`^[0-9a-zA-Z]{1,128}$`)
var clipboardTokenPattern = regexp.MustCompile(`^[0-9a-zA-Z]{32}$`)

var upgrader = websocket.Upgrader{
	ReadBufferSize:   1024,
	WriteBufferSize:  1024,
	HandshakeTimeout: writeWait,
	CheckOrigin:      checkOrigin,
}

func checkOrigin(r *http.Request) bool {
	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		// Native desktop clients do not send an Origin header.
		return true
	}
	if len(origins) != 1 {
		return false
	}
	origin, err := url.Parse(origins[0])
	return err == nil && (origin.Scheme == "http" || origin.Scheme == "https") &&
		origin.User == nil && origin.Path == "" && origin.RawQuery == "" &&
		origin.Fragment == "" && strings.EqualFold(origin.Host, r.Host)
}

// connection is a middleman between the websocket connection and the hub.
type connection struct {
	// The websocket connection.
	ws        *websocket.Conn
	browser   bool
	clipboard bool

	// Buffered channel of outbound messages.
	send        chan []byte
	queuedBytes atomic.Int64
}

// readPump pumps messages from the websocket connection to the hub.
func (s subscription) readPump() {
	c := s.conn
	defer func() {
		h.unregister <- s
		_ = c.ws.Close()
		<-socketSlots
	}()
	c.ws.SetReadLimit(maxMessageSize)
	if err := c.ws.SetReadDeadline(time.Now().Add(pongWait)); err != nil {
		return
	}
	c.ws.SetPongHandler(func(string) error {
		return c.ws.SetReadDeadline(time.Now().Add(pongWait))
	})
	nextMessage := time.Now()
	for {
		messageType, msg, err := c.ws.ReadMessage()
		if err != nil {
			return
		}
		now := time.Now()
		// Allow short bursts while bounding sustained parsing and fan-out work.
		if nextMessage.After(now.Add(time.Second)) {
			return
		}
		if nextMessage.Before(now) {
			nextMessage = now
		}
		nextMessage = nextMessage.Add(100 * time.Millisecond)
		if messageType == websocket.TextMessage {
			h.broadcast <- message{msg, s.room, c}
		}
	}
}

// write writes a message with the given message type and payload.
func (c *connection) write(mt int, payload []byte) error {
	if err := c.ws.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
		return err
	}
	return c.ws.WriteMessage(mt, payload)
}

// writePump pumps messages from the hub to the websocket connection.
func (s *subscription) writePump() {
	c := s.conn
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.ws.Close()
		for message := range c.send {
			releaseMessage(c, message)
		}
	}()
	for {
		select {
		case message, ok := <-c.send:
			if !ok {
				_ = c.write(websocket.CloseMessage, nil)
				return
			}
			err := c.write(websocket.TextMessage, message)
			releaseMessage(c, message)
			if err != nil {
				return
			}
		case <-ticker.C:
			if err := c.write(websocket.PingMessage, []byte{}); err != nil {
				return
			}
		}
	}
}

// serveWs handles websocket requests from the peer.
func serveWs(w http.ResponseWriter, r *http.Request, room string, clipboard bool) {
	browser := len(r.Header.Values("Origin")) != 0
	if clipboard && browser {
		http.Error(w, "Clipboard pairing requires a desktop client", http.StatusForbidden)
		return
	}
	select {
	case socketSlots <- struct{}{}:
	default:
		http.Error(w, "Too many WebSocket connections", http.StatusServiceUnavailable)
		return
	}
	ws, err := upgrader.Upgrade(w, r, nil)

	if err != nil {
		<-socketSlots
		return
	}
	if room == "" {
		// Put the token in the first frame so it does not appear in request URLs.
		ws.SetReadLimit(512)
		if err := ws.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
			_ = ws.Close()
			<-socketSlots
			return
		}
		messageType, data, err := ws.ReadMessage()
		var auth struct {
			Token string `json:"token"`
		}
		tokenPattern := roomTokenPattern
		if clipboard {
			tokenPattern = clipboardTokenPattern
		}
		if err != nil || messageType != websocket.TextMessage ||
			json.Unmarshal(data, &auth) != nil || !tokenPattern.MatchString(auth.Token) {
			_ = ws.Close()
			<-socketSlots
			return
		}
		room = auth.Token
		if clipboard {
			room = "clipboard:" + room
		}
	}
	c := &connection{
		send:      make(chan []byte, 8),
		ws:        ws,
		browser:   browser,
		clipboard: clipboard,
	}
	s := subscription{c, room}
	h.register <- s
	go s.writePump()
	go s.readPump()
}

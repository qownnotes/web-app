package main

import (
	"crypto/rand"
	"encoding/json"
	"sync/atomic"
	"time"
)

const maxRoomConnections = 32

var relayQueuedBytes atomic.Int64

type pendingInsert struct {
	sender    *connection
	requestID string
	expires   time.Time
}

type message struct {
	data   []byte
	room   string
	sender *connection
}

type subscription struct {
	conn *connection
	room string
}

// hub maintains the set of active connections and broadcasts messages to the
// connections.
type hub struct {
	// Registered connections.
	rooms map[string]map[*connection]bool

	// Connection names keyed by connection pointer.
	connectionNames map[*connection]string
	pendingInserts  map[*connection]map[string]pendingInsert

	// Inbound messages from the connections.
	broadcast chan message

	// Register requests from the connections.
	register chan subscription

	// Unregister requests from connections.
	unregister chan subscription
}

var h = hub{
	broadcast:       make(chan message),
	register:        make(chan subscription),
	unregister:      make(chan subscription),
	rooms:           make(map[string]map[*connection]bool),
	connectionNames: make(map[*connection]string),
	pendingInserts:  make(map[*connection]map[string]pendingInsert),
}

func (h *hub) run() {
	for {
		select {
		case s := <-h.register:
			connections := h.rooms[s.room]
			if connections == nil {
				connections = make(map[*connection]bool)
				h.rooms[s.room] = connections
			}
			limit := maxRoomConnections
			if s.conn.clipboard {
				limit = 2
			}
			if len(connections) >= limit {
				close(s.conn.send)
				_ = s.conn.ws.Close()
				continue
			}
			connections[s.conn] = true
			if s.conn.clipboard {
				h.notifyClipboardPair(s.room)
			}

		case s := <-h.unregister:
			h.remove(s.room, s.conn)
		case m := <-h.broadcast:
			h.handleMessage(m)
		}
	}
}

func (h *hub) remove(room string, c *connection) {
	connections := h.rooms[room]
	if !connections[c] {
		return
	}
	delete(connections, c)
	delete(h.connectionNames, c)
	delete(h.pendingInserts, c)
	close(c.send)
	_ = c.ws.Close()
	if len(connections) == 0 {
		delete(h.rooms, room)
	} else if c.clipboard {
		h.notifyClipboardPair(room)
	}
}

func (h *hub) notifyClipboardPair(room string) {
	connections := h.rooms[room]
	for c := range connections {
		data := []byte(`{"command":"clipboardPairReady","ready":false}`)
		if len(connections) == 2 {
			data = []byte(`{"command":"clipboardPairReady","ready":true}`)
		}
		h.send(room, c, data)
	}
}

func (h *hub) handleMessage(m message) {
	connections := h.rooms[m.room]
	if !connections[m.sender] {
		return
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(m.data, &fields); err != nil {
		// Older desktops send a text heartbeat. WebSocket pings handle liveness.
		return
	}
	var command string
	if err := json.Unmarshal(fields["command"], &command); err != nil {
		return
	}
	if m.sender.clipboard {
		if command == "insertIntoClipboard" && len(connections) == 2 {
			// Canonicalize objects so clients see the command inspected above.
			data, err := json.Marshal(fields)
			if err == nil && len(data) <= maxMessageSize {
				for c := range connections {
					if c != m.sender {
						h.send(m.room, c, data)
					}
				}
			}
		}
		return
	}
	switch command {
	case "register":
		var name string
		if err := json.Unmarshal(fields["connectionName"], &name); err == nil && len(name) <= 256 {
			h.connectionNames[m.sender] = name
		}
	case "getConnectedDevices":
		names := make([]string, 0, len(connections))
		for c := range connections {
			if name := h.connectionNames[c]; name != "" {
				names = append(names, name)
			}
		}
		response := struct {
			Command string   `json:"command"`
			Devices []string `json:"devices"`
		}{Command: "connectedDevices", Devices: names}
		data, err := json.Marshal(response)
		if err == nil {
			h.send(m.room, m.sender, data)
		}
	case "insertFile":
		h.forwardInsert(m, fields)
	case "confirmInsert":
		if !m.sender.browser {
			h.confirmInsert(m, fields)
		}
	}
}

func (h *hub) outstandingInserts(room string, c *connection) map[string]pendingInsert {
	pending := h.pendingInserts[c]
	now := time.Now()
	for id, insert := range pending {
		if !h.rooms[room][insert.sender] || !now.Before(insert.expires) {
			delete(pending, id)
		}
	}
	return pending
}

func (h *hub) forwardInsert(m message, fields map[string]json.RawMessage) {
	var requestID string
	if err := json.Unmarshal(fields["transferId"], &requestID); err != nil || len(requestID) > 64 {
		requestID = ""
	}
	id := rand.Text()
	fields["transferId"], _ = json.Marshal(id)
	data, err := json.Marshal(fields)
	if err != nil || len(data) > maxMessageSize {
		return
	}
	expires := time.Now().Add(2 * time.Minute)
	for c := range h.rooms[m.room] {
		if c == m.sender || c.browser {
			continue
		}
		pending := h.outstandingInserts(m.room, c)
		if len(pending) >= 8 || !h.send(m.room, c, data) {
			continue
		}
		if pending == nil {
			pending = make(map[string]pendingInsert)
			h.pendingInserts[c] = pending
		}
		pending[id] = pendingInsert{m.sender, requestID, expires}
	}
}

func (h *hub) confirmInsert(m message, fields map[string]json.RawMessage) {
	pending := h.outstandingInserts(m.room, m.sender)
	var id string
	if err := json.Unmarshal(fields["transferId"], &id); err != nil && len(pending) == 1 {
		// Older desktops send a receipt without an ID or a result.
		for onlyID := range pending {
			id = onlyID
		}
	}
	insert, ok := pending[id]
	if !ok {
		return
	}
	delete(pending, id)
	response := struct {
		Command    string `json:"command"`
		TransferID string `json:"transferId"`
		Inserted   *bool  `json:"inserted,omitempty"`
	}{Command: "confirmInsert", TransferID: insert.requestID}
	if _, hasID := fields["transferId"]; hasID {
		if err := json.Unmarshal(fields["inserted"], &response.Inserted); err != nil {
			return
		}
	}
	if data, err := json.Marshal(response); err == nil {
		h.send(m.room, insert.sender, data)
	}
}

func (h *hub) send(room string, c *connection, data []byte) bool {
	size := int64(len(data))
	if c.queuedBytes.Load()+size > maxQueuedBytes {
		h.remove(room, c)
		return false
	}
	if relayQueuedBytes.Load()+size > 128*1024*1024 {
		return false
	}
	c.queuedBytes.Add(size)
	relayQueuedBytes.Add(size)
	select {
	case c.send <- data:
		return true
	default:
		releaseMessage(c, data)
		h.remove(room, c)
		return false
	}
}

func releaseMessage(c *connection, data []byte) {
	size := int64(len(data))
	c.queuedBytes.Add(-size)
	relayQueuedBytes.Add(-size)
}

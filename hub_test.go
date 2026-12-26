package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

var startTestHub sync.Once

func TestDesktopImageTransfer(t *testing.T) {
	startTestHub.Do(func() { go h.run() })
	server := httptest.NewServer(newRouter())
	defer server.Close()

	for _, mode := range []string{"legacy", "updated"} {
		t.Run(mode, func(t *testing.T) {
			room := "testRoom" + mode
			desktop := dialSocket(t, server.URL, "/ws/"+room, "")
			sendJSON(
				t,
				desktop,
				map[string]string{"command": "register", "connectionName": "Desktop"},
			)
			sendJSON(t, desktop, map[string]string{"command": "getConnectedDevices"})
			var devices struct {
				Command string
				Devices []string
			}
			readJSON(t, desktop, &devices)
			if devices.Command != "connectedDevices" ||
				!slices.Equal(devices.Devices, []string{"Desktop"}) {
				t.Fatalf("unexpected device list: %+v", devices)
			}

			browser := dialSocket(t, server.URL, "/ws", server.URL)
			sendJSON(t, browser, map[string]string{"token": room})
			sendJSON(t, browser, map[string]string{
				"command":    "insertFile",
				"transferId": "browser-request",
				"file":       "data:image/png;base64,AA==",
			})
			var upload struct {
				Command    string
				TransferID string
				File       string
			}
			readJSON(t, desktop, &upload)
			if upload.Command != "insertFile" || upload.TransferID == "" ||
				upload.File != "data:image/png;base64,AA==" {
				t.Fatalf("unexpected upload: %+v", upload)
			}

			reply := map[string]any{"command": "confirmInsert"}
			if mode == "updated" {
				reply["transferId"] = upload.TransferID
				reply["inserted"] = true
			}
			sendJSON(t, desktop, reply)
			var receipt struct {
				Command    string
				TransferID string
				Inserted   *bool
			}
			readJSON(t, browser, &receipt)
			if receipt.Command != "confirmInsert" || receipt.TransferID != "browser-request" {
				t.Fatalf("unexpected receipt: %+v", receipt)
			}
			if (mode == "legacy" && receipt.Inserted != nil) ||
				(mode == "updated" && (receipt.Inserted == nil || !*receipt.Inserted)) {
				t.Fatalf("unexpected insert result: %v", receipt.Inserted)
			}
		})
	}
}

func TestClipboardPair(t *testing.T) {
	startTestHub.Do(func() { go h.run() })
	server := httptest.NewServer(newRouter())
	defer server.Close()

	const token = "TestClipboardPairToken2026ABCDEF"
	first := dialSocket(t, server.URL, "/ws/clipboard-pair", "")
	sendJSON(t, first, map[string]string{"token": token})
	checkClipboardReady(t, first, false)

	second := dialSocket(t, server.URL, "/ws/clipboard-pair", "")
	sendJSON(t, second, map[string]string{"token": token})
	checkClipboardReady(t, first, true)
	checkClipboardReady(t, second, true)

	payload := map[string]string{
		"command": "insertIntoClipboard", "mimeType": "text/plain", "content": "paired text",
	}
	sendJSON(t, first, payload)
	var clipboard map[string]string
	readJSON(t, second, &clipboard)
	if clipboard["command"] != payload["command"] || clipboard["content"] != payload["content"] {
		t.Fatalf("unexpected clipboard message: %+v", clipboard)
	}
	_ = second.Close()
	checkClipboardReady(t, first, false)

	// Photo rooms still list legacy desktops after clipboard pairing is enabled.
	legacy := dialSocket(t, server.URL, "/ws/"+token, "")
	sendJSON(t, legacy, map[string]string{"command": "getConnectedDevices"})
	var devices struct{ Command string }
	readJSON(t, legacy, &devices)
	if devices.Command != "connectedDevices" {
		t.Fatalf("unexpected legacy response: %+v", devices)
	}
}

func TestPhotoRoomKeepsClipboardSeparate(t *testing.T) {
	startTestHub.Do(func() { go h.run() })
	server := httptest.NewServer(newRouter())
	defer server.Close()

	const room = "/ws/testPhotoRoom"
	sender := dialSocket(t, server.URL, room, "")
	receiver := dialSocket(t, server.URL, room, "")
	deviceListRequest := map[string]string{"command": "getConnectedDevices"}
	var response struct{ Command string }
	sendJSON(t, receiver, deviceListRequest)
	readJSON(t, receiver, &response)

	sendJSON(t, sender, map[string]string{
		"command": "insertIntoClipboard", "mimeType": "text/plain", "content": "example text",
	})
	// The response confirms the relay has already handled the preceding message.
	sendJSON(t, sender, deviceListRequest)
	readJSON(t, sender, &response)

	sendJSON(t, receiver, deviceListRequest)
	readJSON(t, receiver, &response)
	if response.Command != "connectedDevices" {
		t.Fatalf("unexpected photo room message: %+v", response)
	}
}

func checkClipboardReady(t *testing.T, socket *websocket.Conn, ready bool) {
	t.Helper()
	var status struct {
		Command string
		Ready   bool
	}
	readJSON(t, socket, &status)
	if status.Command != "clipboardPairReady" || status.Ready != ready {
		t.Fatalf("unexpected clipboard status: %+v", status)
	}
}

func dialSocket(t *testing.T, server, path, origin string) *websocket.Conn {
	t.Helper()
	headers := make(http.Header)
	if origin != "" {
		headers.Set("Origin", origin)
	}
	socket, _, err := websocket.DefaultDialer.Dial(
		"ws"+strings.TrimPrefix(server, "http")+path,
		headers,
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = socket.Close() })
	return socket
}

func sendJSON(t *testing.T, socket *websocket.Conn, data any) {
	t.Helper()
	if err := socket.SetWriteDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := socket.WriteJSON(data); err != nil {
		t.Fatal(err)
	}
}

func readJSON(t *testing.T, socket *websocket.Conn, data any) {
	t.Helper()
	if err := socket.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := socket.ReadJSON(data); err != nil {
		t.Fatal(err)
	}
}

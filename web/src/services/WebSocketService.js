class WebSocketService {
  init() {
    this.readToken();

    this.close();
    if (!/^[0-9a-zA-Z]{1,128}$/.test(window.token)) {
      return;
    }

    const token = window.token;
    const url = new URL("/ws", window.location.href);
    if (url.protocol === "https:") {
      url.protocol = "wss:";
    } else if (
      url.protocol === "http:" &&
      ["localhost", "127.0.0.1", "[::1]"].includes(url.hostname)
    ) {
      url.protocol = "ws:";
    } else {
      return;
    }

    const socket = new WebSocket(url);
    window.ws = socket;
    socket.onopen = () => {
      if (window.ws !== socket) {
        return;
      }
      socket.send(JSON.stringify({ token }));
      const connectionName = this.readConnectionName() || "QOwnNotes Web App";
      socket.send(
        JSON.stringify({
          command: "register",
          connectionName: connectionName,
        }),
      );
    };

    socket.onclose = () => {
      if (window.ws === socket) {
        delete window.ws;
      }
    };

    socket.onmessage = (e) => {
      if (window.ws !== socket) {
        return;
      }
      let m;
      try {
        m = JSON.parse(e.data);
      } catch {
        return;
      }

      switch (m?.command) {
        case "confirmInsert": {
          const event = new CustomEvent("insert-confirmed", { detail: m });
          window.dispatchEvent(event);
          break;
        }
        case "connectedDevices": {
          const event = new CustomEvent("connected-devices-updated", {
            detail: m.devices,
          });
          window.dispatchEvent(event);
          break;
        }
      }
    };
  }

  close() {
    if (window.ws) {
      window.ws.close();
      delete window.ws;
    }
  }

  readToken() {
    return (window.token = window.localStorage.getItem("token") || "");
  }

  updateToken(token) {
    token = (token || "").trim();

    if (window.token === token) {
      return;
    }

    window.localStorage.setItem("token", token);
    window.token = token;
    this.init();
  }

  readConnectionName() {
    return window.localStorage.getItem("connectionName") || "";
  }

  updateConnectionName(name) {
    window.localStorage.setItem("connectionName", name.trim());
  }

  isOpen() {
    return window.ws && window.ws.readyState === WebSocket.OPEN;
  }

  requestConnectedDevices() {
    if (!this.isOpen()) {
      return;
    }
    window.ws.send(JSON.stringify({ command: "getConnectedDevices" }));
  }
}

export default new WebSocketService();

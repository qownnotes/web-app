import WebSocketService from "@/services/WebSocketService";

class SendFilesService {
  send(file, transferId, retry = 0, token = WebSocketService.readToken()) {
    if (!token || token !== window.token) {
      return;
    }
    if (!window.ws) {
      WebSocketService.init();
    }

    if (!WebSocketService.isOpen()) {
      // try a maximum of 5 times to connect
      if (retry < 5) {
        setTimeout(() => {
          this.send(file, transferId, retry + 1, token);
        }, 1000);
      }

      return;
    }

    const socket = window.ws;
    const reader = new FileReader();

    reader.onerror = () => {
      console.error("Reader error", reader.error);
    };

    reader.onload = (e) => {
      if (window.ws !== socket || socket.readyState !== WebSocket.OPEN) {
        return;
      }
      const data = {
        command: "insertFile",
        transferId,
        file: e.target.result,
        size: file.size,
        name: file.name,
      };

      socket.send(JSON.stringify(data));
    };

    reader.readAsDataURL(file);
  }
}

export default new SendFilesService();

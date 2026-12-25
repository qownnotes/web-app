<template>
  <v-container>
    <v-row class="text-center">
      <v-col cols="12">
        <v-btn
          :loading="sending"
          :disabled="sending"
          v-if="allowSendButton"
          color="blue-grey"
          class="ma-2"
          icon="mdi-cloud-upload"
          size="large"
          v-on:click="sendFile"
        >
        </v-btn>
      </v-col>
    </v-row>
  </v-container>
</template>

<script>
import SendService from "../services/SendFilesService";
import WebSocketService from "@/services/WebSocketService";

export default {
  name: "SendImage",

  data: () => ({
    sending: false,
    allowSendButton: false,
    insertConfirmationTimeoutTimer: null,
    transferId: null,
    sendToken: null,
  }),
  methods: {
    sendFile() {
      this.sending = true;
      this.sendToken = WebSocketService.readToken();
      const event = new CustomEvent("retrieve-image");
      window.dispatchEvent(event);
    },
  },
  mounted() {
    window.addEventListener("insert-confirmed", ({ detail }) => {
      if (!this.transferId || detail.transferId !== this.transferId) {
        return;
      }
      clearTimeout(this.insertConfirmationTimeoutTimer);
      this.transferId = null;
      this.sending = false;
      if (detail.inserted !== true) {
        window.dispatchEvent(
          new CustomEvent("warning", {
            detail:
              detail.inserted === false
                ? "The receiving device did not insert the image."
                : "The receiving device replied but could not report whether it inserted the image.",
          }),
        );
      }
    });

    window.addEventListener("image-loaded", () => {
      this.allowSendButton = true;
    });

    window.addEventListener("image-removed", () => {
      this.allowSendButton = false;
    });

    window.addEventListener("send-retrieved-file", () => {
      if (this.sendToken !== WebSocketService.readToken()) {
        this.sending = false;
        return;
      }
      this.transferId = crypto.randomUUID();
      SendService.send(window.file, this.transferId, 0, this.sendToken);

      this.insertConfirmationTimeoutTimer = setTimeout(() => {
        this.sending = false;
        this.transferId = null;
        const event = new CustomEvent("warning", {
          detail:
            "We did not get a file insert confirmation after 15sec. " +
            "Is the QOwnNotes desktop application running and using the same security token?",
        });
        window.dispatchEvent(event);
      }, 15000);
    });
  },
  beforeMount() {
    WebSocketService.init();
  },
  beforeUnmount() {
    WebSocketService.close();
  },
};
</script>

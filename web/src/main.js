import { createApp } from "vue";
import App from "./App.vue";
import vuetify from "./plugins/vuetify";
import { QrcodeStream, QrcodeDropZone, QrcodeCapture } from "vue-qrcode-reader";
import "./registerServiceWorker";

const app = createApp(App);

// Register vue-qrcode-reader components globally
app.component("QrcodeStream", QrcodeStream);
app.component("QrcodeDropZone", QrcodeDropZone);
app.component("QrcodeCapture", QrcodeCapture);

app.use(vuetify);

app.mount("#app");

// The Approvals block in a page: how many requests wait for the person and
// how many of theirs are open, and a way into the app.
import { connect } from "./leafen-app-sdk.js";
import { nameScreen } from "./screen-words.js";
import { applyTheme, element as h, wordsFor } from "./i18n.js";

const app = await connect();
const w = wordsFor(app.context);
applyTheme(app);
nameScreen(app.context, w.title);
const root = document.getElementById("app");
try {
  // The numbers the worker counts, whatever the lists behind them hold.
  const { output } = await app.action("overview");
  root.replaceChildren(
    h("section", { class: "counts" },
      h("div", { class: "count", "data-block-waiting": true }, h("b", {}, String(output.waitingCount)), h("span", {}, w.blockWaiting)),
      h("div", { class: "count", "data-block-open": true }, h("b", {}, String(output.mineWaiting)), h("span", {}, w.blockMine))),
    h("button", { class: "secondary", type: "button", on: { click: () => void app.navigate("waiting") } }, w.open));
} catch {
  root.replaceChildren(h("p", { class: "status" }, w.failed));
}

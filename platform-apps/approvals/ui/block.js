// The Approvals block in a page: how many requests wait for the person and
// how many of theirs are open, and a way into the app.
import { openApp, resize, run } from "./leafen.js";
import { h, w } from "./parts.js";

const root = document.getElementById("app");
try {
  // The numbers alone, whatever the lists behind them hold.
  const { waitingForPerson, sentWaiting } = await run("summary");
  root.replaceChildren(
    h("section", { class: "counts" },
      h("div", { class: "count", "data-block-waiting": true }, h("b", {}, String(waitingForPerson)), h("span", {}, w.blockWaiting)),
      h("div", { class: "count", "data-block-open": true }, h("b", {}, String(sentWaiting)), h("span", {}, w.blockMine))),
    h("button", { class: "secondary", type: "button", on: { click: openApp } }, w.open));
} catch {
  root.replaceChildren(h("p", { class: "status" }, w.failed));
}
resize(Math.max(64, Math.ceil(document.body.getBoundingClientRect().height)));

// The Approvals block in a page: how many requests wait for the person and
// how many of theirs are open, and a way into the app.
import { openApp, recall, remember, resize, run } from "./leafen.js";
import { h, w } from "./parts.js";

const root = document.getElementById("app");
function draw({ waitingForPerson, sentWaiting }) {
  root.replaceChildren(
    h("section", { class: "counts" },
      h("div", { class: "count", "data-block-waiting": true }, h("b", {}, String(waitingForPerson)), h("span", {}, w.blockWaiting)),
      h("div", { class: "count", "data-block-open": true }, h("b", {}, String(sentWaiting)), h("span", {}, w.blockMine))),
    h("button", { class: "secondary", type: "button", on: { click: openApp } }, w.open));
  fit();
}
const fit = () => resize(Math.max(64, Math.ceil(document.body.getBoundingClientRect().height)));

// The numbers alone, whatever the lists behind them hold: as they last were here at once, then as they are read.
const reading = run("summary").then((summary) => ({ summary }), () => ({}));
const last = await recall("summary");
if (last) draw(last);
const { summary } = await reading;
if (summary) {
  draw(summary);
  void remember("summary", summary);
} else {
  root.replaceChildren(h("p", { class: "status" }, w.failed));
  fit();
}

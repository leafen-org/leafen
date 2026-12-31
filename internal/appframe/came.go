package appframe

// Came is Leafen's own script that runs first in an app's page, before any of
// the app's: the page around a frame can't tell a page that came from the one
// a browser shows in place of one that didn't — Chrome says that either
// loaded, Safari and Firefox say nothing of the second —, nor hears that a
// script written in the page was lost on its way, which leaves a screen drawn
// that nothing in it answers. So the page says that it is here, and where, as
// { leafen: "page", at }; each script and style sheet of its own that didn't
// come, as { leafen: "missed", file }; and that it has loaded, with whatever
// of it came, as { leafen: "whole" }. A script whose own imports didn't come
// fails as one that didn't itself, and which import it was the page's links
// for them say (ModulesAhead).
//
// A page of the app's that its person leaves for another says so as it goes,
// as { leafen: "leaves", to }: where the link they pressed leads, "" where the
// app's own code went, which no page is told of. What comes next may have no
// script to say anything — a picture, or a file of words —, as the browser's
// own page for one that didn't come has none.
//
// The page around asks the server which of them the app has and opens the
// screen again once they can be had (shared-web/src/frameCame.ts).
var Came = []byte(`// Leafen: the page around this app's is told that the page came, and which of its scripts and styles didn't.
(() => {
  const around = window.parent;
  if (around === window) return;
  const tell = (message) => { try { around.postMessage(message, "*"); } catch {} };
  tell({ leafen: "page", at: location.href });
  // The link pressed last, where it leads out of this page: the browser goes there once every listener let it.
  let pressed = null;
  const leads = ({ event, link }) => !event.defaultPrevented && !link.download && ["", "_self"].includes(link.target) && link.href.split("#")[0] !== location.href.split("#")[0];
  addEventListener("click", (event) => {
    const link = event.composedPath().find((each) => each.localName === "a" || each.localName === "area");
    pressed = link && typeof link.href === "string" && link.href ? { event, link } : null;
  }, true);
  // Told as it is asked whether it may go, for as it goes the page around hears it from nobody. One that stays after all said nothing wrong: nothing loads.
  addEventListener("beforeunload", () => {
    tell({ leafen: "leaves", to: pressed && leads(pressed) ? pressed.link.href : "" });
    pressed = null;
  });
  // The page around opens it anew where it is: its address with a "#" in it, given to the frame, would only scroll it there.
  addEventListener("message", (event) => {
    if (event.source === window.parent && event.data?.leafen === "anew") location.reload();
  });
  addEventListener("error", ({ target }) => {
    const linked = target instanceof HTMLLinkElement && ["stylesheet", "modulepreload"].some((rel) => target.relList.contains(rel));
    const file = target instanceof HTMLScriptElement ? target.src : linked ? target.href : "";
    if (file) tell({ leafen: "missed", file });
  }, true);
  addEventListener("load", () => tell({ leafen: "whole" }), { once: true });
})();
`)

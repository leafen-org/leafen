package appframe

// Presses is Leafen's own script that runs first in an app's page, after the
// others: the page around a frame sees no press in it — not in Chrome, which
// draws the frame in a process of its own —, and so can't tell the person's
// going into the app from the app's code taking the focus while they write
// beside it, nor a press in the app from one on Leafen's own page
// (shared-web/src/framePresses.ts). So the page is told of each press and each
// key the browser says is the person's (isTrusted), and is answered whether one
// stands: the browser counts those of this page and of the frames within it,
// and none of the page around. All of it goes on a channel the app's own code
// never holds: its end is handed to the page around before any of the app's
// code runs, and what tells, and what the browser is asked by, are taken before
// the app could put its own in their place. As the page goes, for another of
// the app's, it says so; the next one hands a channel of its own. A page the
// browser kept as the person went elsewhere, and shows again as they come back
// (Back and Forward), is the very one that said it went: it says it is here.
//
// Not every key is one a person asks for something by. Shift and its like, the
// keys that change what a keyboard writes, those of the sound or the screen do
// nothing in a page by themselves; and one still held may have been pressed on
// the page around, and closed a window there. A browser lets a press stand for
// some of them all the same — Chrome for the key between Korean and English and
// for a held one, Safari for Shift too —, so the page is told of one while a
// press stands (idle): what stands then may be by that key alone
// (framePresses.ts idles).
var Presses = []byte(`// Leafen: the page around this app's is told of the person's presses in it.
(() => {
  if (window.parent === window) return;
  const { port1, port2 } = new MessageChannel();
  const tell = port1.postMessage.bind(port1), now = performance.now.bind(performance), activation = navigator.userActivation;
  const read = activation && Object.getOwnPropertyDescriptor(Object.getPrototypeOf(activation), "isActive")?.get?.bind(activation);
  const { apply } = Reflect, { getOwnPropertyDescriptor: of } = Object, about = (name) => of(KeyboardEvent.prototype, name).get;
  const keyOf = about("key"), repeats = about("repeat"), acts = { __proto__: null };
  // The keys with a name that count; every other name's is idle, and what a key writes is no name.
  for (const key of ["Enter", "Tab", "Backspace", "Delete", "Insert", "Clear", "ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight", "Home", "End", "PageUp", "PageDown", "ContextMenu",
    "Copy", "Cut", "Paste", "Undo", "Redo", "Find", "Select", "Help", "Accept", "Execute", "Again", "Dead", "Process", "Unidentified", "Separator"]) acts[key] = true;
  for (let n = 1; n < 25; n++) acts["F" + n] = true;
  // The key held down since it was pressed here.
  let held = null;
  const keyed = (event) => {
    let key, repeat;
    // An event named so that is no key's, as a browser filling a form in makes, is none.
    try { key = apply(keyOf, event, []); repeat = apply(repeats, event, []); } catch { return ""; }
    if (!event.isTrusted || key === "Escape") return "";
    const counts = !(key.length > 1 && key[0] >= "A" && key[0] <= "Z") || key in acts;
    if (repeat) return counts && held === key ? "key" : "idle";
    held = counts ? key : null;
    return counts ? "key" : "idle";
  };
  let last = -Infinity;
  const stands = read ?? (() => now() - last < 5000);
  // Asked whether a press stands, by a number, it answers by the same; asked whether it is there, that it is.
  port1.onmessage = ({ data }) => tell(typeof data === "number" ? [data, stands()] : "here");
  window.parent.postMessage({ leafen: "presses" }, "*", [port2]);
  const says = (word) => { last = now(); tell(word); };
  for (const kind of ["pointerdown", "mousedown", "touchstart", "click"]) {
    addEventListener(kind, (event) => { if (event.isTrusted) says("press"); }, { capture: true, passive: true });
  }
  addEventListener("keydown", (event) => {
    const word = keyed(event);
    if (word === "key") says(word);
    else if (word && stands()) tell(word);
  }, { capture: true, passive: true });
  addEventListener("keyup", (event) => { try { if (event.isTrusted && apply(keyOf, event, []) === held) held = null; } catch { held = null; } }, { capture: true, passive: true });
  addEventListener("blur", (event) => { if (event.target === window) held = null; }, { capture: true, passive: true });
  addEventListener("pagehide", (event) => { if (event.isTrusted) tell("gone"); }, true);
  addEventListener("pageshow", (event) => {
    if (!event.isTrusted || !event.persisted) return;
    held = null;
    last = -Infinity;
    tell("here");
  }, true);
})();
`)

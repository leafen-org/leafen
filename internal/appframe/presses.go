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
// A press is told of as often as the browser tells of it — as the pointer goes
// down, as the mouse does, and as it was a click —, so its first word comes with
// another, that it is one more (new): by that the page around knows how many
// were made, and has a press open one page and no more (appPress.ts). A key held
// down is one. A click by itself is told of only where nothing stood before it
// and a press does by the browser's word: an app's code can have the browser
// make one, of what a label is of, and whoever has the screen read out presses
// with the mouse's words before it.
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
  const keyOf = about("key"), repeats = about("repeat"), codeOf = about("code"), acts = { __proto__: null }, idles = { __proto__: null };
  // The keys with a name that count; every other name's is idle, and what a key writes is no name.
  for (const key of ["Enter", "Tab", "Backspace", "Delete", "Insert", "Clear", "ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight", "Home", "End", "PageUp", "PageDown", "ContextMenu",
    "Copy", "Cut", "Paste", "Undo", "Redo", "Find", "Select", "Help", "Accept", "Execute", "Again", "Dead", "Process", "Unidentified", "Separator"]) acts[key] = true;
  for (let n = 1; n < 25; n++) acts["F" + n] = true;
  // Every key is named "Process" while a word is being composed: these, by where they stand, ask for nothing then either.
  for (const code of ["ShiftLeft", "ShiftRight", "ControlLeft", "ControlRight", "AltLeft", "AltRight", "MetaLeft", "MetaRight", "CapsLock", "Escape",
    "Lang1", "Lang2", "Lang3", "Lang4", "Lang5", "Convert", "NonConvert", "KanaMode"]) idles[code] = true;
  // The key held down since it was pressed here.
  let held = null;
  const keyed = (event) => {
    let key, repeat, code;
    // An event named so that is no key's, as a browser filling a form in makes, is none.
    try { key = apply(keyOf, event, []); repeat = apply(repeats, event, []); code = apply(codeOf, event, []); } catch { return ""; }
    if (!event.isTrusted || key === "Escape") return "";
    const counts = key === "Process" ? !(code in idles) : !(key.length > 1 && key[0] >= "A" && key[0] <= "Z") || key in acts;
    if (repeat) return counts && held === key ? "key" : "idle";
    held = counts ? key : null;
    return counts ? "key" : "idle";
  };
  let last = -Infinity;
  const stands = read ?? (() => now() - last < 5000);
  // Asked whether a press stands, by a number, it answers by the same; asked whether it is there, that it is.
  port1.onmessage = ({ data }) => tell(typeof data === "number" ? [data, stands()] : "here");
  window.parent.postMessage({ leafen: "presses" }, "*", [port2]);
  // When a press that a click may come of was over, Infinity while it is under way, and when a key that asks for nothing was told of.
  let led = -Infinity, idled = -Infinity;
  const leads = () => { led = Infinity; }, ends = () => { if (led === Infinity) led = now(); }, follows = () => now() - led < 700;
  const says = (word, anew) => { last = now(); if (anew) tell(["new"]); tell(word); };
  const press = (kind, trusted) => {
    if (!trusted) return;
    const anew = kind === "pointerdown" || !follows();
    if (kind === "click" && anew && (now() - last < 5000 || now() - idled < 5000 || read && !read())) return;
    says("press", anew);
    if (kind !== "click") leads();
  };
  for (const kind of ["pointerdown", "mousedown", "touchstart", "click"]) {
    addEventListener(kind, (event) => press(kind, event.isTrusted), { capture: true, passive: true });
  }
  for (const kind of ["pointerup", "pointercancel", "mouseup", "touchend", "keyup"]) {
    addEventListener(kind, (event) => { if (event.isTrusted) ends(); }, { capture: true, passive: true });
  }
  addEventListener("keydown", (event) => {
    const word = keyed(event);
    if (word === "key") {
      says(word, !apply(repeats, event, []));
      leads();
    } else if (word && stands()) {
      idled = now();
      tell(word);
    }
  }, { capture: true, passive: true });
  addEventListener("keyup", (event) => { try { if (event.isTrusted && apply(keyOf, event, []) === held) held = null; } catch { held = null; } }, { capture: true, passive: true });
  addEventListener("blur", (event) => {
    if (event.target !== window) return;
    held = null;
    ends();
  }, { capture: true, passive: true });
  addEventListener("pagehide", (event) => { if (event.isTrusted) tell("gone"); }, true);
  addEventListener("pageshow", (event) => {
    if (!event.isTrusted || !event.persisted) return;
    held = null;
    last = led = idled = -Infinity;
    tell("here");
  }, true);
})();
`)

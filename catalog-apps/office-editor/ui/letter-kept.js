// An engine reads what is typed from a hidden box beside its canvas and empties
// the box as it sees fit: as it takes a key, and at the end of a frame in which
// what has the keys changed — the spreadsheet's cell as it begins to be typed
// in. By then a letter put together out of several keys — Korean, Japanese,
// Chinese — may have begun in the box: on Linux the input method ends one
// letter and begins the next with one key. The box emptied under it, the
// browser lost the input method: that letter was gone, and every letter typed
// after it went nowhere till the box was left, while Enter still went on from
// cell to cell. So a box keeps the letter being put together, and the engine
// is shown the box as it asked for it: what the box held before the letter is
// hidden from it till it empties the box once no letter is being put together.

import { toldByPage } from "./late-keys.js";

const proto = HTMLInputElement.prototype;
const value = Object.getOwnPropertyDescriptor(proto, "value");
const ends = ["selectionStart", "selectionEnd"].map((name) => [name, Object.getOwnPropertyDescriptor(proto, name)]);

function keep(box) {
  // Where the letter being put together began in the box, if one is; and how much of the box the engine isn't shown.
  let letterAt = -1;
  let hidden = 0;
  // An input method's, or a program's typing as one would: what the page tells the engine itself, of a key that came late
  // (late-keys.js), begins and ends no letter. Not the browser's word, `isTrusted`: on Linux its end of a letter comes
  // untrusted with nothing in it, and a box kept every letter typed till it was left.
  box.addEventListener("compositionstart", (event) => {
    if (toldByPage(event)) return;
    const at = ends[0][1].get.call(box);
    letterAt = at ?? value.get.call(box).length;
  }, true);
  box.addEventListener("compositionend", (event) => toldByPage(event) || (letterAt = -1), true);
  Object.defineProperty(box, "value", {
    configurable: true,
    get() {
      return value.get.call(this).slice(hidden);
    },
    set(text) {
      if (letterAt >= 0 && text === "") {
        hidden = letterAt;
        return;
      }
      hidden = 0;
      value.set.call(this, text);
    },
  });
  for (const [name, own] of ends) {
    Object.defineProperty(box, name, {
      configurable: true,
      get() {
        const at = own.get.call(this);
        return at === null ? at : Math.max(0, at - hidden);
      },
      set(at) {
        own.set.call(this, at === null ? at : at + hidden);
      },
    });
  }
}

/** Has each box the engine starting on `canvas` puts beside it keep a letter being put together. */
export function keepLetterInBox(canvas) {
  const place = canvas.parentElement;
  if (!place) return;
  const kept = new WeakSet();
  const watch = (box) => {
    if (!(box instanceof HTMLInputElement) || box.parentElement !== place || kept.has(box)) return;
    kept.add(box);
    keep(box);
  };
  // A letter is put together in the box that has the keys; one put there anew has them too before it.
  place.addEventListener("focusin", (event) => watch(event.target), true);
  for (const box of place.querySelectorAll(":scope > input")) watch(box);
}

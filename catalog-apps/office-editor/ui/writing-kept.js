// An engine gives itself the keys as it starts on the page: it focuses its
// canvas, or the hidden box beside it that it reads typing from. An editor's
// engine comes a while after its file shows to read, and the person may be
// writing meanwhile in a field of the page — the file's name at the head,
// renamed while the editor comes. The engine starting took that field's keys
// under their hands: the field let go of them (the name closed with what was
// written so far, or nothing) and what they typed on went to an engine not
// yet able to take it. So until the engine has had the keys once, its own
// asking for them waits while the page has them in a field the person writes
// in; it has them as it asks again once that field lets them go, or as the
// person presses in it (the browser's own focusing, which this doesn't touch).
// From then on it asks as it always did: what it does as the person works in
// it, and what the page gives it, is left as it was.

const focus = HTMLElement.prototype.focus;

/** Whether `on` is something a person writes in: a text box, an area, an editable element. */
const writesIn = (on) =>
  on instanceof HTMLTextAreaElement || on?.isContentEditable === true
  || (on instanceof HTMLInputElement && !["button", "checkbox", "color", "file", "hidden", "image", "radio", "range", "reset", "submit"].includes(on.type));

/** The engine's own: its canvas, or a box of its beside it. */
const engines = (canvas, on) => on === canvas || (on instanceof HTMLInputElement && on.parentElement === canvas.parentElement);

/**
 * Keeps the engine starting on `canvas` from taking the keys from a field the
 * person writes in on the page, till it has had them once: its canvas's
 * asking, and that of each box it puts beside it.
 */
export function keepWritingFromEngine(canvas) {
  const place = canvas.parentElement;
  if (!place) return;
  const guarded = new Set();
  const pageWriting = () => {
    const on = document.activeElement;
    return Boolean(on) && on !== document.body && !engines(canvas, on) && writesIn(on);
  };
  const guard = (element) => {
    if (guarded.has(element) || Object.hasOwn(element, "focus")) return;
    guarded.add(element);
    element.focus = function (options) {
      if (!pageWriting()) focus.call(this, options);
    };
  };
  // A box it puts beside its canvas it may focus at once, in the same breath: each is guarded as it is put there.
  const putting = ["appendChild", "insertBefore"];
  for (const name of putting) {
    const put = Element.prototype[name] ?? Node.prototype[name];
    place[name] = function (node, ...rest) {
      const done = put.call(this, node, ...rest);
      if (node instanceof HTMLInputElement) guard(node);
      return done;
    };
  }
  // The engine has the keys: from now on it asks for them as it always did.
  const had = (event) => {
    if (!engines(canvas, event.target)) return;
    place.removeEventListener("focusin", had, true);
    for (const name of putting) delete place[name];
    for (const element of guarded) delete element.focus;
    guarded.clear();
  };
  guard(canvas);
  for (const box of place.querySelectorAll(":scope > input")) guard(box);
  place.addEventListener("focusin", had, true);
}

// What the browser pastes, given once to the engine. The word processor's web
// build (0.21.0) takes the browser's paste event and then asks its own
// clipboard for the words, which nothing has put there: Ctrl+V pasted nothing
// and said the clipboard was empty. The presentations' (0.20.0) pastes its own
// last copy at the key and what the event brings after it: one Ctrl+V pasted
// a copied shape, slide or word twice; and it cuts at the key as well as at the
// browser's cut event, whose second cut, of nothing, left the clipboard without
// the words. So the keys go no further than here, and the event's words and
// HTML go to the engine's own paste command, which knows a copy of its own by
// the words and keeps all of it. A picture alone, which the engine reads from
// the event itself, and a paste into one of its boxes — a comment's card, a
// window's field — go on as they came.

/** What stands on the clipboard for an object without words: the presentations' own mark for one, and Leafen's for the word processor's. */
const wordless = "\u2060";

/** Whether the keys are in one of the engine's boxes — a comment's card, a pane's or a window's field —, not in the document. */
const inBox = {
  wordcraft: async (control) => (await control.uiInspect()).focused === false,
  // The hidden field it types through stands where what is typed goes: over the slide or its notes, or over a box beside them.
  deckcraft: async (control, field, canvas) => {
    const [{ dialog, canvasRect }, { selection }] = await Promise.all([control.uiInspect(), control.execute("document.inspect")]);
    if (dialog) return true;
    if (!(field instanceof HTMLInputElement) || !canvasRect || selection?.text?.notes) return false;
    const on = canvas.getBoundingClientRect(), { x, y } = field.getBoundingClientRect(), [left, top, width, height] = canvasRect;
    return x - on.x < left || x - on.x > left + width || y - on.y < top || y - on.y > top + height;
  },
};

/** `app` is the name the engine's control calls come under (window.<app>), there once it is ready. */
export function givePastes(app, canvas) {
  if (!inBox[app]) return;
  let handed = null;
  const mac = /Mac|iP(?:hone|ad|od)/u.test(navigator.platform);
  /** Whether the event is the engine's: on its canvas, on the hidden field beside it that it types through, or on nothing. */
  const isItsOwn = ({ target }) => target === canvas || target === document.body || (target instanceof HTMLInputElement && target.parentElement === canvas.parentElement);
  const ends = app === "deckcraft" ? ["V", "X"] : ["V"];
  // The browser's event follows the key all the same.
  window.addEventListener("keydown", (event) => {
    const { code, key, shiftKey, altKey, metaKey, ctrlKey } = event;
    if (shiftKey || altKey || !(mac ? metaKey && !ctrlKey : ctrlKey && !metaKey) || !isItsOwn(event)) return;
    if (ends.some((letter) => key.toUpperCase() === letter || code === `Key${letter}`)) event.stopImmediatePropagation();
  }, true);
  window.addEventListener("paste", (event) => {
    const control = globalThis[app], data = event.clipboardData;
    if (event === handed || !control || !data || canvas.hidden || !isItsOwn(event)) return;
    const given = Object.fromEntries([["text", "text/plain"], ["html", "text/html"]].map(([name, type]) => [name, data.getData(type)]).filter(([, words]) => words));
    if (!Object.keys(given).length) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    const { target } = event;
    void (async () => {
      if (!(await inBox[app](control, target, canvas))) return control.execute("edit.paste", given.text === wordless ? {} : given);
      // The event again, as it came.
      const copy = new DataTransfer();
      for (const [name, type] of [["text", "text/plain"], ["html", "text/html"]]) if (given[name]) copy.setData(type, given[name]);
      handed = new ClipboardEvent("paste", { clipboardData: copy, bubbles: true, cancelable: true });
      target.dispatchEvent(handed);
    })().catch(() => undefined);
  }, true);
}

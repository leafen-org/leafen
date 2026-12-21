// What the browser pastes, given once to the engine. The word processor's web
// build (0.21.0) takes the browser's paste event and then asks its own
// clipboard for the words, which nothing has put there: Ctrl+V pasted nothing
// and said the clipboard was empty. The presentations' (0.20.0) pastes its own
// last copy at the key and what the event brings after it: one Ctrl+V pasted
// a copied shape, slide or word twice; and it cuts at the key as well as at the
// browser's cut event, whose second cut, of nothing, left the clipboard without
// the words. So the keys go no further than here, and the event's words and
// HTML go to the engine's own paste command, which knows a copy of its own by
// the words and keeps all of it. A paste into one of its boxes — a comment's
// card, a window's field — goes on as it came.
//
// A picture — a screenshot, an image copied on a page or in the Finder — none
// of the three web builds puts in: each takes the event and looks for words in
// it alone, so nothing came and nothing was said. It is put in as their own
// Insert › Picture puts one in.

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

/** Whether a picture has nowhere to go in a spreadsheet: a cell is being typed in, or a window of the engine's is open. */
const cellTaken = async (control) => {
  const { editor, dialog } = await control.uiInspect();
  return Boolean(editor || dialog);
};

/** A picture as each engine's own Insert › Picture takes it; a spreadsheet's over the cells, as a picture pasted there goes. */
const asInserted = {
  wordcraft: ({ base64 }) => ({ data: base64 }),
  gridcraft: ({ base64, mime }) => ({ base64, mime, placement: "overCells" }),
  deckcraft: ({ base64, name }) => ({ data: base64, name }),
};
const pictureTypes = ["image/png", "image/jpeg", "image/gif", "image/webp", "image/bmp"];

/**
 * The pictures a paste is of; none where it is of words, or of files that are not all pictures. Cells and words copied
 * in an office app bring a picture of themselves along, and are words. A picture copied on a page brings the HTML that
 * shows it and nothing else, and files copied in the Finder their names.
 */
function picturesOf(data) {
  const files = [...data.files];
  if (!files.length || !files.every(({ type }) => pictureTypes.includes(type))) return [];
  const html = data.getData("text/html");
  if (html) {
    const { body } = new DOMParser().parseFromString(html, "text/html");
    return body.querySelector("img") && !body.textContent.trim() ? files : [];
  }
  const names = files.map(({ name }) => name);
  return data.getData("text/plain").split(/[\r\n]+/u).every((line) => !line.trim() || names.includes(line.trim())) ? files : [];
}

/** A file's bytes as the base64 the engines take one in. */
const base64Of = (file) => new Promise((resolve, reject) => {
  const reader = new FileReader();
  reader.onload = () => resolve(String(reader.result).replace(/^[^,]*,/u, ""));
  reader.onerror = () => reject(reader.error);
  reader.readAsDataURL(file);
});

/** `app` is the name the engine's control calls come under (window.<app>), there once it is ready. */
export function givePastes(app, canvas) {
  let handed = null;
  const mac = /Mac|iP(?:hone|ad|od)/u.test(navigator.platform);
  /** Whether the event is the engine's: on its canvas, on the hidden field beside it that it types through, or on nothing. */
  const isItsOwn = ({ target }) => target === canvas || target === document.body || (target instanceof HTMLInputElement && target.parentElement === canvas.parentElement);
  // The pictures of one paste in their order, each once the one before it is in.
  const putIn = async (control, pictures, target) => {
    if (await (inBox[app] ?? cellTaken)(control, target, canvas)) return;
    for (const { file, base64 } of pictures) await control.execute("insert.picture", asInserted[app]({ base64: await base64, mime: file.type, name: file.name }));
  };
  window.addEventListener("paste", (event) => {
    const control = globalThis[app], data = event.clipboardData;
    if (event === handed || !control || !data || canvas.hidden || !isItsOwn(event)) return;
    const files = picturesOf(data);
    if (!files.length) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    // Read at once: the browser lets go of what the event brings when it ends.
    void putIn(control, files.map((file) => ({ file, base64: base64Of(file) })), event.target).catch(() => undefined);
  }, true);
  // The spreadsheets' engine takes words from the event itself.
  if (!inBox[app]) return;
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

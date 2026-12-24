/**
 * Text pasted in comes in composed, as the server keeps every other way text
 * comes in (internal/composed): macOS spells a file's name letter by letter
 * (NFD, Hangul as its jamo), and words copied from it, or from a page that
 * keeps them so, read the same as the words typed yet are other characters to
 * anything that compares them, and a page kept them so.
 * Such a paste, holding no files, is read by every handler as a composed
 * copy of its data, given the event before any of them reads it: the page's
 * editor, its blocks chosen, a title, a cell, a comment. A paste whose text
 * is composed already, or that holds files, is left as it came; text the
 * browser puts in a field of its own (an <input>) is the clipboard's as it
 * is, and typed text comes composed from the input method. Text dropped in
 * from another app is composed where the page's editor reads it
 * (composedWords): a drop's data can't be copied whole, since the effects
 * a drag allows, which block dragging reads (dragCopyKey.ts), don't carry
 * onto a new DataTransfer.
 */
export function composePastedText() {
  window.addEventListener("paste", (event) => {
    const composed = event.clipboardData ? composedTransfer(event.clipboardData) : null;
    if (composed) Object.defineProperty(event, "clipboardData", { value: composed, configurable: true });
  }, { capture: true });
}

/**
 * A copy of the data with its text composed, its kinds in their order; null
 * when it holds files, which a copy can't carry whole, or its text is
 * composed already.
 */
function composedTransfer(data: DataTransfer): DataTransfer | null {
  const types = Array.from(data.types);
  if (types.includes("Files")) return null;
  const values = types.map((type) => [type, data.getData(type)] as const);
  if (values.every(([, value]) => value === composedWords(value))) return null;
  try {
    const copy = new DataTransfer();
    for (const [type, value] of values) copy.setData(type, composedWords(value));
    return copy;
  } catch {
    // A browser that can't make the copy has the data as it came.
    return null;
  }
}

/**
 * Any character but those Unicode's composed form (NFC) never replaces where
 * it stands alone — ASCII, Latin letters and marks, Hangul and its jamo — so
 * the rest are asked one by one.
 */
const MAYBE_REPLACED = /[^\0-\u033F\u1100-\u11FF\uAC00-\uD7A3]/gu;

/**
 * Words from outside the page as they come in, composed: a paste's
 * (composePastedText) and a drop's, which the page's editor composes as it
 * reads the text or HTML dropped on it (NativeTiptapClipboard). A page's
 * title, a cell and a comment box take no drops; a field of the browser's
 * own (an <input>) takes a drop as it came, as it does a paste. Letters
 * spelled in parts are put together; a character that is whole already stays
 * the one it came as, though NFC would put another in its place (李 U+F9E1
 * for U+674E, an en quad for an en space), as the server keeps it.
 */
export function composedWords(text: string) {
  if (text.normalize("NFC") === text) return text;
  let composed = "", from = 0;
  for (const { 0: character, index } of text.matchAll(MAYBE_REPLACED)) {
    if (character.normalize("NFC") === character) continue;
    composed += text.slice(from, index).normalize("NFC") + character;
    from = index + character.length;
  }
  return composed + text.slice(from).normalize("NFC");
}

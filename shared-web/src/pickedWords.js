// Picking the words laid over a page's drawing — a PDF's, a Hangul file's — by
// dragging. They are placed one by one over it, so a drag through the space
// between them, or past the last, would pick from there to the page's end, or
// to its head: an empty part that takes no words follows the drag's end, as
// pdf.js's own viewer places one, and the pick stops there.

/** Each page's layer of words, with the part that follows a drag over it; and those that have been on the page. */
const layers = new Map();
const shown = new WeakSet();
let before = null;

function rest(end, words) {
  Object.assign(end.style, { inset: "100% 0 0", width: "", height: "", userSelect: "none" });
  if (words.lastChild !== end) words.append(end);
}

function restAll() {
  before = null;
  for (const [words, end] of layers) rest(end, words);
}

const layerOf = (node) => {
  for (let at = node; at; at = at.parentNode) if (layers.has(at)) return at;
  return null;
};

function follow() {
  // A page let go of, as one scrolled away is, has none.
  for (const words of layers.keys()) {
    if (words.isConnected) shown.add(words);
    else if (shown.has(words)) layers.delete(words);
  }
  const selection = document.getSelection();
  if (!selection?.rangeCount) return restAll();
  const range = selection.getRangeAt(0);
  for (const [words, end] of layers) {
    if (range.intersectsNode(words)) end.style.top = "0";
    else rest(end, words);
  }
  // Firefox keeps the pick to the words by itself.
  if ("MozAppearance" in document.documentElement.style) return;
  const atStart = before !== null && (range.compareBoundaryPoints(Range.END_TO_END, before) === 0 || range.compareBoundaryPoints(Range.START_TO_END, before) === 0);
  let at = atStart ? range.startContainer : range.endContainer;
  if (at.nodeType === Node.TEXT_NODE && at.parentNode !== layerOf(at)) at = at.parentNode;
  if (!atStart && range.endOffset === 0) {
    do {
      while (at && !at.previousSibling) at = at.parentNode;
      at = at?.previousSibling ?? null;
    } while (at && !at.childNodes.length);
  }
  const words = layerOf(at?.parentNode ?? null);
  const end = words && layers.get(words);
  if (at?.parentNode && words && end && at !== end) {
    Object.assign(end.style, { width: `${words.offsetWidth}px`, height: `${words.offsetHeight}px`, userSelect: "text" });
    at.parentNode.insertBefore(end, atStart ? at : at.nextSibling);
  }
  before = range.cloneRange();
}

/** Keeps picks in a page's layer of words to its words, for as long as the page is there; the words stand over what follows the drag (z-index 1). */
export function keepPicksToWords(words) {
  if (!layers.size) {
    document.addEventListener("selectionchange", follow);
    document.addEventListener("pointerup", restAll);
  }
  const end = document.createElement("div");
  end.setAttribute("aria-hidden", "true");
  Object.assign(end.style, { position: "absolute", zIndex: "0", cursor: "default" });
  rest(end, words);
  layers.set(words, end);
}

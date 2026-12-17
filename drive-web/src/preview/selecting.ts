// Picking a PDF's words by dragging. Its words are placed one by one over the
// page's drawing, so a drag through the space between them would pick from
// there to the page's end: an empty part that takes no words follows the
// drag's end, as pdf.js's own viewer places one, and the pick stops there.
const layers = new Map<HTMLElement, HTMLElement>();
let before: Range | null = null;

function rest(words: HTMLElement, end: HTMLElement) {
  words.append(end);
  end.removeAttribute("style");
  words.classList.remove("selecting");
}

function restAll() {
  before = null;
  for (const [words, end] of layers) rest(words, end);
}

function follow() {
  const selection = document.getSelection();
  if (!selection?.rangeCount) return restAll();
  const range = selection.getRangeAt(0);
  for (const [words, end] of layers) {
    if (range.intersectsNode(words)) words.classList.add("selecting");
    else rest(words, end);
  }
  // Firefox keeps the pick to the words by itself.
  if ("MozAppearance" in document.documentElement.style) return;
  const atStart = before !== null && (range.compareBoundaryPoints(Range.END_TO_END, before) === 0 || range.compareBoundaryPoints(Range.START_TO_END, before) === 0);
  let at: Node | null = atStart ? range.startContainer : range.endContainer;
  if (at.nodeType === Node.TEXT_NODE) at = at.parentNode;
  if (!atStart && range.endOffset === 0) {
    do {
      while (at && !at.previousSibling) at = at.parentNode;
      at = at?.previousSibling ?? null;
    } while (at && !at.childNodes.length);
  }
  const words = at?.parentElement?.closest<HTMLElement>(".pv-words");
  const end = words && layers.get(words);
  if (at?.parentElement && words && end) {
    end.style.width = `${words.offsetWidth}px`;
    end.style.height = `${words.offsetHeight}px`;
    end.style.userSelect = "text";
    at.parentElement.insertBefore(end, atStart ? at : at.nextSibling);
  }
  before = range.cloneRange();
}

/** Keeps picks in a page's words to the words; gives back what lets go of it. */
export function pickWords(words: HTMLElement): () => void {
  const end = document.createElement("div");
  end.className = "pv-words-end";
  words.append(end);
  if (!layers.size) {
    document.addEventListener("selectionchange", follow);
    document.addEventListener("pointerup", restAll);
  }
  layers.set(words, end);
  return () => {
    layers.delete(words);
    if (layers.size) return;
    document.removeEventListener("selectionchange", follow);
    document.removeEventListener("pointerup", restAll);
  };
}

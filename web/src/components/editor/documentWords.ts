// The pages of a document a block draws (a PDF's, PdfPages): their words are chosen, copied and pressed with the right
// button as in any document, and are no part of the page's own text.
const PAGES = "[data-document-pages]";

/** The drawn document's pages a press or a copy is on, or null off one. */
export function documentPagesAt(target: EventTarget | null): Element | null {
  return target instanceof Element ? target.closest(PAGES) : null;
}

/** The words chosen on `pages`, kept to them: a drag let go past them chooses up to their end that way. */
function wordsChosenOn(pages: Element): boolean {
  const chosen = window.getSelection();
  if (!chosen?.anchorNode || !chosen.focusNode || chosen.isCollapsed || !pages.contains(chosen.anchorNode)) return false;
  if (!pages.contains(chosen.focusNode)) {
    const forward = Boolean(pages.compareDocumentPosition(chosen.focusNode) & Node.DOCUMENT_POSITION_FOLLOWING);
    chosen.extend(pages, forward ? pages.childNodes.length : 0);
  }
  return !chosen.isCollapsed;
}

/**
 * Follows a press on a document's pages to its end: `words` once it chose some of theirs, `none` where it chose none.
 * Begun beside the words, a drag chooses from the nearest of them (shared-web/src/pickedBeside.ts).
 */
export function followDocumentPress(pages: Element, words: () => void, none: () => void) {
  const over = () => {
    window.removeEventListener("mouseup", released, true);
    window.removeEventListener("dragstart", over, true);
  };
  const released = () => { over(); (wordsChosenOn(pages) ? words : none)(); };
  window.addEventListener("mouseup", released, true);
  // Words chosen before and now dragged off end with no release of their own.
  window.addEventListener("dragstart", over, true);
}

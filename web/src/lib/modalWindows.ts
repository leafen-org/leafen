// The windows drawn modal (aria-modal="true") on the page, kept as the page
// changes by reading only what changed since they were last asked for: the
// elements put in and those whose mark changed. A key pressed in a page read
// the whole page for them, about 20 ms a letter in a page of 30,000 lines at
// CPU ×2 (2026-12-06).

const MODAL = '[aria-modal="true"]';
// Past this many changed places not read yet (a long page drawn), the page is
// read whole the next time instead, once.
const MOST_UNREAD = 2000;

let observer: MutationObserver | null = null;
const open = new Set<Element>();
const unread = new Set<Element>();
let whole = true;

function note(records: readonly MutationRecord[]) {
  if (whole) return;
  for (const record of records) {
    if (record.type === "attributes") {
      if (record.target instanceof Element) unread.add(record.target);
    } else for (const node of record.addedNodes) if (node instanceof Element) unread.add(node);
    if (unread.size > MOST_UNREAD) {
      whole = true;
      unread.clear();
      return;
    }
  }
}

/** The modal windows drawn now. */
export function modalWindows(): readonly Element[] {
  if (!observer) {
    observer = new MutationObserver(note);
    observer.observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ["aria-modal"] });
  }
  note(observer.takeRecords());
  if (whole) {
    open.clear();
    for (const element of document.querySelectorAll(MODAL)) open.add(element);
    whole = false;
  } else {
    for (const element of unread) {
      if (!element.isConnected) continue;
      if (element.matches(MODAL)) open.add(element);
      if (element.firstElementChild) for (const inner of element.querySelectorAll(MODAL)) open.add(inner);
    }
  }
  unread.clear();
  for (const element of open) if (!element.isConnected || element.getAttribute("aria-modal") !== "true") open.delete(element);
  return [...open];
}

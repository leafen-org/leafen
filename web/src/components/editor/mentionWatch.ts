// The mentions drawn on screen, kept by the selectors they are told by, for
// the screens that read what the mentions name (mentionedOnScreen.tsx,
// PublicMentionIconStyles.tsx). One watch of the page serves them all: the
// elements matching each selector are found once, then kept as the page
// changes by reading only what changed — the elements put in, the marks
// changed and, after anything is taken out, those of the kept still in the
// page. Each screen read the whole page again 200 ms after any change, six
// times over for a page's mentions: some 80 ms on a page of 30,000 lines,
// after each letter typed (2026-12-06).

/** How long the page stays still after a change before the mentions are read again. */
const MENTION_SCAN_DELAY_MS = 200;

type Watched = {
  selector: string;
  elements: Set<HTMLElement>;
  // The elements in the page's order, as each screen reads them, worked out again only after a change.
  ordered: readonly HTMLElement[] | null;
  listeners: Set<(elements: readonly HTMLElement[]) => void>;
};

const watched = new Map<string, Watched>();
let observer: MutationObserver | null = null;
let timer = 0;
// What changed since the mentions were last read.
const putIn = new Set<Element>();
const remarked = new Set<Element>();
let takenOut = false;

/** The marks a selector reads, whose change on an element drawn already may make it a mention or not. */
function marksOf(selector: string) {
  return Array.from(selector.matchAll(/\[([A-Za-z][\w-]*)/gu), (found) => found[1]);
}

function observe() {
  const marks = new Set([...watched.keys()].flatMap(marksOf));
  observer ??= new MutationObserver(noted);
  // Observing again takes the new marks in place of the old.
  observer.observe(document.body, { childList: true, subtree: true, attributes: marks.size > 0, attributeFilter: marks.size > 0 ? [...marks] : undefined });
}

function collect(records: MutationRecord[]) {
  for (const record of records) {
    if (record.type === "attributes") {
      if (record.target instanceof Element) remarked.add(record.target);
      continue;
    }
    for (const node of record.addedNodes) if (node instanceof Element) putIn.add(node);
    if (record.removedNodes.length) takenOut = true;
  }
}

function noted(records: MutationRecord[]) {
  collect(records);
  window.clearTimeout(timer);
  timer = window.setTimeout(settle, MENTION_SCAN_DELAY_MS);
}

function inOrder(entry: Watched) {
  entry.ordered ??= [...entry.elements].sort((one, other) => (
    one.compareDocumentPosition(other) & Node.DOCUMENT_POSITION_FOLLOWING ? -1 : 1
  ));
  return entry.ordered;
}

function settle() {
  window.clearTimeout(timer);
  timer = 0;
  if (observer) collect(observer.takeRecords());
  const added = [...putIn].filter((element) => element.isConnected);
  const marked = [...remarked];
  const swept = takenOut;
  putIn.clear();
  remarked.clear();
  takenOut = false;
  for (const entry of watched.values()) {
    const { selector } = entry;
    let changed = false;
    if (swept) {
      for (const element of entry.elements) if (!element.isConnected) {
        entry.elements.delete(element);
        changed = true;
      }
    }
    const take = (element: HTMLElement) => {
      if (entry.elements.has(element)) return;
      entry.elements.add(element);
      changed = true;
    };
    for (const root of added) {
      if (root instanceof HTMLElement && root.matches(selector)) take(root);
      for (const element of root.querySelectorAll<HTMLElement>(selector)) take(element);
    }
    for (const element of marked) {
      const now = element instanceof HTMLElement && element.isConnected && element.matches(selector);
      if (now) {
        // A mention whose marks changed may name another page.
        entry.elements.add(element as HTMLElement);
        changed = true;
      } else if (entry.elements.delete(element as HTMLElement)) changed = true;
    }
    if (!changed) continue;
    entry.ordered = null;
    const elements = inOrder(entry);
    for (const listener of [...entry.listeners]) listener(elements);
  }
}

/**
 * Follows the elements drawn that match `selector`, in the page's order:
 * told to `listener` at once, and again once the page has stayed still a
 * moment after they changed. Returns the way to stop following them.
 */
export function watchMentions(selector: string, listener: (elements: readonly HTMLElement[]) => void) {
  let entry = watched.get(selector);
  if (!entry) {
    entry = { selector, elements: new Set(document.querySelectorAll<HTMLElement>(selector)), ordered: null, listeners: new Set() };
    watched.set(selector, entry);
    observe();
  }
  const own = entry;
  own.listeners.add(listener);
  listener(inOrder(own));
  return () => {
    own.listeners.delete(listener);
    if (own.listeners.size || watched.get(selector) !== own) return;
    watched.delete(selector);
    if (watched.size) {
      observe();
      return;
    }
    observer?.disconnect();
    observer = null;
    window.clearTimeout(timer);
    timer = 0;
    putIn.clear();
    remarked.clear();
    takenOut = false;
  };
}

/**
 * The elements matching `selector` drawn now, in the page's order: the
 * watch's while one follows them and nothing changed since it read them, the
 * page's own answer otherwise.
 */
export function mentionElementsNow(selector: string): readonly HTMLElement[] {
  const entry = watched.get(selector);
  return entry && !timer ? inOrder(entry) : Array.from(document.querySelectorAll<HTMLElement>(selector));
}

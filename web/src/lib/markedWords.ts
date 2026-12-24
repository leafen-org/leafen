// WebKit — Safari, the Mac app's window, an iPhone — paints no highlight on
// words that can't be chosen (user-select: none), as a database's cells, cards
// and names can't, a drag over them choosing cells: a find in a table came to
// its row and marked nothing, and a view's search left what it found unmarked.
// While they are marked, the words may be chosen there as far as the engine
// knows, and no press or drag begins a choice in them, so a cell is pressed,
// dragged over and copied as ever. What marks words says so here, by its
// highlight's name.

const MARKED = "data-words-marked";

const paintsOnlyChoosable = () => {
  const agent = window.navigator.userAgent;
  return /AppleWebKit/u.test(agent) && !/Chrome|Chromium|CriOS|Edg|FxiOS|Android/u.test(agent);
};

// The elements let so now, by what marks them, and whether each looked at since nothing was marked could be chosen.
const marked = new Map<string, Set<Element>>();
let looked = new WeakMap<Element, boolean>();

function beginsNoChoice(event: Event) {
  const target = event.target instanceof Element ? event.target : event.target instanceof Node ? event.target.parentElement : null;
  if (target?.closest(`[${MARKED}]`)) event.preventDefault();
}

/** The elements whose own words a range holds. */
function* wordsOf({ startContainer: start, endContainer: end }: AbstractRange): Generator<Element> {
  if (start.parentElement) yield start.parentElement;
  if (start === end) return;
  const all = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  all.currentNode = start;
  for (let node = all.nextNode(); node; node = all.nextNode()) {
    if (node.parentElement) yield node.parentElement;
    if (node === end || !(node.compareDocumentPosition(end) & Node.DOCUMENT_POSITION_FOLLOWING)) return;
  }
}

function choosable(element: Element): boolean {
  let may = looked.get(element);
  if (may === undefined) {
    may = (element instanceof HTMLElement && element.isContentEditable) || window.getComputedStyle(element).webkitUserSelect !== "none";
    looked.set(element, may);
  }
  return may;
}

/** Has the engine paint the highlight `name` on these ranges, wherever they are; none, as it is taken away, leaves the words as they were. */
export function letMarksPaint(name: string, ranges: readonly AbstractRange[]): void {
  if (!paintsOnlyChoosable()) return;
  const before = marked.get(name) ?? new Set<Element>(), now = new Set<Element>();
  if (!before.size && !ranges.length) return;
  for (const range of ranges) for (const element of wordsOf(range)) if (!choosable(element)) now.add(element);
  if (now.size) marked.set(name, now);
  else marked.delete(name);
  const others = [...marked.values()];
  for (const element of before) if (!others.some((elements) => elements.has(element))) element.removeAttribute(MARKED);
  for (const element of now) if (!element.hasAttribute(MARKED)) element.setAttribute(MARKED, "");
  if (marked.size) return document.addEventListener("selectstart", beginsNoChoice, true);
  document.removeEventListener("selectstart", beginsNoChoice, true);
  looked = new WeakMap();
}

import { PAGE_FIND_SOURCE_ATTRIBUTE } from "./pageFindSources";

/**
 * The words of a page as page find reads them: a line's are one run, though
 * a mark on some of them — bold, a color, a link, a comment's — parts them
 * into several text nodes, which a word with its particle, or a phrase, then
 * crosses. Runs end where the line does: at another text field, at a line
 * break in it, and at what isn't words of it (a picture, a button).
 */
export type PageTextRun = {
  text: string;
  /** Its text nodes, each with where it begins in the run. */
  parts: readonly { node: Text; from: number }[];
};

/** Text fields of the page and of its databases, whose words are read together. */
const FIELD = "[data-rt-editable], [data-native-caption], [data-native-table-cell], [data-search-text], pre";
const LEFT_OUT = `script, style, noscript, input, select, textarea, [aria-hidden="true"], [data-page-find-exclude], [${PAGE_FIND_SOURCE_ATTRIBUTE}]`;
/** What an editor draws among the words and isn't of them: another's caret, the break that keeps an empty line's height. */
const DRAWN_BESIDE = ".ProseMirror-widget, .ProseMirror-separator, .ProseMirror-trailingBreak";

function searchable(node: Node) {
  const parent = node.parentElement;
  if (!node.nodeValue?.trim() || !parent || parent.closest(LEFT_OUT)) return false;
  // A button's words are the app's own, but for a row's drawn as one, as a calendar's day has them. The words of a page
  // one only reads are its words as well, though nothing there takes writing.
  const button = parent.closest("button");
  return !button || button.contains(parent.closest("[data-search-text]"));
}

/** A field's words that several text nodes hold, its runs in order. */
function fieldRuns(field: Element): PageTextRun[] {
  const runs: PageTextRun[] = [];
  let text = "", parts: { node: Text; from: number }[] = [];
  const end = () => {
    if (text.trim()) runs.push({ text, parts });
    text = ""; parts = [];
  };
  const read = (node: Node) => {
    if (node instanceof Text) {
      if (node.length) { parts.push({ node, from: text.length }); text += node.data; }
    } else if (node instanceof Element && !node.matches(DRAWN_BESIDE)) {
      if (node.matches(`br, img, button, ${LEFT_OUT}`)) end();
      else node.childNodes.forEach(read);
    }
  };
  field.childNodes.forEach(read);
  end();
  return runs;
}

/** The page's runs in order, read as they are asked for. */
export function* pageTextRuns(root: HTMLElement): Generator<PageTextRun> {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT,
    { acceptNode: (node) => searchable(node) ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_REJECT });
  let node = walker.nextNode() as Text | null;
  while (node) {
    const first = node, field = first.parentElement?.closest(FIELD) ?? null;
    let nodes = 0;
    // The most of a page's lines are of one text node.
    for (; node && (nodes === 0 || field?.contains(node)); node = walker.nextNode() as Text | null) nodes += 1;
    if (nodes === 1) yield { text: first.data, parts: [{ node: first, from: 0 }] };
    else yield* fieldRuns(field!);
  }
}

/** Where a run's words from `start` to `end` stand on the page. */
export function runRange({ parts }: PageTextRun, start: number, end: number): StaticRange {
  let head = 0;
  while (head + 1 < parts.length && parts[head + 1].from <= start) head += 1;
  let tail = head;
  while (tail + 1 < parts.length && parts[tail + 1].from < end) tail += 1;
  return new StaticRange({ startContainer: parts[head].node, startOffset: start - parts[head].from,
    endContainer: parts[tail].node, endOffset: end - parts[tail].from });
}

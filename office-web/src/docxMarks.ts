// A Word file's suggestions (its tracked changes) and comments as they are
// shown beside the pages (ReadingMargin.tsx), read from the file itself: who
// made each and when, which the light view's drawing of them (an <ins>, a
// <del>) doesn't say, and each one's colour. Each person who suggested has a
// colour of their own, in turn — those who took words out first, then those who
// put words in, each in the document's order. A comment is found in the drawing
// by its words and what stands before them.
import { entriesOf, partOf } from "./zip";

const W = "http://schemas.openxmlformats.org/wordprocessingml/2006/main";

/** The colours for the people who suggest, in the order they are given (palette-editor.css). */
export const personColours = Array.from({ length: 8 }, (_, index) => `var(--suggester-${index + 1})`);

/** `row` the table row, counted among those put in or taken out whole, that the words go with. */
export type Change = { kind: "ins" | "del"; author: string; date: string; text: string; row?: number };
export type FileComment = { id: string; author: string; date: string; text: string; on: string; before: string; at: number };
/** `suggestions` how many there are: changes right after one another by one person are one (a word replaced), and so is a table's row put in or taken out, with its words. */
export type Marks = { changes: Change[]; comments: FileComment[]; colours: Map<string, string>; suggestions: number };

const none: Marks = { changes: [], comments: [], colours: new Map(), suggestions: 0 };
/** Words as they are compared with what is drawn: without their spaces. */
export const bare = (words: string) => words.replace(/\s+/gu, "");

async function xmlOf(bytes: Uint8Array, name: string): Promise<Document | null> {
  const entry = entriesOf(bytes)?.find((one) => one.name === name);
  if (!entry) return null;
  return new DOMParser().parseFromString(new TextDecoder().decode(await partOf(bytes, entry)), "application/xml");
}

/** What may stand between two changes that are one: marks of no width. */
const unseen = new Set(["proofErr", "bookmarkStart", "bookmarkEnd", "permStart", "permEnd"]);
const attr = (at: Element, name: string) => at.getAttributeNS(W, name) ?? at.getAttribute(`w:${name}`) ?? "";
const wordsOf = (at: Element) => [...at.getElementsByTagNameNS(W, "*")].filter((part) => part.localName === "t" || part.localName === "delText")
  .map((part) => part.textContent ?? "").join("");

/** What a table's row is put in or taken out by, where it is: `w:ins` or `w:del` among its properties. */
const rowMark = (row: Element | null | undefined) => {
  const props = [...(row?.children ?? [])].find((one) => one.localName === "trPr");
  const [put, taken] = ["ins", "del"].map((kind) => [...(props?.children ?? [])].find((one) => one.localName === kind));
  return taken ?? put;
};

/** The file's suggestions in the document's order, its comments with the words they are on, and each suggester's colour. */
export async function readMarks(bytes: Uint8Array): Promise<Marks> {
  const [body, notes] = await Promise.all([xmlOf(bytes, "word/document.xml"), xmlOf(bytes, "word/comments.xml")]);
  if (!body) return none;
  const changes: Change[] = [];
  const comments = new Map<string, FileComment>();
  for (const note of notes?.getElementsByTagNameNS(W, "comment") ?? []) {
    const text = [...note.getElementsByTagNameNS(W, "p")].map(wordsOf).join("\n").trim();
    comments.set(attr(note, "id"), { id: attr(note, "id"), author: attr(note, "author"), date: attr(note, "date"), text, on: "", before: "", at: Infinity });
  }
  // The body walked in order: its words, each change with what it holds, each comment from its start to its end.
  let read = "";
  let suggestions = 0;
  let row: { at: Element; mark: Element } | undefined;
  let rows = 0;
  const open = new Map<string, number>();
  for (const at of body.getElementsByTagNameNS(W, "*")) {
    const name = at.localName;
    if (name === "t" || name === "delText") read += at.textContent ?? "";
    else if (name === "tr" && !row?.at.contains(at)) {
      const mark = rowMark(at);
      // Rows of one person's right under one another are one.
      const goesOn = mark && row?.at === at.previousElementSibling && mark.localName === row?.mark.localName && attr(row.mark, "author") === attr(mark, "author");
      if (mark && !goesOn) [suggestions, rows] = [suggestions + 1, rows + 1];
      row = mark && { at, mark };
    } else if ((name === "ins" || name === "del") && !at.parentElement?.closest("ins, del")) {
      const text = wordsOf(at);
      if (!text) continue;
      let ahead = at.previousElementSibling;
      while (ahead && unseen.has(ahead.localName)) ahead = ahead.previousElementSibling;
      const goesOn = ahead && (ahead.localName === "ins" || ahead.localName === "del") && wordsOf(ahead) && attr(ahead, "author") === attr(at, "author");
      const withRow = row?.at.contains(at) && row.mark.localName === name && attr(row.mark, "author") === attr(at, "author");
      if (!goesOn && !withRow) suggestions += 1;
      changes.push({ kind: name, author: attr(at, "author"), date: attr(at, "date"), text, ...(withRow ? { row: rows } : {}) });
    } else if (name === "commentRangeStart") open.set(attr(at, "id"), read.length);
    else if (name === "commentRangeEnd") {
      const id = attr(at, "id");
      const from = open.get(id);
      const comment = comments.get(id);
      if (from === undefined || !comment) continue;
      open.delete(id);
      Object.assign(comment, { on: read.slice(from), before: bare(read.slice(Math.max(0, from - 40), from)).slice(-12), at: from });
    }
  }
  const colours = new Map<string, string>();
  for (const kind of ["del", "ins"]) {
    for (const change of changes) {
      if (change.kind === kind && !colours.has(change.author)) colours.set(change.author, personColours[colours.size % personColours.length]);
    }
  }
  // Listed in the order of where they are, one not found in the body last.
  const placed = [...comments.values()].filter((comment) => comment.text).sort((one, other) => one.at - other.at);
  return { changes, comments: placed, colours, suggestions };
}

/** What stands right before a node, empty text passed over. */
function before(node: Node): Node | null {
  let at = node.previousSibling;
  while (at && at.nodeType === Node.TEXT_NODE && !at.textContent?.trim()) at = at.previousSibling;
  return at;
}

/** The suggestions drawn, in the document's order: changes right after one another are one (a word replaced), and so are those of a table's row put in or taken
   out; one that goes on on the next page is the one it goes on from. */
export function changeGroups(root: HTMLElement): HTMLElement[][] {
  const found: HTMLElement[][] = [];
  for (const change of root.querySelectorAll<HTMLElement>("section.docx > article :is(ins, del):not([data-continued])")) {
    if (change.parentElement?.closest("ins, del")) continue;
    const last = found.at(-1);
    const goesOn = last && ((change.dataset.row && change.dataset.row === last[0].dataset.row) || (before(change) === last.at(-1) && change.dataset.author === last[0].dataset.author));
    if (last && goesOn) last.push(change);
    else found.push([change]);
  }
  return found;
}

/**
 * Has each change drawn say who made it and when, and wear its maker's colour (--person), the parts it goes on in on the
 * next pages too: matched to the file's in order, by kind and words.
 */
export function markChanges(root: HTMLElement, { changes, colours }: Marks): void {
  let next = 0;
  let last: HTMLElement | null = null;
  for (const drawn of root.querySelectorAll<HTMLElement>("section.docx > article :is(ins, del)")) {
    if (drawn.parentElement?.closest("ins, del")) continue;
    if (drawn.dataset.continued) {
      if (last && last.tagName === drawn.tagName) Object.assign(drawn.dataset, { author: last.dataset.author ?? "", change: last.dataset.change ?? "" });
      if (last?.style.getPropertyValue("--person")) drawn.style.setProperty("--person", last.style.getPropertyValue("--person"));
      continue;
    }
    const words = bare(drawn.textContent ?? "");
    const kind = drawn.tagName.toLowerCase();
    let at = next;
    while (at < changes.length && !(changes[at].kind === kind && (bare(changes[at].text).startsWith(words) || words.startsWith(bare(changes[at].text))))) at += 1;
    last = drawn;
    if (at >= changes.length) continue;
    next = at + 1;
    Object.assign(drawn.dataset, { author: changes[at].author, change: String(at), ...(changes[at].row ? { row: String(changes[at].row) } : {}) });
    drawn.style.setProperty("--person", colours.get(changes[at].author) ?? personColours[0]);
  }
}

/** The drawn body's words, each letter but spaces with the text and the place it is at. */
function lettersOf(root: HTMLElement): { letters: string; at: [Text, number][] } {
  let letters = "";
  const at: [Text, number][] = [];
  for (const body of root.querySelectorAll("section.docx > article")) {
    const walker = document.createTreeWalker(body, NodeFilter.SHOW_TEXT);
    while (walker.nextNode()) {
      const text = walker.currentNode as Text;
      for (let index = 0; index < text.data.length; index += 1) {
        if (/\s/u.test(text.data[index])) continue;
        letters += text.data[index];
        at.push([text, index]);
      }
    }
  }
  return { letters, at };
}

/** Where each comment is in the drawn body, found in the document's order; null where its words can't be found. */
export function commentRanges(root: HTMLElement, comments: FileComment[]): (Range | null)[] {
  if (!comments.length) return [];
  const { letters, at } = lettersOf(root);
  let from = 0;
  return comments.map(({ on, before: ahead }) => {
    const words = bare(on);
    if (!words) return null;
    let start = letters.indexOf(ahead + words, from);
    start = start >= 0 ? start + ahead.length : letters.indexOf(words, from);
    if (start < 0) return null;
    from = start + words.length;
    const range = document.createRange();
    range.setStart(at[start][0], at[start][1]);
    range.setEnd(at[from - 1][0], at[from - 1][1] + 1);
    return range;
  });
}

import { wrapInline } from "./importMarkdownBlocks";
import { hasBlockChild, isBlock, nodesText, paragraphText, WORDS_BOXES, type HtmlContext } from "./htmlImportText";
import { holdsCheckbox, leadBox } from "./htmlImportCheckboxes";

/**
 * The words of a cell of a table of more than one column that holds blocks,
 * in a document that is no export, on lines as such a cell shows them: a
 * paragraph's, a heading's (bold), code's (as code) or a quote's words, and
 * words between blocks, a line each — a blank line after a <div>'s, a
 * quote's or a paragraph's holding a checkbox — and a list as listLines
 * writes it, a blank line after it when it ends with words that stand apart.
 * A list after words standing on their own (no <br> ending them) comes after
 * a blank line. The HTML web clip writes such a cell the same way
 * (builtin-apps/web-clip/worker/clip_cell.go). Null for a cell holding no
 * block, whose words are its paragraph's.
 */
export function cellLines(cell: Element, context: HtmlContext) {
  return context.breaks && hasBlockChild(cell) ? joined(pieces(Array.from(cell.childNodes), context)) : null;
}

/**
 * The list a quote opens with, in a document that is no export, when it
 * reads apart from Markdown's — a box of words stands in one of its items,
 * or a checkbox in it: the quote's words are its items' lines as listLines
 * writes them, the quote's own numbered items their words alone, a line
 * each, and what follows it in the quote is after. Null for any other, whose
 * list Markdown carries (workspace_import_markdown_words.go quotedList). The
 * HTML web clip reads such a quote the same way
 * (builtin-apps/web-clip/worker/clip_cell.go).
 */
export function quoteOpeningList(rest: Node[], context: HtmlContext) {
  const at = rest.findIndex((node) => node.nodeType !== Node.TEXT_NODE || (node.textContent ?? "").trim());
  const list = rest[at];
  if (!context.breaks || !(list instanceof Element) || (list.tagName !== "UL" && list.tagName !== "OL") || !readsApart(list)) return null;
  return { text: listLines(list, 0, context, true).text, after: rest.slice(at + 1) };
}

/** Whether a list holds a checkbox or an item holding a box of words. */
function readsApart(list: Element) {
  return holdsCheckbox([list]) || Array.from(list.querySelectorAll("li")).some((item) => Array.from(item.children).some((child) => WORDS_BOXES.has(child.tagName)));
}

/** A piece of a cell's words: what comes after it, and whether it is a list or words standing on their own. */
type Piece = { text: string; after: string; list?: boolean; words?: boolean; broken?: boolean };

const BULLETS = ["• ", "◦ ", "▪ "];
const LEVEL = "    ";

function pieces(nodes: Node[], context: HtmlContext): Piece[] {
  const out: Piece[] = [];
  let run: Node[] = [];
  const flush = () => {
    const text = run.length ? nodesText(run, context) : "";
    const last = [...run].reverse().find((node) => node.nodeType !== Node.TEXT_NODE || (node.textContent ?? "").trim());
    if (text) out.push({ text, after: "\n", words: true, broken: last instanceof Element && last.tagName === "BR" });
    run = [];
  };
  for (const node of nodes) {
    if (!isBlock(node)) {
      run.push(node);
      continue;
    }
    flush();
    const tag = node.tagName;
    if (tag === "UL" || tag === "OL") {
      const list = listLines(node, 0, context);
      out.push({ text: list.text, after: list.apart ? "\n\n" : "\n", list: true });
    } else if (tag === "BLOCKQUOTE") out.push({ text: joined(pieces(Array.from(node.childNodes), context)), after: "\n\n" });
    else if (tag === "PRE") out.push({ text: codeLines(node.textContent ?? ""), after: "\n" });
    else if (/^H[1-6]$/.test(tag)) out.push({ text: wrapInline(paragraphText(node, context, true), "**"), after: "\n" });
    else if (hasBlockChild(node)) out.push(...pieces(Array.from(node.childNodes), context));
    else out.push({ text: paragraphText(node, context), after: tag === "DIV" || holdsCheckbox([node]) ? "\n\n" : "\n" });
  }
  flush();
  return out.filter((piece) => piece.text);
}

function joined(parts: Piece[]) {
  return parts.map((piece, index) => {
    const before = parts[index - 1];
    if (!before) return piece.text;
    return (piece.list && before.words && !before.broken ? "\n\n" : before.after) + piece.text;
  }).join("");
}

/** Code's lines, each as code. */
function codeLines(code: string) {
  return code.replace(/\n+$/, "").split("\n").map((line) => {
    if (!line.trim()) return "";
    let fence = "`";
    while (line.includes(fence)) fence += "`";
    return `${fence}${line}${fence}`;
  }).join("\n");
}

/**
 * A list's items as lines: "• ", "◦ ", "▪ " by level and "• " again below
 * them, a numbered item its place in its list ("1. ") — a quote's own
 * numbered item (own) its words alone — each level four spaces further in,
 * an item's lines as itemLines writes them. An item after one that ends with
 * words standing apart comes after a blank line. Says whether the last item
 * ends so (apart).
 */
function listLines(list: Element, level: number, context: HtmlContext, own = false): { text: string; apart: boolean } {
  const boxes = holdsCheckbox([list]);
  const alone = own && list.tagName === "OL";
  let text = "";
  let apart = false;
  Array.from(list.children).filter((child) => child.tagName === "LI").forEach((item, index) => {
    const mark = alone ? "" : list.tagName === "OL" ? `${index + 1}. ` : BULLETS[level % BULLETS.length]!;
    const lines = itemLines(item, `${LEVEL.repeat(level)}${mark}`, level, context, boxes && !alone, alone);
    text += (index ? (apart ? "\n\n" : "\n") : "") + lines.text;
    apart = lines.apart;
  });
  return { text, apart };
}

/** What an item's last piece was, which sets the line breaks before its next one. */
type Last = "start" | "words" | "paragraph" | "box" | "quote" | "list" | "code";

/**
 * An item's lines after its mark (lead). Its words and paragraphs follow the
 * mark and each other a line apart; a box of words (a <div>, a <section>…)
 * stands apart: on the line after the mark, after a blank line under the
 * item's own words (a line under a paragraph), and a blank line parts it
 * from what follows, in the item or after it. A quote in the item starts on
 * a line of its own, a blank line after it too; code comes after a blank
 * line; a list under the item's words after a blank line, one opening the
 * item on the next line. In a list holding a checkbox (boxes) every item's
 * words stand apart: on the line after the mark — after the box's mark,
 * "[ ] " or "[x] ", when a box opens them — and a blank line after them.
 * A quote's own numbered item (plain) reads a box of words as a paragraph.
 */
function itemLines(item: Element, lead: string, level: number, context: HtmlContext, boxes: boolean, plain: boolean) {
  let text = lead;
  let last: Last = "start";
  let apart = false;
  let words: Node[] = [];
  // The last piece read as its declared kinds, which the closures below change.
  const was = (...kinds: Last[]) => kinds.includes(last);
  const put = (part: string, before: string, now: Last, standsApart: boolean) => {
    if (!part) return;
    text += (last === "box" || last === "quote" ? "\n\n" : before) + part;
    last = now;
    apart = standsApart;
  };
  const flush = () => {
    const part = words.length ? nodesText(words, context) : "";
    const opensWithBox = Boolean(leadBox(words));
    words = [];
    if (!part) return;
    put(part, last === "start" ? (boxes && !opensWithBox ? "\n" : "") : "\n", "words", boxes);
  };
  for (const node of Array.from(item.childNodes)) {
    if (!isBlock(node)) {
      words.push(node);
      continue;
    }
    flush();
    const tag = node.tagName;
    if (tag === "UL" || tag === "OL") {
      const list = listLines(node, level + 1, context);
      text += `${was("start") ? "\n" : "\n\n"}${list.text}`;
      [last, apart] = ["list", list.apart];
    } else if (tag === "PRE") {
      put(codeLines(node.textContent ?? ""), "\n\n", "code", false);
    } else if (tag === "BLOCKQUOTE") {
      put(joined(pieces(Array.from(node.childNodes), context)), "\n", "quote", true);
    } else if (WORDS_BOXES.has(tag) && !plain && !hasBlockChild(node)) {
      put(paragraphText(node, context), was("words", "list") ? "\n\n" : "\n", "box", true);
    } else {
      const part = /^H[1-6]$/.test(tag) ? wrapInline(paragraphText(node, context, true), "**") : paragraphText(node, context);
      put(part, was("start") ? (boxes ? "\n" : "") : "\n", "paragraph", boxes);
    }
  }
  flush();
  return { text, apart };
}

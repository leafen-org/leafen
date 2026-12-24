// What is pasted into the message box with its formatting, from a page or a
// message: bold, italic, struck, underlined and code words, links, quotes,
// bulleted and numbered lists (their levels) and code blocks stay what they
// are; a heading is a plain line, a table's cells run on in a line a row, and
// colors, sizes and fonts are left behind. Each paragraph, item and line break
// is a line of the box (editing.ts).
import { escapeHTML, lineAt, setIndent, type LineKind } from "./editing";

type Style = { bold?: boolean; italic?: boolean; strike?: boolean; underline?: boolean; code?: boolean; link?: string };
export type PastedLine = { kind: LineKind; indent: number; html: string };

const LINE_TAGS = new Set(["P", "DIV", "H1", "H2", "H3", "H4", "H5", "H6", "LI", "TR", "SECTION", "ARTICLE", "HEADER", "FOOTER", "ADDRESS", "FIGURE", "DT", "DD"]);
const SKIPPED = new Set(["SCRIPT", "STYLE", "TEMPLATE", "HEAD", "TITLE", "META", "LINK", "IMG", "SVG", "VIDEO", "AUDIO", "IFRAME", "OBJECT", "BUTTON", "INPUT", "SELECT", "TEXTAREA", "NOSCRIPT"]);
const OWN_KINDS = new Set<LineKind>(["p", "quote", "pre", "bullet", "ordered"]);
// Where the caret stands after code at a line's end, outside it (inlineCode.ts).
const REST = "\u200b";

// What an element adds to the words in it: its tag's, else its style's (a
// page's <b style="font-weight:normal"> around all it holds bolds none of it).
function styled(element: HTMLElement, style: Style): Style {
  const next = { ...style };
  const tag = element.tagName;
  if (tag === "B" || tag === "STRONG") next.bold = true;
  if (tag === "I" || tag === "EM") next.italic = true;
  if (tag === "S" || tag === "STRIKE" || tag === "DEL") next.strike = true;
  if (tag === "U" || tag === "INS") next.underline = true;
  if (tag === "CODE" || tag === "KBD" || tag === "SAMP") next.code = true;
  const href = tag === "A" ? (element.getAttribute("href") ?? "") : "";
  if (/^(https?:|mailto:)/i.test(href)) next.link = href;
  const weight = element.style.fontWeight;
  if (weight) next.bold = weight === "bold" || Number(weight) >= 600;
  if (element.style.fontStyle) next.italic = element.style.fontStyle === "italic";
  const lines = element.style.textDecorationLine || element.style.textDecoration;
  if (lines.includes("line-through")) next.strike = true;
  if (lines.includes("underline") && tag !== "A") next.underline = true;
  return next;
}

// Words of one style as the box holds them.
function run(text: string, style: Style): string {
  let html = escapeHTML(text);
  if (style.code) html = `<code>${html}</code>${REST}`;
  if (style.underline) html = `<u>${html}</u>`;
  if (style.strike) html = `<s>${html}</s>`;
  if (style.italic) html = `<i>${html}</i>`;
  if (style.bold) html = `<b>${html}</b>`;
  return style.link ? `<a href="${escapeHTML(style.link).replace(/"/g, "&quot;")}">${html}</a>` : html;
}

/** The box's lines for pasted HTML; null for HTML with no words. */
export function pastedLines(html: string): PastedLine[] | null {
  const body = new DOMParser().parseFromString(html, "text/html").body;
  const lines: PastedLine[] = [];
  let line: PastedLine | null = null;
  // A line goes on being written until a block or a break ends it.
  const end = () => {
    if (line && line.html.replace(new RegExp(REST, "g"), "").trim() !== "") lines.push({ ...line, html: line.html.replace(/^ +| +$/g, "") });
    line = null;
  };
  const write = (kind: LineKind, indent: number, piece: string) => {
    if (!line) line = { kind, indent, html: "" };
    line.html += piece;
  };
  const walk = (node: Node, kind: LineKind, indent: number, style: Style, list: "bullet" | "ordered" | "") => {
    if (node.nodeType === Node.TEXT_NODE) {
      const words = node.textContent ?? "";
      if (kind === "pre") {
        words.split("\n").forEach((part, at) => (at > 0 && end(), part && write("pre", 0, escapeHTML(part))));
        return;
      }
      const flat = words.replace(/[\s\u00a0]+/g, " ");
      if (flat.trim() || (line && flat === " ")) write(kind, indent, run(line ? flat : flat.trimStart(), style));
      return;
    }
    if (!(node instanceof HTMLElement) || SKIPPED.has(node.tagName)) return;
    const tag = node.tagName;
    if (tag === "BR") {
      if (!line) write(kind, indent, "");
      lines.push(line!);
      line = null;
      return;
    }
    let inner = kind, level = indent, within = list;
    if (tag === "BLOCKQUOTE") inner = "quote";
    else if (tag === "PRE") inner = "pre";
    else if (tag === "UL" || tag === "OL") {
      within = tag === "OL" ? "ordered" : "bullet";
      level = list ? indent + 1 : 0;
    } else if (tag === "LI") inner = within || "bullet";
    // The box's own lines, copied from it, say their kind themselves.
    const own = node.dataset.kind as LineKind | undefined;
    if (own && OWN_KINDS.has(own)) [inner, level] = [own, Number(node.dataset.indent ?? 0)];
    const block = LINE_TAGS.has(tag) || tag === "BLOCKQUOTE" || tag === "PRE" || tag === "UL" || tag === "OL" || tag === "TABLE";
    if (block) end();
    for (const child of node.childNodes) walk(child, inner, inner === "bullet" || inner === "ordered" ? level : 0, inner === "pre" ? {} : styled(node, style), within);
    if (block) end();
  };
  walk(body, "p", 0, {}, "");
  end();
  return lines.length ? lines : null;
}

/** A pasted line as the box writes it (editing.ts): its kind, a list item's level. */
export function lineHTML(line: PastedLine): string {
  const level = line.indent ? ` data-indent="${line.indent}" style="--indent: ${line.indent}"` : "";
  return `<div data-kind="${line.kind}"${level}>${line.html || "<br>"}</div>`;
}

/** Pasted HTML put where the caret is, its formatting kept; false for HTML
 * with no words, which the box pastes as words. One plain line goes in
 * among the caret's line's words; more go in as lines, the first joining the
 * caret's line (an empty one takes its kind), the last the words after the
 * caret. The browser's own commands put them in, so ⌘Z takes them back. */
export function pasteFormatted(box: HTMLElement, html: string): boolean {
  const lines = pastedLines(html);
  if (!lines) return false;
  const [first] = lines as [PastedLine, ...PastedLine[]];
  if (lines.length === 1 && first.kind === "p") return document.execCommand("insertHTML", false, first.html), true;
  // The browser puts lines pasted into an empty line inside it, not in its place: given a word, it joins them.
  const line = lineAt(box);
  if (line && !(line.textContent ?? "").replaceAll(REST, "") && !line.querySelector("img, a, [data-emoji], [contenteditable=false]")) {
    line.dataset.kind = first.kind;
    setIndent(line, first.indent);
    document.execCommand("insertText", false, REST);
  }
  document.execCommand("insertHTML", false, lines.map(lineHTML).join(""));
  return true;
}

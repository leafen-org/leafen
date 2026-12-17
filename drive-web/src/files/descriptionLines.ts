// A description with its formatting, as the server keeps it: lines, a
// bulleted list's among them, of runs of words that are bold, italic,
// underlined or a link — read from the box it is written in or from what is
// pasted there, and put back as that box's content.

import type { DescriptionLine, DescriptionRun } from "../filesWire.generated";

export type { DescriptionLine, DescriptionRun };

/** How long a link may be, as the server takes it. */
const LINK_MOST = 2048;

type Marks = Omit<DescriptionRun, "text">;

/** The address of what was typed as a link, as the original reads it: a web page's where it names no kind, a person's where it is one; none when it is no web or mail address. */
export function linkAddress(typed: string): string | null {
  const said = typed.trim();
  if (!said || /\s/.test(said)) return null;
  const kind = /^[a-z][a-z\d+.-]*:(?!\d)/i.exec(said)?.[0].toLowerCase();
  const address = kind ? said : /^[^/@]+@[^/@]+$/.test(said) ? `mailto:${said}` : `http://${said}`;
  try {
    const { protocol, host, pathname } = new URL(address);
    const known = protocol === "mailto:" ? !!pathname : (protocol === "http:" || protocol === "https:") && !!host;
    return known && address.length <= LINK_MOST ? address : null;
  } catch {
    return null;
  }
}

const alike = (one: Marks, other: Marks) => one.bold === other.bold && one.italic === other.italic && one.underline === other.underline && one.link === other.link;

/** The words alone, a line each. */
export const wordsOf = (lines: DescriptionLine[]) => lines.map((line) => (line.runs ?? []).map((run) => run.text).join("")).join("\n");

/** A description with no formatting, in lines. */
export const plainLines = (words: string): DescriptionLine[] => (words ? words.split(/\r\n|\r|\n/).map((text) => ({ runs: text ? [{ text }] : [] })) : []);

const BLOCKS = new Set("ADDRESS ARTICLE ASIDE BLOCKQUOTE DD DIV DL DT FIGURE FOOTER H1 H2 H3 H4 H5 H6 HEADER HR LI MAIN NAV OL P PRE SECTION TABLE TR UL".split(" "));
const UNREAD = new Set("HEAD META NOSCRIPT SCRIPT STYLE TEMPLATE TITLE".split(" "));

/** What an element adds to the formatting of the words in it: by its name, or the style written on it. */
function marksWith(element: HTMLElement, marks: Marks): Marks {
  const with_ = { ...marks };
  const { fontWeight, fontStyle, textDecoration } = element.style;
  if (/^(B|STRONG|H[1-6])$/.test(element.tagName) || /^(bold|bolder|[6-9]00)$/.test(fontWeight)) with_.bold = true;
  else if (/^(normal|lighter|[1-5]00)$/.test(fontWeight)) delete with_.bold;
  if (/^(I|EM)$/.test(element.tagName) || fontStyle === "italic") with_.italic = true;
  else if (fontStyle === "normal") delete with_.italic;
  if (element.tagName === "U" || textDecoration.includes("underline")) with_.underline = true;
  const link = element.tagName === "A" ? linkAddress(element.getAttribute("href") ?? "") : null;
  if (link) {
    with_.link = link;
    delete with_.underline;
  }
  return with_;
}

/** Reads the lines in an element; `loose` for a page's HTML, whose line breaks and runs of spaces are one space. */
export function linesIn(root: Node, loose = false): DescriptionLine[] {
  const lines: DescriptionLine[] = [];
  let line: DescriptionLine | null = null;
  const begin = (listed: boolean) => {
    line = listed ? { listed, runs: [] } : { runs: [] };
    lines.push(line);
    return line;
  };
  const say = (said: string, marks: Marks, listed: boolean) => {
    const runs = ((line ?? begin(listed)).runs ??= []);
    const last = runs[runs.length - 1];
    if (last && alike(last, marks)) last.text += said;
    else runs.push({ text: said, ...marks });
  };
  const read = (node: Node, marks: Marks, listed: boolean) => {
    if (node.nodeType === Node.TEXT_NODE) {
      const data = (node.nodeValue ?? "").replace(/ /g, " ").replace(/​/g, "");
      if (loose) {
        const said = data.replace(/\s+/g, " ");
        const words = line && wordsOf([line]).length > 0 && !/\s$/.test(wordsOf([line])) ? said : said.trimStart();
        if (words) say(words, marks, listed);
        return;
      }
      data.split("\n").forEach((part, index) => {
        if (index > 0) begin(listed);
        if (part) say(part, marks, listed);
      });
      return;
    }
    if (!(node instanceof Element) && node.nodeType !== Node.DOCUMENT_FRAGMENT_NODE) return;
    const element = node as HTMLElement;
    if (UNREAD.has(element.tagName)) return;
    if (element.tagName === "BR") {
      if (!line) begin(listed);
      line = null;
      return;
    }
    const block = BLOCKS.has(element.tagName);
    const inList = listed || element.tagName === "LI";
    const before = lines.length;
    if (block) line = null;
    for (const child of element.childNodes) read(child, element.style ? marksWith(element, marks) : marks, inList);
    if (element.tagName === "LI" && lines.length === before) begin(true);
    if (block) line = null;
  };
  for (const child of root.childNodes) read(child, {}, false);
  return lines;
}

/** The lines with those empty at their end let go. */
export function trimmed(lines: DescriptionLine[]): DescriptionLine[] {
  let end = lines.length;
  while (end > 0 && !lines[end - 1].listed && !wordsOf([lines[end - 1]]).trim()) end--;
  return lines.slice(0, end);
}

/** A description's lines, its list's side by side in one. */
export function grouped(lines: DescriptionLine[]): { listed: boolean; lines: DescriptionLine[] }[] {
  const groups: { listed: boolean; lines: DescriptionLine[] }[] = [];
  for (const line of lines) {
    const last = groups[groups.length - 1];
    if (last && last.listed === !!line.listed) last.lines.push(line);
    else groups.push({ listed: !!line.listed, lines: [line] });
  }
  return groups;
}

function runNode(run: DescriptionRun): Node {
  let node: Node = document.createTextNode(run.text);
  const within = (name: string) => {
    const element = document.createElement(name);
    element.append(node);
    node = element;
    return element;
  };
  if (run.underline) within("u");
  if (run.italic) within("i");
  if (run.bold) within("b");
  if (run.link) within("a").setAttribute("href", run.link);
  return node;
}

function lineNode(line: DescriptionLine, name: string): HTMLElement {
  const element = document.createElement(name);
  const runs = line.runs ?? [];
  if (runs.length > 0) element.append(...runs.map(runNode));
  else element.append(document.createElement("br"));
  return element;
}

/** The lines as the box's own content; one plain line alone is its words with no line around them, to go within another. */
export function nodesOf(lines: DescriptionLine[], within = false): Node[] {
  if (within && lines.length === 1 && !lines[0].listed) return (lines[0].runs ?? []).map(runNode);
  return grouped(lines).flatMap((group) => {
    if (!group.listed) return group.lines.map((line) => lineNode(line, "div"));
    const list = document.createElement("ul");
    list.append(...group.lines.map((line) => lineNode(line, "li")));
    return [list];
  });
}

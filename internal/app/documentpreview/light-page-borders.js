// The border round a Word document's pages in the light view (light.js), as Word draws it: a certificate's is all it is
// decorated with, and docx-preview reads it and draws none. It is read from the file's own words, a section at a time
// (bordersSaid), each block of a section with one is named for it (nameBordered), and once its pages are cut each gets
// the one of the section it starts in (wearBorders).
import { borderOf } from "./light-table-look.js";

const NAME = "bordered-";
const SIDES = ["top", "right", "bottom", "left"];
const POINT = 4 / 3;
// How far in a side without a line of its own is taken to be, where the others are measured from the page's edge.
const USUAL = 24;

const attributes = (tag) => new Map([...tag.matchAll(/\s(?:\w+:)?(\w+)="([^"]*)"/gu)].map(([, name, value]) => [name, value]));

/** What each section of a document has round its pages, by its part as it is written, and its settings'; [] where none has any. */
export function bordersSaid(xml, settings = "") {
  if (!xml.includes(":pgBorders")) return [];
  // What a section was before a suggested change is no section.
  const now = xml.replace(/<(\w+):sectPrChange\b[^]*?<\/\1:sectPrChange>/gu, "");
  const past = ["Header", "Footer"].map((part) => !new RegExp(`:bordersDoNotSurround${part}\\b(?![^>]*:val="(?:0|false|off)")`, "u").test(settings));
  return [...now.matchAll(/<(\w+):sectPr\b(?:[^>]*\/>|[^>]*>([^]*?)<\/\1:sectPr>)/gu)].map(([, , says = ""]) => {
    const [, has, inner] = /<\w+:pgBorders\b([^>]*[^/])?>([^]*?)<\/\w+:pgBorders>/u.exec(says) ?? [];
    if (!inner) return null;
    const of = attributes(has ?? "");
    const lines = {};
    for (const [tag, side] of inner.matchAll(/<\w+:(top|left|bottom|right)\b[^>]*>/gu)) {
      const values = attributes(tag);
      const line = borderOf({ getAttributeNS: (_, name) => values.get(name) });
      if (line) lines[side] = { ...line, space: Number(values.get("space")) || 0 };
    }
    return Object.keys(lines).length ? { lines, fromPage: of.get("offsetFrom") === "page", on: of.get("display") ?? "allPages", past } : null;
  });
}

/** Names the blocks of a document docx-preview read by the border their section's pages have. */
export function nameBordered({ documentPart: { body } }, borders = []) {
  let section = 0;
  for (const element of body.children) {
    if (borders[section]) element.className = [element.className, NAME + section].filter(Boolean).join(" ");
    if (element.sectionProps) section += 1;
  }
}

/** Draws round each page the border of the section it starts in, where that has one there. */
export function wearBorders(pages, borders) {
  if (!borders.some(Boolean)) return;
  for (const page of pages) {
    page.querySelector(":scope > .page-border")?.remove();
    for (const block of page.querySelectorAll(`:scope > article > [class*="${NAME}"]`)) {
      const name = [...block.classList].find((one) => one.startsWith(NAME));
      block.classList.remove(name);
      block.dataset.bordered = name.slice(NAME.length);
    }
  }
  const sectionOf = (page) => Number(page.querySelector(":scope > article > *")?.dataset.bordered ?? -1);
  const sections = pages.map(sectionOf);
  const measured = pages.map((page, at) => {
    const border = borders[sections[at]];
    const first = sections[at] !== sections[at - 1];
    if (!border || (border.on === "firstPage" && !first) || (border.on === "notFirstPage" && first)) return null;
    return { page, border, from: border.fromPage ? null : textOf(page, border.past) };
  });
  for (const one of measured) {
    if (!one) continue;
    const { page, border: { lines, fromPage }, from } = one;
    const box = document.createElement("div");
    box.className = "page-border";
    for (const side of SIDES) {
      const line = lines[side];
      box.style[side] = `${fromPage ? (line?.space ?? USUAL) * POINT : from[side] - (line ? line.space * POINT + line.wide : 0)}px`;
      if (line) box.style.setProperty(`border-${side}`, line.css);
    }
    page.append(box);
  }
}

/** How far in from each edge of a page its words stand, its header and footer among them where the border goes round those too. */
function textOf(page, [header, footer]) {
  const style = getComputedStyle(page);
  const [head, foot] = ["HEADER", "FOOTER"].map((name) => [...page.children].find((child) => child.tagName === name && child.textContent.trim()));
  const [top, right, bottom, left] = [style.paddingTop, style.paddingRight, style.paddingBottom, style.paddingLeft].map((length) => parseFloat(length) || 0);
  return {
    right, left,
    top: header && head ? Math.min(top, head.offsetTop) : top,
    bottom: footer && foot ? Math.min(bottom, page.offsetHeight - foot.offsetTop - foot.offsetHeight) : bottom,
  };
}

// Where what floats in a Word document stands in the light view (light.js): a picture, a chart or a shape held to a place
// on the page, in its margins or by its paragraph, over the words or behind them, or with the words round it or over and
// under it. docx-preview knows the place's numbers but not what they are from: each stood that far from where it is named
// in its paragraph, off the page or on other words, and a line as high as it was left there. So each is told apart before
// docx-preview reads the file (tellFloats), let out of its paragraph's lines once drawn (standFloats), and, where no words
// make way for it, put in its place on the page it came to be on (placeFloats).
import { allOf, childOf } from "./light-sheet-parts.js";

const EMU = 9525;
const POINT = 12_700;
const ANCHOR = /<((?:[\w.-]+:)?)anchor\b[^>]*>[^]*?<\/\1anchor>/gu;
const yes = (element, name) => ["1", "true"].includes(element.getAttribute(name));
const pixels = (element, name) => Number(element?.getAttribute(name) ?? 0) / EMU || 0;

/** The names of a part's XML, all at once, for a piece of it to be read by itself: it may be told them anywhere above. */
export const namesIn = (xml) => {
  const names = new Map([...xml.matchAll(/\s(xmlns:[\w.-]+)="([^"]*)"/gu)].map(([, name, uri]) => [name, uri]));
  return [...names].map(([name, uri]) => `${name}="${uri}"`).join(" ");
};
/** A piece of a part's XML, read by the part's `names`: its first element, or null. */
export const pieceOf = (written, names) => {
  const doc = new DOMParser().parseFromString(`<drawn ${names}>${written}</drawn>`, "application/xml");
  return doc.getElementsByTagName("parsererror").length ? null : doc.documentElement.firstElementChild;
};

/** A place as the file says it, across or down: what it is `from`, and how far, or which side of that it is held to (`align`). A share of the page is said in both ways, the number after. */
function placeOf(anchor, name) {
  const said = allOf(anchor, name).find((one) => childOf(one, "posOffset") ?? childOf(one, "align"));
  return { from: said?.getAttribute("relativeFrom"), align: childOf(said, "align")?.textContent.trim(), at: Number(childOf(said, "posOffset")?.textContent ?? 0) / EMU || 0 };
}

/**
 * A part of a Word file, its XML, with each thing that floats in it said to be as many points across as its number, which
 * is all docx-preview keeps of it, and over the words; `floats` is told of each, in that order.
 */
export function tellFloats(xml, floats) {
  if (!/<(?:[\w.-]+:)?anchor\b/u.test(xml)) return xml;
  const names = namesIn(xml);
  return xml.replace(ANCHOR, (written) => {
    const anchor = pieceOf(written, names);
    const size = childOf(anchor, "extent");
    if (!size) return written;
    const wrap = [...anchor.children].find(({ localName }) => localName.startsWith("wrap"));
    const simple = yes(anchor, "simplePos") && childOf(anchor, "simplePos");
    const [across, down] = simple ? ["x", "y"].map((name) => ({ from: "page", at: pixels(simple, name) })) : ["positionH", "positionV"].map((name) => placeOf(anchor, name));
    floats.push({
      across, down, wide: pixels(size, "cx"), tall: pixels(size, "cy"), behind: yes(anchor, "behindDoc"), order: Number(anchor.getAttribute("relativeHeight")) || 0,
      wrap: { wrapNone: "none", wrapTopAndBottom: "between" }[wrap?.localName ?? "wrapNone"] ?? "round", side: wrap?.getAttribute("wrapText") ?? "",
      apart: ["distT", "distR", "distB", "distL"].map((name) => pixels(anchor, name)),
    });
    const places = (one) => ["positionH", "positionV"].some((name) => one.localName === name || (one.localName === "AlternateContent" && allOf(one, name).length));
    for (const one of [...anchor.children]) if (one === wrap || places(one)) one.remove();
    anchor.setAttribute("simplePos", "0");
    const own = (name, ...inside) => {
      const made = anchor.ownerDocument.createElementNS(anchor.namespaceURI, anchor.prefix ? `${anchor.prefix}:${name}` : name);
      made.append(...inside);
      return made;
    };
    const [left, top] = [["positionH", "column", floats.length * POINT], ["positionV", "paragraph", 0]].map(([name, from, at]) => {
      const place = own(name, own("posOffset", String(at)));
      place.setAttribute("relativeFrom", from);
      return place;
    });
    childOf(anchor, "graphic")?.before(left, top, own("wrapNone"));
    return new XMLSerializer().serializeToString(anchor);
  });
}

/** How wide a paragraph's column is, by what the page it is on says of itself, or its cell; 0 where that isn't known. */
function columnOf(box) {
  const cell = box.closest("td");
  if (cell) return cell.clientWidth;
  const page = box.closest("section.docx")?.style;
  const [wide, start, end] = ["width", "paddingLeft", "paddingRight"].map((name) => parseFloat(page?.[name]) || 0);
  const columns = Number(box.closest("article")?.style.columnCount) || 1;
  return ((wide - start - end) / columns) * (4 / 3); // docx-preview says them in points
}

/** Has the words of its paragraph go round one, or over and under it, from the line it stands by on. */
function goRound(box, paragraph, { across, down, wide, tall, wrap, side, apart: [over, right, under, left] }) {
  const column = columnOf(box);
  const page = parseFloat(box.closest("section.docx")?.style.paddingLeft) * (4 / 3) || 0;
  const at = { left: 0, inside: 0, center: (column - wide) / 2, right: column - wide, outside: column - wide }[across.align] ?? across.at - (across.from === "page" ? page : 0);
  // How far under the paragraph's first line it starts, the paragraph beginning with the space over that; one held to the page starts by its paragraph.
  const above = box.isConnected && paragraph ? parseFloat(getComputedStyle(paragraph).marginTop) || 0 : 0;
  const lower = down.from === "paragraph" ? down.at - above : down.from === "line" ? down.at : 0;
  const rest = column - at - wide;
  const toLeft = side === "right" || (side !== "left" && (!column || rest >= at));
  const style = { float: toLeft || wrap === "between" ? "left" : "right", position: "relative", marginTop: `${lower}px`, marginBottom: `${under}px`, lineHeight: "0", fontSize: "0", textIndent: "0" };
  if (lower > 0) style.shapeOutside = `inset(${Math.max(0, lower - over)}px 0 0 0)`;
  if (wrap === "between") Object.assign(style, { width: `calc(100% - ${at}px)`, marginLeft: `${at}px`, height: `${tall}px`, textAlign: "left" });
  else Object.assign(style, { width: `${wide}px`, height: `${tall}px`, marginLeft: `${toLeft ? at : left}px`, marginRight: `${toLeft ? right : rest}px` });
  return style;
}

/** Whether words come before a thing in its paragraph. */
function wordsBefore(box, paragraph) {
  const range = document.createRange();
  range.setStart(paragraph, 0);
  range.setEndBefore(box);
  return range.toString() !== "";
}

/** Has what floats in the pages drawn in `pages`, as docx-preview draws it, stand in no line of its paragraph; `floats` are as tellFloats tells them. */
export function standFloats(pages, floats) {
  if (!floats.length) return;
  // One named later in the file isn't always over one named before: which lies over which is said by itself.
  const over = [...new Set(floats.map(({ order }) => order))].sort((one, other) => one - other);
  for (const page of pages) {
    for (const box of page.querySelectorAll("div[style*='left']")) {
      const nth = Math.round(parseFloat(box.style.left));
      const float = box.style.width === "0px" && box.style.position === "relative" && floats[nth - 1];
      if (!float) continue;
      const paragraph = box.closest("p");
      box.removeAttribute("style");
      if (float.wrap === "none") {
        box.dataset.float = String(nth);
        const rank = over.indexOf(float.order) + 1;
        const layer = float.behind ? rank - over.length - 1 : rank;
        Object.assign(box.style, { position: "absolute", left: "0", top: "0", width: `${float.wide}px`, height: `${float.tall}px`, zIndex: layer, lineHeight: "0", fontSize: "0", textIndent: "0" });
        continue;
      }
      Object.assign(box.style, goRound(box, paragraph, float));
      // The words go round it from its paragraph's first line on, wherever in the paragraph it is named.
      if (paragraph && !box.closest("a, ins, del") && wordsBefore(box, paragraph)) paragraph.prepend(box);
    }
  }
}

/** What a place across, or down, a page is from: where it begins and ends on the page, in the page's pixels. */
function spansOf(box, page) {
  const [sheet, paragraph] = [page.getBoundingClientRect(), box.closest("p") ?? box.parentElement];
  const [paper, lines, words] = [getComputedStyle(page), paragraph.getBoundingClientRect(), box.parentElement.getClientRects()[0]];
  const scale = sheet.width / page.offsetWidth;
  const on = (value, side) => (value - sheet[side]) / scale;
  const [wide, tall] = [page.offsetWidth, parseFloat(paper.minHeight) || page.offsetHeight];
  const [top, right, bottom, left] = ["Top", "Right", "Bottom", "Left"].map((side) => parseFloat(paper[`padding${side}`]) || 0);
  const inward = getComputedStyle(paragraph);
  const column = [on(lines.left, "left") - (parseFloat(inward.marginLeft) || 0), on(lines.right, "left") + (parseFloat(inward.marginRight) || 0)];
  const [before, after] = [[0, left], [wide - right, wide]];
  const [above, below] = [[0, top], [tall - bottom, tall]];
  // A paragraph begins with the space over it.
  const own = [on(lines.top, "top") - (parseFloat(inward.marginTop) || 0), on(lines.bottom, "top")];
  const [character, line] = [[words ? on(words.left, "left") : column[0], column[1]], [words ? on(words.top, "top") : own[0], own[1]]];
  return {
    scale,
    across: { page: [0, wide], margin: [left, wide - right], column, character, leftMargin: before, insideMargin: before, rightMargin: after, outsideMargin: after },
    down: { page: [0, tall], margin: [top, tall - bottom], paragraph: own, line, topMargin: above, insideMargin: above, bottomMargin: below, outsideMargin: below },
  };
}

/** Puts what floats over the words, or behind them, in its place on each of the pages drawn in `root`, laid out: read all at once, then set. */
export function placeFloats(root, floats) {
  const moves = [];
  for (const box of root.querySelectorAll("[data-float]")) {
    const [page, float] = [box.closest("section.docx"), floats[Number(box.dataset.float) - 1]];
    if (!float || !page?.offsetWidth) continue;
    const spans = spansOf(box, page);
    const [now, sheet] = [box.getBoundingClientRect(), page.getBoundingClientRect()];
    for (const [side, way, usual, size] of [["left", "across", "column", float.wide], ["top", "down", "paragraph", float.tall]]) {
      const { from, align, at } = float[way];
      const [start, end] = spans[way][from] ?? spans[way][usual];
      const place = { center: (start + end - size) / 2, right: end - size, bottom: end - size, outside: end - size }[align] ?? start + (align ? 0 : at);
      moves.push([box, side, parseFloat(box.style[side]) + place - (now[side] - sheet[side]) / spans.scale]);
    }
  }
  for (const [box, side, to] of moves) box.style[side] = `${to}px`;
}

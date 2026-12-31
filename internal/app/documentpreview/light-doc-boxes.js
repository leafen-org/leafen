// What a Word document's shape holds beside its words (light-doc-words.js): pictures in their lines, tables round them,
// colors behind its paragraphs, and the number of its page, or of them all, which is another on each page a header's
// shape is on. A deck's box of words, which the shape is drawn as, has none of them. So a picture and a number are
// letters no file has in the words told, and a table its cells' paragraphs one after another, and once the shape is drawn
// the picture, or a place for the number (light-doc-charts.js), takes the letter's place, and the paragraphs their colors
// and their table (standHeld).
import { PAGE } from "./light-page-heads.js";
import { attributeOf, childOf, childrenOf } from "./light-sheet-parts.js";

const EMU = 9525;
/** The first of the letters pictures are told as; there are this many. */
const [LETTER, LETTERS] = [0xe100, 256];
const value = (element, name = "val") => attributeOf(element, name) ?? undefined;
const pixels = (twips) => (Number(twips) || 0) / 15;

/** What a shape holds, told as its words are read: `pictures` in their lines, `tables`, `grounds`, the colors behind its paragraphs by which they are, whether there are `numbers`, and how many paragraphs there are of them all. */
export const nothingHeld = () => ({ pictures: [], tables: [], grounds: new Map(), numbers: false, paragraphs: 0 });

/** A picture in a line, told as a letter; "" for a drawing that is none. */
export function pictureLetter(drawing, held) {
  const [holder] = drawing.children;
  const [picture, size] = [childOf(holder, "graphic", "graphicData", "pic"), childOf(holder, "extent")];
  const id = attributeOf(childOf(picture, "blipFill", "blip"), "embed");
  if (!id || held.pictures.length === LETTERS) return "";
  const cut = childOf(picture, "blipFill", "srcRect");
  const [left, top, right, bottom] = ["l", "t", "r", "b"].map((side) => (Number(cut?.getAttribute(side)) || 0) / 100_000);
  held.pictures.push({ id, wide: Number(size?.getAttribute("cx")) / EMU || 0, tall: Number(size?.getAttribute("cy")) / EMU || 0, cut: { left, top, right, bottom } });
  return String.fromCharCode(LETTER + held.pictures.length - 1);
}

const SIDES = ["top", "right", "bottom", "left"];
/** A border as a page has it; "" where the file says there is none, undefined where it says nothing. */
function borderOf(borders, ...names) {
  const one = names.map((name) => childOf(borders, name)).find(Boolean);
  if (!one) return undefined;
  if (["nil", "none"].includes(value(one))) return "";
  const color = /^[\da-f]{6}$/iu.test(value(one, "color") ?? "") ? `#${value(one, "color")}` : "#000";
  return `${Math.max(1, Math.round((Number(value(one, "sz")) || 4) / 6))}px ${{ double: "double", dashed: "dashed", dotted: "dotted" }[value(one)] ?? "solid"} ${color}`;
}

/** A table's rows, those a content control is round too, but not those of a table in one of its cells. */
const rowsIn = (element) => [...element.children].flatMap((child) => (child.localName === "tr" ? [child] : child.localName === "tbl" ? [] : rowsIn(child)));

/**
 * The table `element` is, with the paragraphs in its cells told by which of the shape's they are: `into(cell)` reads a
 * cell's. `looks` are what else says how it looks, its styles' properties, the nearest first.
 */
export function tellTable(element, held, looks, into) {
  const all = [childOf(element, "tblPr"), ...looks].filter(Boolean);
  const borders = all.map((one) => childOf(one, "tblBorders")).filter(Boolean);
  const margin = (side, usual) => pixels(all.map((one) => value(childOf(one, "tblCellMar", side), "w")).find((said) => said !== undefined) ?? usual);
  const columns = childrenOf(childOf(element, "tblGrid"), "gridCol").map((one) => pixels(value(one, "w")));
  const table = { columns, side: all.map((one) => value(childOf(one, "jc"))).find(Boolean), rows: [] };
  const rows = rowsIn(element);
  const open = new Map(); // the cells that go on down, by their columns
  rows.forEach((row, at) => {
    let column = 0;
    const cells = [];
    for (const cell of childrenOf(row, "tc")) {
      const own = childOf(cell, "tcPr");
      const across = Number(value(childOf(own, "gridSpan"))) || 1;
      const goes = childOf(own, "vMerge");
      const from = held.paragraphs;
      into(cell);
      const edge = (side, index) => {
        const inner = [at > 0, column + across < columns.length, at < rows.length - 1, column > 0][index];
        const names = [side, { left: "start", right: "end" }[side]].filter(Boolean);
        const inside = index % 2 ? "insideV" : "insideH";
        return borderOf(childOf(own, "tcBorders"), ...names) ?? borders.map((one) => borderOf(one, ...(inner ? [inside] : names))).find((said) => said !== undefined) ?? "";
      };
      const ground = value(childOf(own, "shd"), "fill");
      if (goes && value(goes) !== "restart" && open.has(column)) open.get(column).down += 1;
      else {
        const made = {
          from, to: held.paragraphs, across, down: 1, edges: SIDES.map(edge), ground: /^[\da-f]{6}$/iu.test(ground ?? "") ? `#${ground}` : "none",
          stands: { center: "middle", bottom: "bottom" }[value(childOf(own, "vAlign"))] ?? "top",
        };
        cells.push(made);
        if (goes) open.set(column, made);
        else open.delete(column);
      }
      column += across;
    }
    table.rows.push({ cells, tall: pixels(value(childOf(row, "trPr", "trHeight"))) });
  });
  table.inward = [margin("top", 0), margin("right", 108), margin("bottom", 0), margin("left", 108)];
  held.tables.push(table);
}

/**
 * Has what a shape holds stand in it, drawn in `stage`; picture(id) is the address of one, or nothing. A table's words are
 * in line with those over it where the document is laid out as `older` Words do, else its side is.
 */
export function standHeld(stage, held, picture, older) {
  const texts = [];
  const walker = document.createTreeWalker(stage, NodeFilter.SHOW_TEXT);
  while ((held.pictures.length || held.numbers) && walker.nextNode()) texts.push(walker.currentNode);
  const stand = (part) => {
    if (/^[\ue100-\ue1ff]$/u.test(part)) return pictureIn(held.pictures[part.charCodeAt(0) - LETTER], picture);
    return /^[\ue0f0\ue0f1]$/u.test(part) ? placeFor(part) : part;
  };
  for (const text of texts) {
    const stood = text.data.split(/([\ue0f0\ue0f1\ue100-\ue1ff])/u).filter(Boolean).map(stand);
    if (stood.some((one) => typeof one !== "string")) text.replaceWith(...stood);
  }
  const paragraphs = [...stage.querySelectorAll("[data-words]")];
  if (paragraphs.length !== held.paragraphs) return;
  for (const [at, color] of held.grounds) paragraphs[at].style.background = color;
  for (const { columns, rows, inward, side } of held.tables) {
    const [table, group] = [document.createElement("table"), document.createElement("colgroup")];
    const sides = { center: "auto", right: "auto 0", end: "auto 0" }[side] ?? `${older ? -inward[3] : 0}px 0`;
    table.style.cssText = `flex: none; table-layout: fixed; border-collapse: collapse; width: ${columns.reduce((sum, one) => sum + one, 0)}px; margin-inline: ${sides}`;
    group.append(...columns.map((one) => Object.assign(document.createElement("col"), { style: `width: ${one}px` })));
    paragraphs[rows[0]?.cells[0]?.from]?.before(table);
    table.append(group, ...rows.map(({ cells, tall }) => {
      const row = Object.assign(document.createElement("tr"), { style: `height: ${tall}px` });
      row.append(...cells.map(({ from, to, across, down, ground, stands, edges }) => {
        const cell = Object.assign(document.createElement("td"), { colSpan: across, rowSpan: down });
        cell.style.cssText = `padding: ${inward.map((one) => `${one}px`).join(" ")}; vertical-align: ${stands}; background: ${ground}`;
        SIDES.forEach((name, at) => edges[at] && cell.style.setProperty(`border-${name}`, edges[at]));
        cell.append(...paragraphs.slice(from, to));
        return cell;
      }));
      return row;
    }));
  }
}

/** A place for a number of pages, with a digit in it for its line to be as high as one has it. */
function placeFor(letter) {
  const place = Object.assign(document.createElement("span"), { textContent: "0" });
  place.dataset.counts = letter === PAGE ? "page" : "pages";
  return place;
}

/** A picture in a line, what is cut off its sides left out. */
function pictureIn({ id, wide, tall, cut }, address) {
  const box = document.createElement("span");
  box.style.cssText = `display: inline-block; overflow: hidden; width: ${wide}px; height: ${tall}px; vertical-align: baseline`;
  const src = address(id);
  if (!src) return box;
  const [across, down] = [wide / (1 - cut.left - cut.right || 1), tall / (1 - cut.top - cut.bottom || 1)];
  const picture = Object.assign(new Image(), { src, alt: "" });
  picture.style.cssText = `display: block; width: ${across}px; height: ${down}px; margin: ${-cut.top * down}px 0 0 ${-cut.left * across}px; max-width: none`;
  box.append(picture);
  return box;
}

// What the cells of a Word document's tables look like in the light view (light.js), said once for all that look alike.
// Each cell's lines, fill and room are worked out for it (light-table-look.js); but a table of hundreds of rows has some
// ten looks, and with each cell's written on it a browser works every cell out by itself: such a table opened later.

const NAME = /\bcell-look-\d+\b/u;
const GIVEN = "under-given";
/** The looks of the documents drawn, by what they say and by their class. */
const looks = new Map();
const named = new Map();

/** Has a cell docx-preview read, and is to draw, wear the class of its look, which is put to those `worn` in its document. */
export function wearLook(cell, worn) {
  const own = {};
  let says = "";
  for (const name in cell.cssStyle) {
    // What starts so is an attribute, not a style.
    if (name.startsWith("$")) own[name] = cell.cssStyle[name];
    else says += `${name}: ${cell.cssStyle[name]}; `;
  }
  if (!says) return;
  if (!looks.has(says)) looks.set(says, lookSaid(cell.cssStyle));
  const look = looks.get(says);
  worn.add(look);
  cell.cssStyle = own;
  cell.className = cell.className ? `${cell.className} ${look.name}` : look.name;
}

function lookSaid(values) {
  // Written as a browser reads it, each by itself: a file's own words are put in no rule.
  const { style } = document.createElement("i");
  for (const [name, value] of Object.entries(values)) if (name !== "margin-top" && !name.startsWith("$")) style.setProperty(name, value);
  const name = `cell-look-${looks.size + 1}`;
  // Over what a table's style says of its cells, as what is written on a cell itself is: hence the id, which nothing has.
  const look = { name, rule: `td:is(#_, .${name}) { ${style.cssText} }`, less: parseFloat(values["margin-top"]) || 0, below: parseFloat(style.borderBottomWidth) || 0 };
  named.set(name, look);
  return look;
}

/** The rules of the looks `worn` in a document, to be drawn with it. */
export const looksWorn = (worn) => Object.assign(document.createElement("style"), { textContent: [...worn].map(({ rule }) => rule).join("\n") });

const lookOn = (cell) => named.get(NAME.exec(cell.className)?.[0]);

/** How wide the line under a cell is as the file has it. */
export const lineBelow = (cell) => lookOn(cell)?.below ?? 0;

/**
 * The room under a paragraph where it is the last of a cell whose lines take some of it (light-table-look.js stand);
 * undefined for any other, and for one that was given it. A box of its own at each cell's end cost a table of six hundred
 * rows a tenth of a second, and asking for each one's own room a tenth of that: `known` holds it for those that wear the same.
 */
export function underLast(paragraph, known) {
  const cell = paragraph.parentElement;
  const less = cell.tagName === "TD" && !paragraph.nextElementSibling && lookOn(cell)?.less;
  if (!less || paragraph.classList.contains(GIVEN)) return undefined;
  const row = cell.parentElement;
  const worn = [paragraph.className, paragraph.style.marginBottom, cell.className, row.className, row.closest("table").className].join("|");
  if (!known.has(worn)) known.set(worn, parseFloat(getComputedStyle(paragraph).marginBottom) + less);
  return known.get(worn);
}
/** Gives a paragraph the room under it (underLast), once: its lines are spaced again as its letters' faces come. */
export function giveUnder(paragraph, room) {
  paragraph.style.marginBottom = `${room.toFixed(3)}px`;
  paragraph.classList.add(GIVEN);
}

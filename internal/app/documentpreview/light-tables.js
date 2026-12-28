// Where a Word document's tables stand and how far their words keep from their lines, for the light view (light.js), as
// the file's editor has them. docx-preview reads neither how far a table is set in from the margin, nor a cell's margins
// where the file names them by where the reading starts and ends; and it gives a table that names no style nothing of the
// file's usual one, so that its words stood against its lines. What it would pass over is said in words it keeps
// (tablesSaid), and what a table's cells have by no rule of its own is given to them before they are drawn (dressTables),
// their lines and fills among it (light-table-look.js).
import { lookOf, ROW_LINES } from "./light-table-look.js";

const SET_IN = /<(\w+):tblInd\b[^>]*?\s\1:w="(-?\d+)"[^>]*\/>/gu;
const MARGINS = /<(\w+):(tblCellMar|tcMar)>.*?<\/\1:\2>/gsu;
const SIDES = ["left", "right", "top", "bottom"];
const CELL_ROOM = { left: "5.4pt", right: "5.4pt" };
// With what they were before a tracked change (tblPrChange), last among them, a set of its own.
const OWN = /<(\w+):tblPr>(.*?)((?:<\1:tblPrChange\b.*?<\/\1:tblPrChange>)?<\/\1:tblPr>)/gsu;
const BETWEEN = /<(\w+):inside(H|V)\b([^>]*)\/>/gu;
// What a row has otherwise than its table, with what that was before a tracked change, and then what it has of its own.
const OF_ROW = /<(\w+):tblPrEx>(.*?)(?:<\1:tblPrExChange\b.*?<\/\1:tblPrExChange>)?<\/\1:tblPrEx>(\s*<\1:trPr\b[^>]*>)?/gsu;
const LINES = /<(\w+):tblBorders>(.*?)<\/\1:tblBorders>/su;
const LINE = /<\w+:(\w+)\b([^>]*)\/>/gu;
const EXACT = /<(\w+):trHeight\b[^>]*:hRule="exact"[^>]*\/>/gu;

/**
 * A part of the file with its tables' places said in words docx-preview keeps; its styles', of cells' margins alone. The
 * lines between a table's cells are said as a paragraph's over it and at its left, which no table has, and a row of
 * exactly so high as one in the last of its parts (light-table-look.js).
 */
export function tablesSaid(xml, styles = false) {
  const said = xml.includes(":start ") || xml.includes(":end ")
    ? xml.replace(MARGINS, (margins) => margins.replace(/(<\w+:)start\b/gu, "$1left").replace(/(<\w+:)end\b/gu, "$1right"))
    : xml;
  if (styles) return said;
  return said.replace(SET_IN, '<$1:tblInd $1:left="$2"/>').replace(EXACT, '$&<$1:cnfStyle $1:val="000000001000"/>').replace(OF_ROW, rowSaid).replace(OWN, (table, w, own, end) => {
    const between = [...own.matchAll(BETWEEN)].map(([, , way, line]) => `<${w}:${way === "H" ? "top" : "left"}${line}/>`).join("");
    return between ? `<${w}:tblPr>${own}<${w}:pBdr>${between}</${w}:pBdr>${end}` : table;
  });
}

/**
 * A row's own lines, over its table's, said as where its words stand in a line, which no row says: docx-preview would drop
 * those between its cells, and all of them where the row says anything else of itself.
 */
function rowSaid(row, w, over, own = "") {
  const lines = LINES.exec(over)?.[2];
  if (!lines) return row;
  const handed = [...lines.matchAll(LINE)].map(([, side, says]) => `${side} ${[...says.matchAll(/:(\w+)="([^"\s;=]*)"/gu)].map(([, name, value]) => `${name}=${value}`).join(" ")};`).join("");
  const alignment = `<${w}:textAlignment ${w}:val="${ROW_LINES}${handed}"/>`;
  return own && !own.endsWith("/>") ? own + alignment : `<${w}:trPr>${alignment}</${w}:trPr>`;
}

/** Gives the tables of a document docx-preview read, and is to draw, what their own words leave out of them; `styleOf` its table styles (tableStyles). */
export function dressTables(model, styleOf) {
  const styles = new Map();
  let usual;
  for (const style of model.stylesPart?.styles ?? []) {
    if (style.target !== "table") continue;
    styles.set(style.id, style);
    if (style.isDefault) usual = style.id;
  }
  const partsOf = function* (id) {
    for (const seen = new Set(); styles.has(id) && !seen.has(id); id = styles.get(id).basedOn) {
      yield* [...styles.get(id).styles].reverse();
      seen.add(id);
    }
  };
  // What a style says of every cell; nothing where it says it otherwise of some, as of a first row's.
  const given = (id, key) => {
    let every;
    for (const { target, values } of partsOf(id)) {
      if (values?.[key] === undefined) continue;
      if (target !== "td") return undefined;
      every ??= values[key];
    }
    return every;
  };
  const unsaid = (id, key) => [...partsOf(id)].every(({ values }) => values?.[key] === undefined);
  const dress = (element, within) => {
    if (element.type === "table") {
      const place = element.cssStyle ?? {};
      // Set in from the margin it starts at: in the middle, at the other one or among the words round it, it isn't.
      if (place["margin-left"] === "auto" || place.float) delete place["margin-inline-start"];
      // One in another's cell takes nothing of the other's, whose style's rules reach its cells too.
      const cells = (element.cellStyle ??= {});
      if (!element.styleName || within) {
        const give = (key, none) => {
          const value = given(element.styleName ?? usual, key) ?? (element.styleName ? undefined : none);
          if (value !== undefined) cells[key] ??= value;
        };
        for (const side of SIDES) if (!CELL_ROOM[side] || !unsaid(element.styleName ?? usual, `padding-${side}`)) give(`padding-${side}`, "0");
      }
      // Where nothing says how far a cell's words keep from its sides, Word's own usual.
      for (const side in CELL_ROOM) if (unsaid(element.styleName ?? usual, `padding-${side}`)) cells[`padding-${side}`] ??= CELL_ROOM[side];
      lookOf(element, styleOf);
    }
    element.children?.forEach((child) => dress(child, within || element.type === "table"));
  };
  dress(model.documentPart.body, false);
  for (const { rootElement } of model.parts) if (["header", "footer"].includes(rootElement?.type)) dress(rootElement, false);
  for (const part of [model.footnotesPart, model.endnotesPart]) part?.notes?.forEach((note) => dress(note, false));
}

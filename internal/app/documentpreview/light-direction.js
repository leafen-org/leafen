// Which way a Word document reads, as its file has it, for the light view (light.js): its paragraphs, and the tables it
// lays out from the right, their first column at the right. docx-preview reads a paragraph from the right where the file
// says so, but knows nothing of a table's side, nor of a paragraph turned back to the left under a style that reads from
// the right; and it takes the sides the file names for the screen's own, where a file names those of the reading
// direction: a paragraph read from the right and set "left" starts at the right, where it starts to read, and a table
// laid out from the right has its cells' "left" line at their right. So before docx-preview reads the file, what it
// would pass over is said in words it keeps (directed), and before it draws it, the sides are the screen's
// (layDirections). A document that says none of it is drawn as it was. Where its tables stand is said with it
// (light-tables.js), as a table's place is counted from the side it is laid out from.
import { wearLook } from "./light-cell-looks.js";
import { dressTables, tablesSaid } from "./light-tables.js";

const TURNED_BACK = /<(\w+):bidi\s+\1:val="(?:0|false|off)"\s*\/>/gu;
const TABLE_SIDE = /<(\w+):bidiVisual\b/gu;
// Kept as it is written by docx-preview, and no place of a line's letters a file may name.
const FROM_LEFT = "from-left";
const OTHER = { left: "right", right: "left" };

/** A part of the file with what docx-preview passes over said in words it keeps; its styles' (`styles`), of paragraphs alone. */
export function directed(given, styles = false) {
  const xml = given.includes(":tbl") ? tablesSaid(given, styles) : given;
  if (!xml.includes(":bidi")) return xml;
  const said = xml.replace(TURNED_BACK, `<$1:textAlignment $1:val="${FROM_LEFT}"/>`);
  return styles ? said : said.replace(TABLE_SIDE, "<$1:bidi");
}

/** Has values that say a paragraph is turned back to the left (directed) say it as docx-preview draws it. */
function turnBack(values) {
  if (values?.["vertical-align"] !== FROM_LEFT) return;
  delete values["vertical-align"];
  values.direction = "ltr";
}

/** Has a cell's lines at its two sides change places. */
function turnLines(style) {
  if (!style) return;
  const { "border-left": left, "border-right": right } = style;
  for (const [side, line] of [["border-left", right], ["border-right", left]]) {
    if (line === undefined) delete style[side];
    else style[side] = line;
  }
}

/** Lays out a table the file has from the right (light.css .from-right): at the page's right unless it is set elsewhere. */
function layTable(table) {
  const style = table.cssStyle ?? {};
  // Where the table stands, not its words: those of a cell start where each paragraph does.
  if (style["text-align"] === "left") delete style["text-align"];
  if (style.direction !== "rtl") return;
  delete style.direction;
  table.className = [table.className, "from-right"].filter(Boolean).join(" ");
  if (!style.float && !(style["margin-left"] === "auto" && style["margin-right"] === "auto")) {
    const atEnd = style["margin-left"] === "auto";
    if (atEnd) delete style["margin-inline-start"];
    style["margin-left"] = atEnd ? "0" : "auto";
    if (atEnd) style["margin-right"] = "auto";
  }
  turnLines(table.cellStyle);
  for (const row of table.children ?? []) for (const cell of row.children ?? []) turnLines(cell.cssStyle);
}

/** Has what docx-preview read of a file (directed) stand at the sides the file means, before it is drawn, its cells' looks put to those `worn`. */
export function layDirections(model, styleOf, worn) {
  dressTables(model, styleOf);
  const styles = new Map();
  let usual = null;
  let whole = null;
  for (const style of model.stylesPart?.styles ?? []) {
    const values = style.styles.find(({ target }) => target === "p")?.values;
    turnBack(values);
    if (style.id == null) whole = values ?? whole;
    else styles.set(style.id, { values, basedOn: style.basedOn });
    if (style.isDefault && style.target === "p") usual = style.id;
  }
  const given = (id, key) => {
    for (const seen = new Set(); styles.has(id) && !seen.has(id); id = styles.get(id).basedOn) {
      const said = styles.get(id).values?.[key];
      if (said !== undefined) return said;
      seen.add(id);
    }
    return undefined;
  };
  const lay = (element, tableStyle) => {
    if (element.type === "table") layTable(element);
    if (element.type === "cell") wearLook(element, worn);
    if (element.type === "paragraph") {
      const own = (element.cssStyle ??= {});
      turnBack(own);
      const said = (key) => own[key] ?? given(element.styleName ?? usual, key) ?? given(tableStyle, key) ?? whole?.[key];
      const side = said("direction") === "rtl" ? OTHER[said("text-align")] : undefined;
      if (side) own["text-align"] = side;
    }
    const inside = element.type === "table" ? element.styleName : tableStyle;
    element.children?.forEach((child) => lay(child, inside));
  };
  lay(model.documentPart.body);
  for (const { rootElement } of model.parts) if (["header", "footer"].includes(rootElement?.type)) lay(rootElement);
  for (const part of [model.footnotesPart, model.endnotesPart]) part?.notes?.forEach((note) => lay(note));
}

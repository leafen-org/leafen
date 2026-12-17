// What the light view of a sheet (light-sheet.js) reads of a workbook that SheetJS doesn't keep: the widest
// digit of its face, each sheet's part in the file and its own default sizes.
import { partText } from "./light-looks.js";

// digitWidth is the widest digit of a font from the file's styles, in whole pixels. Calibri's digits are
// 1038/2048 of an em, as Carlito's, its stand-in; a face the computer lacks falls back to
// them; another face is measured as this page draws it.
export function digitWidth(font) {
  const px = (Number(font?.sz) || 11) * 4 / 3;
  const face = String(font?.name || "Calibri").replace(/["\\]/g, "");
  const calibri = Math.round(px * 1038 / 2048);
  const context = /^calibri( light)?$/i.test(face) ? null : document.createElement("canvas").getContext("2d");
  if (!context) return calibri;
  const width = (fallback) => {
    context.font = `${px}px "${face}", ${fallback}`;
    return context.measureText("0123456789").width;
  };
  if (width("monospace") !== width("serif")) return calibri;
  let widest = 0;
  for (const digit of "0123456789") widest = Math.max(widest, context.measureText(digit).width);
  return Math.round(widest) || calibri;
}

// sheetParts names each sheet's part in the file (read with bookFiles): the workbook names each by relationship.
export function sheetParts(book) {
  const parts = new Map();
  const workbook = String(book.Directory?.workbooks?.[0] || "xl/workbook.xml").replace(/^\//, "");
  const folder = workbook.slice(0, workbook.lastIndexOf("/") + 1);
  const value = (tag, name) => tag.match(new RegExp(`\\s${name}="([^"]*)"`))?.[1];
  const words = (raw = "") => raw.replace(/&(lt|gt|quot|apos|amp);/g, (_, entity) => ({ lt: "<", gt: ">", quot: "\"", apos: "'", amp: "&" })[entity]);
  const targets = new Map();
  for (const [tag] of partText(book, `${folder}_rels/${workbook.slice(folder.length)}.rels`).matchAll(/<Relationship\b[^>]*>/g)) {
    targets.set(value(tag, "Id"), value(tag, "Target"));
  }
  for (const [tag] of partText(book, workbook).matchAll(/<sheet\b[^>]*>/g)) {
    const target = targets.get(value(tag, "\\w+:id"));
    if (target) parts.set(words(value(tag, "name")), target.startsWith("/") ? target.slice(1) : folder + target);
  }
  return parts;
}

// sheetFormats reads each sheet's own default column width and row height (its sheetFormatPr), which SheetJS
// doesn't keep, from the head of its part: sheetFormatPr comes before the sheet's cells.
export function sheetFormats(book, parts) {
  const formats = new Map();
  for (const [name, part] of parts) {
    const format = partText(book, part, 4096).match(/<sheetFormatPr\b[^>]*>/)?.[0] ?? "";
    const number = (key, otherwise) => {
      const said = Number(format.match(new RegExp(`\\s${key}="([^"]*)"`))?.[1] ?? NaN);
      return Number.isFinite(said) && said >= 0 ? said : otherwise;
    };
    formats.set(name, { columnWidth: number("defaultColWidth", null), rowPoints: number("defaultRowHeight", null) });
  }
  return formats;
}

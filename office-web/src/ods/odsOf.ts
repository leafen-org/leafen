// A workbook (.xlsx) as an OpenDocument spreadsheet (.ods), made here in the
// browser of the bytes given: the file the drive has, for File › Download, or
// the published copy, for a sheet published as ODS. Values, formulas, number
// formats, fonts, fills, borders, alignment, merged cells, column widths and
// row heights, hidden rows, columns and sheets, notes, links, names, filters'
// buttons and frozen panes are carried; what isn't — charts, pictures and
// shapes, conditional formatting, data validation, pivot tables, sparklines,
// tables' looks, and formulas with no OpenFormula form, kept as their values
// — is counted, for the person to be told.
import { bookOf, type Book, type Left } from "./xlsxBook";
import { stylesFor, fontProperties } from "./odsLooks";
import { openFormulaOf } from "./odsFormula";
import { filterAddress, namedExpressions, tableOf } from "./odsSheet";
import { escaped } from "./odsText";
import { zipOf } from "./odsZip";
import { partsOf } from "./xlsxParts";

export type { Left };
export const odsType = "application/vnd.oasis.opendocument.spreadsheet";

const spaces = [
  'xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"', 'xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"',
  'xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"', 'xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"',
  'xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"', 'xmlns:xlink="http://www.w3.org/1999/xlink"', 'xmlns:dc="http://purl.org/dc/elements/1.1/"',
  'xmlns:number="urn:oasis:names:tc:opendocument:xmlns:datastyle:1.0"', 'xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"',
  'xmlns:of="urn:oasis:names:tc:opendocument:xmlns:of:1.2"', 'xmlns:tableooo="http://openoffice.org/2009/table"', 'xmlns:meta="urn:oasis:names:tc:opendocument:xmlns:meta:1.0"',
  'xmlns:config="urn:oasis:names:tc:opendocument:xmlns:config:1.0"', 'xmlns:ooo="http://openoffice.org/2004/office"', 'xmlns:css3t="http://www.w3.org/TR/css3-text/"',
].join(" ");
const head = '<?xml version="1.0" encoding="UTF-8"?>\n';

/** The workbook's names that have a form in OpenFormula: each tried with the others, till none falls away. */
function carriedNames(book: Book): Set<string> {
  const all = [...book.names, ...book.sheets.flatMap((sheet) => sheet.names)];
  const carried = new Set(all.map((one) => one.name.toUpperCase()));
  for (let changed = true; changed; ) {
    changed = false;
    for (const one of all) {
      if (carried.has(one.name.toUpperCase()) && !openFormulaOf(one.text, { rows: 0, cols: 0 }, carried)) {
        carried.delete(one.name.toUpperCase());
        changed = true;
      }
    }
  }
  return carried;
}

/** Where the person stood in each sheet and which sheet was shown, as LibreOffice keeps a view: the rows and columns kept still. */
function settingsOf(book: Book): string {
  const item = (name: string, type: string, value: string | number) => `<config:config-item config:name="${name}" config:type="${type}">${value}</config:config-item>`;
  const tables = book.sheets.filter((sheet) => sheet.frozen && (sheet.frozen.cols || sheet.frozen.rows)).map((sheet) => {
    const { cols, rows } = sheet.frozen!;
    return `<config:config-item-map-entry config:name="${escaped(sheet.name)}">${[
      item("HorizontalSplitMode", "short", cols ? 2 : 0), item("VerticalSplitMode", "short", rows ? 2 : 0), item("HorizontalSplitPosition", "int", cols),
      item("VerticalSplitPosition", "int", rows), item("ActiveSplitRange", "short", rows ? 2 : 3), item("PositionLeft", "int", 0), item("PositionRight", "int", cols),
      item("PositionTop", "int", 0), item("PositionBottom", "int", rows),
    ].join("")}</config:config-item-map-entry>`;
  }).join("");
  const shown = book.sheets[book.active]?.hidden === false ? book.sheets[book.active] : book.sheets.find((sheet) => !sheet.hidden);
  return `${head}<office:document-settings ${spaces} office:version="1.3"><office:settings><config:config-item-set config:name="ooo:view-settings">` +
    `<config:config-item-map-indexed config:name="Views"><config:config-item-map-entry>${item("ViewId", "string", "view1")}` +
    `${tables ? `<config:config-item-map-named config:name="Tables">${tables}</config:config-item-map-named>` : ""}${item("ActiveTable", "string", escaped(shown?.name ?? ""))}` +
    `</config:config-item-map-entry></config:config-item-map-indexed></config:config-item-set></office:settings></office:document-settings>`;
}

/** The ODS made of a workbook's bytes, and what it leaves out; null where the bytes aren't a workbook read here. */
export async function odsOf(bytes: Uint8Array): Promise<{ bytes: Uint8Array; left: Left } | null> {
  const parts = partsOf(bytes);
  const book = parts ? await bookOf(parts) : null;
  if (!book) return null;
  const styles = stylesFor(book.looks.looks, book.looks.base);
  const names = carriedNames(book);
  const tables = book.sheets.map((sheet) => tableOf(sheet, book, styles, names)).join("");
  const global = namedExpressions(book.names, book, names);
  const filters = book.sheets.filter((sheet) => sheet.filter).map((sheet, at) =>
    `<table:database-range table:name="__Anonymous_Sheet_DB__${at}" table:target-range-address="${escaped(filterAddress(sheet.name, sheet.filter!))}" table:display-filter-buttons="true"/>`).join("");
  const nullDate = book.date1904 ? '<table:calculation-settings><table:null-date table:date-value="1904-01-01"/></table:calculation-settings>' : "";
  const content = `${head}<office:document-content ${spaces} office:version="1.3"><office:automatic-styles>${styles.written()}</office:automatic-styles>` +
    `<office:body><office:spreadsheet>${nullDate}${tables}${global ? `<table:named-expressions>${global}</table:named-expressions>` : ""}` +
    `${filters ? `<table:database-ranges>${filters}</table:database-ranges>` : ""}</office:spreadsheet></office:body></office:document-content>`;
  const base = fontProperties({ ...book.looks.base, bold: book.looks.base.bold ?? false, italic: book.looks.base.italic ?? false });
  const stylesXml = `${head}<office:document-styles ${spaces} office:version="1.3"><office:styles>` +
    `<style:default-style style:family="table-cell">${base}</style:default-style>` +
    `<style:style style:name="Default" style:family="table-cell">${base}</style:style></office:styles>` +
    `<office:automatic-styles><style:page-layout style:name="pm1"/></office:automatic-styles>` +
    `<office:master-styles><style:master-page style:name="Default" style:page-layout-name="pm1"/></office:master-styles></office:document-styles>`;
  const meta = `${head}<office:document-meta ${spaces} office:version="1.3"><office:meta><meta:generator>Leafen</meta:generator></office:meta></office:document-meta>`;
  const entry = (path: string, type: string) => `<manifest:file-entry manifest:full-path="${path}" manifest:media-type="${type}"/>`;
  const manifest = `${head}<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.3">` +
    `<manifest:file-entry manifest:full-path="/" manifest:version="1.3" manifest:media-type="${odsType}"/>${entry("content.xml", "text/xml")}${entry("styles.xml", "text/xml")}` +
    `${entry("meta.xml", "text/xml")}${entry("settings.xml", "text/xml")}</manifest:manifest>`;
  const encoded = (text: string) => new TextEncoder().encode(text);
  const made = await zipOf([
    ["mimetype", encoded(odsType), true], ["content.xml", encoded(content), false], ["styles.xml", encoded(stylesXml), false],
    ["meta.xml", encoded(meta), false], ["settings.xml", encoded(settingsOf(book)), false], ["META-INF/manifest.xml", encoded(manifest), false],
  ]);
  return { bytes: made, left: book.left };
}

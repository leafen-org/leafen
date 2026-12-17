// An Excel file of sheets built cell by cell. A formula is put with the value
// it comes to, so that a screen that doesn't calculate shows it too.
import { contentTypes, escape, fontsOf, properties, relations, theme, zip } from "./package.mjs";

const main = 'xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"';
const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ";
export const column = (at) => (at < 26 ? "" : letters[Math.floor(at / 26) - 1]) + letters[at % 26];
const placed = (ref) => {
  const [, name, row] = /^([A-Z]+)(\d+)$/u.exec(ref);
  return { col: [...name].reduce((sum, letter) => sum * 26 + letters.indexOf(letter) + 1, 0) - 1, row: Number(row) };
};
/** A day as Excel counts it. */
export const day = (text) => Math.round((Date.parse(`${text}T00:00:00Z`) - Date.UTC(1899, 11, 30)) / 86_400_000);

/** A sheet to fill: its columns' widths in letters, and what stays in view, how it prints, its choices and its colouring rules. */
export function sheet(name, widths, options = {}) {
  const cells = new Map();
  const heights = new Map();
  const merges = [];
  const made = {
    name, widths, options, cells, heights, merges,
    put(ref, value, style = {}) {
      cells.set(ref, { ...placed(ref), value, style });
      return made;
    },
    formula(ref, formula, value, style = {}) {
      cells.set(ref, { ...placed(ref), formula, value, style });
      return made;
    },
    /** Values side by side from a cell on, all of a style or each of its own. */
    row(ref, values, style = {}) {
      const from = placed(ref);
      values.forEach((value, at) => made.put(`${column(from.col + at)}${from.row}`, value, Array.isArray(style) ? style[at] : style));
      return made;
    },
    /** One cell over many, all of them of its style. */
    merge(range, value, style = {}) {
      const [from, to] = range.split(":").map(placed);
      for (let row = from.row; row <= to.row; row++) for (let col = from.col; col <= to.col; col++) made.put(`${column(col)}${row}`, null, style);
      made.put(range.split(":")[0], value, style);
      merges.push(range);
      return made;
    },
    tall(row, points) {
      heights.set(row, points);
      return made;
    },
  };
  return made;
}

export function xlsx(title, look, sheets, language) {
  const fonts = fontsOf(language);
  const letter = language === "ko" ? fonts.ea : fonts.latin;
  const kept = { fonts: [`<font><sz val="11"/><color rgb="FF1F1F1F"/><name val="${letter}"/><family val="2"/></font>`], fills: ['<fill><patternFill patternType="none"/></fill>', '<fill><patternFill patternType="gray125"/></fill>'],
    borders: ["<border><left/><right/><top/><bottom/><diagonal/></border>"], formats: [], cells: ['<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"><alignment vertical="center"/></xf>'], changed: [] };
  const index = (list, xml) => {
    const at = list.indexOf(xml);
    return at < 0 ? list.push(xml) - 1 : at;
  };
  const colourOf = (value) => look[value] ?? value;
  const styled = ({ bold, italic, size = 11, colour = "1F1F1F", fill, line, align, wrap, format, top, strike }) => {
    const font = index(kept.fonts, `<font>${bold ? "<b/>" : ""}${italic ? "<i/>" : ""}${strike ? "<strike/>" : ""}<sz val="${size}"/><color rgb="FF${colourOf(colour)}"/><name val="${letter}"/><family val="2"/></font>`);
    const fillAt = fill ? index(kept.fills, `<fill><patternFill patternType="solid"><fgColor rgb="FF${colourOf(fill)}"/><bgColor indexed="64"/></patternFill></fill>`) : 0;
    const side = (name) => (line === "all" || line === name ? `<${name} style="thin"><color rgb="FF${line === "all" ? "D0D0D0" : colourOf("accent")}"/></${name}>` : `<${name}/>`);
    const border = line ? index(kept.borders, `<border>${["left", "right", "top", "bottom"].map(side).join("")}<diagonal/></border>`) : 0;
    const formatAt = format ? 164 + index(kept.formats, format) : 0;
    const alignment = `<alignment vertical="${top ? "top" : "center"}"${align ? ` horizontal="${align}"` : ""}${wrap ? ' wrapText="1"' : ""}${align === "left" ? ' indent="0"' : ""}/>`;
    return index(kept.cells, `<xf numFmtId="${formatAt}" fontId="${font}" fillId="${fillAt}" borderId="${border}" xfId="0" applyNumberFormat="1" applyFont="1" applyFill="1" applyBorder="1" applyAlignment="1">${alignment}</xf>`);
  };
  const drawn = ({ name, widths, options, cells, heights, merges }, at) => {
    const rows = new Map();
    for (const [ref, cell] of cells) rows.set(cell.row, [...(rows.get(cell.row) ?? []), { ref, ...cell }]);
    for (const row of heights.keys()) if (!rows.has(row)) rows.set(row, []);
    const one = ({ ref, formula, value, style }) => {
      const open = `<c r="${ref}" s="${styled(style)}"`;
      const told = formula ? `<f>${escape(formula)}</f>` : "";
      if (value === null || value === undefined) return formula ? `${open}>${told}</c>` : `${open}/>`;
      if (typeof value === "number") return `${open}>${told}<v>${value}</v></c>`;
      return formula ? `${open} t="str">${told}<v>${escape(value)}</v></c>` : `${open} t="inlineStr"><is><t xml:space="preserve">${escape(value)}</t></is></c>`;
    };
    const data = [...rows].sort(([a], [b]) => a - b).map(([row, of]) =>
      `<row r="${row}"${heights.has(row) ? ` ht="${heights.get(row)}" customHeight="1"` : ""}>${of.sort((a, b) => a.col - b.col).map(one).join("")}</row>`).join("");
    const rules = (options.rules ?? []).map(({ range, formula, fill, colour, strike }, priority) => {
      const changed = index(kept.changed, `<dxf>${colour || strike ? `<font>${strike ? "<strike/>" : ""}${colour ? `<color rgb="FF${colourOf(colour)}"/>` : ""}</font>` : ""}${fill ? `<fill><patternFill patternType="solid"><fgColor rgb="FF${colourOf(fill)}"/><bgColor rgb="FF${colourOf(fill)}"/></patternFill></fill>` : ""}</dxf>`);
      return `<conditionalFormatting sqref="${range}"><cfRule type="expression" dxfId="${changed}" priority="${priority + 1}"><formula>${escape(formula)}</formula></cfRule></conditionalFormatting>`;
    }).join("");
    const choices = options.choices ?? [];
    const freeze = options.freeze ? placed(options.freeze) : null;
    const pane = freeze ? `<pane${freeze.col ? ` xSplit="${freeze.col}"` : ""}${freeze.row > 1 ? ` ySplit="${freeze.row - 1}"` : ""} topLeftCell="${options.freeze}" activePane="${freeze.col ? (freeze.row > 1 ? "bottomRight" : "topRight") : "bottomLeft"}" state="frozen"/>` : "";
    return `<worksheet ${main}><sheetPr><tabColor rgb="FF${look.accent}"/><pageSetUpPr fitToPage="1"/></sheetPr>` +
      `<sheetViews><sheetView showGridLines="0"${at === 0 ? ' tabSelected="1"' : ""} workbookViewId="0">${pane}</sheetView></sheetViews><sheetFormatPr defaultRowHeight="18" customHeight="1"/>` +
      `<cols>${widths.map((width, n) => `<col min="${n + 1}" max="${n + 1}" width="${width}" customWidth="1"/>`).join("")}</cols><sheetData>${data}</sheetData>` +
      `${merges.length ? `<mergeCells count="${merges.length}">${merges.map((range) => `<mergeCell ref="${range}"/>`).join("")}</mergeCells>` : ""}${rules}` +
      `${choices.length ? `<dataValidations count="${choices.length}">${choices.map(({ range, of }) => `<dataValidation type="list" allowBlank="1" showErrorMessage="1" sqref="${range}"><formula1>"${escape(of.join(","))}"</formula1></dataValidation>`).join("")}</dataValidations>` : ""}` +
      `<pageMargins left="0.5" right="0.5" top="0.6" bottom="0.6" header="0.3" footer="0.3"/><pageSetup paperSize="9" orientation="${options.landscape ? "landscape" : "portrait"}" fitToWidth="1" fitToHeight="0"/></worksheet>`;
  };
  const parts = Object.fromEntries(sheets.map((one, at) => [`xl/worksheets/sheet${at + 1}.xml`, drawn(one, at)]));
  const listed = (name, items, inner = items.join("")) => `<${name} count="${items.length}">${inner}</${name}>`;
  const styles = `<styleSheet ${main}>${kept.formats.length ? listed("numFmts", kept.formats, kept.formats.map((format, at) => `<numFmt numFmtId="${164 + at}" formatCode="${escape(format)}"/>`).join("")) : ""}` +
    `${listed("fonts", kept.fonts)}${listed("fills", kept.fills)}${listed("borders", kept.borders)}<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
    `${listed("cellXfs", kept.cells)}<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>${listed("dxfs", kept.changed)}</styleSheet>`;
  const sheetRelations = Object.fromEntries(sheets.map((_, at) => [`rId${at + 1}`, ["worksheet", `worksheets/sheet${at + 1}.xml`]]));
  return zip({
    "[Content_Types].xml": contentTypes({
      "xl/workbook.xml": "officedocument.spreadsheetml.sheet.main", "xl/styles.xml": "officedocument.spreadsheetml.styles", "xl/theme/theme1.xml": "officedocument.theme",
      ...Object.fromEntries(Object.keys(parts).map((part) => [part, "officedocument.spreadsheetml.worksheet"])),
    }),
    ...properties(title, "xl/workbook.xml"),
    "xl/workbook.xml": `<workbook ${main} xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><bookViews><workbookView xWindow="0" yWindow="0" windowWidth="24000" windowHeight="14000"/></bookViews>` +
      `<sheets>${sheets.map(({ name }, at) => `<sheet name="${escape(name)}" sheetId="${at + 1}" r:id="rId${at + 1}"/>`).join("")}</sheets></workbook>`,
    "xl/_rels/workbook.xml.rels": relations({ ...sheetRelations, rId90: ["styles", "styles.xml"], rId91: ["theme", "theme/theme1.xml"] }),
    ...parts,
    "xl/styles.xml": styles,
    "xl/theme/theme1.xml": theme(look, fonts),
  });
}

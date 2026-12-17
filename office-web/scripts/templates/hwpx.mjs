// A Hangul file (HWPX) of blocks, as Korean offices write them: the blank
// file of the Hangul Documents app with the looks the blocks need added to
// its letters, paragraphs and lines. Sizes are HWPUNIT, 7200 to an inch.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { inflateRawSync } from "node:zlib";
import { escape, pieces, zip } from "./package.mjs";

const blankFile = resolve(import.meta.dirname, "../../../builtin-apps/hwp-viewer/templates/blank.hwpx");
const pageWidth = 42520;

function unzip(bytes) {
  const parts = {};
  let at = bytes.readUInt32LE(bytes.length - 6);
  while (bytes.readUInt32LE(at) === 0x02014b50) {
    const [packed, named, extra, comment] = [bytes.readUInt32LE(at + 20), bytes.readUInt16LE(at + 28), bytes.readUInt16LE(at + 30), bytes.readUInt16LE(at + 32)];
    const from = bytes.readUInt32LE(at + 42);
    const start = from + 30 + bytes.readUInt16LE(from + 26) + bytes.readUInt16LE(from + 28);
    const held = bytes.subarray(start, start + packed);
    parts[bytes.toString("utf8", at + 46, at + 46 + named)] = bytes.readUInt16LE(at + 10) ? inflateRawSync(held) : Buffer.from(held);
    at += 46 + named + extra + comment;
  }
  return parts;
}

/** Adds an item after a list's last, its count one more; its ID is its place. */
function listed(header, list, item) {
  const opened = new RegExp(`<hh:${list} itemCnt="(\\d+)">`, "u").exec(header);
  const id = Number(opened[1]);
  const end = header.indexOf(`</hh:${list}>`);
  return { id, header: (header.slice(0, end) + item(id) + header.slice(end)).replace(opened[0], `<hh:${list} itemCnt="${id + 1}">`) };
}

const seven = ["hangul", "latin", "hanja", "japanese", "other", "symbol", "user"];
const each = (value) => seven.map((name) => `${name}="${value}"`).join(" ");

export function hwpx(title, look, blocks) {
  const parts = unzip(readFileSync(blankFile));
  let header = parts["Contents/header.xml"].toString("utf8");
  const looks = new Map();
  const kept = (list, key, item) => {
    const named = `${list}:${key}`;
    if (!looks.has(named)) {
      const added = listed(header, list, item);
      header = added.header;
      looks.set(named, added.id);
    }
    return looks.get(named);
  };
  // Letters: serif (함초롬바탕) unless `sans`, a size in points.
  const letters = ({ size = 10.5, bold, colour = "000000", sans } = {}) => kept("charProperties", [size, bold, colour, sans].join(), (id) =>
    `<hh:charPr id="${id}" height="${Math.round(size * 100)}" textColor="#${look[colour] ?? colour}" shadeColor="none" useFontSpace="0" useKerning="0" symMark="NONE" borderFillIDRef="2">` +
    `<hh:fontRef ${each(sans ? 0 : 1)}/><hh:ratio ${each(100)}/><hh:spacing ${each(0)}/><hh:relSz ${each(100)}/><hh:offset ${each(0)}/>${bold ? "<hh:bold/>" : ""}` +
    '<hh:underline type="NONE" shape="SOLID" color="#000000"/><hh:strikeout shape="NONE" color="#000000"/><hh:outline type="NONE"/><hh:shadow type="NONE" color="#B2B2B2" offsetX="10" offsetY="10"/></hh:charPr>');
  const paragraphs = ({ align = "JUSTIFY", left = 0, hang = 0, before = 0, after = 0, spacing = 160 } = {}) => kept("paraProperties", [align, left, hang, before, after, spacing].join(), (id) => {
    const of = `<hh:margin><hc:intent value="${-hang}" unit="HWPUNIT"/><hc:left value="${left + hang}" unit="HWPUNIT"/><hc:right value="0" unit="HWPUNIT"/><hc:prev value="${before}" unit="HWPUNIT"/><hc:next value="${after}" unit="HWPUNIT"/></hh:margin>` +
      `<hh:lineSpacing type="PERCENT" value="${spacing}" unit="HWPUNIT"/>`;
    return `<hh:paraPr id="${id}" tabPrIDRef="0" condense="0" fontLineHeight="0" snapToGrid="1" suppressLineNumbers="0" checked="0"><hh:align horizontal="${align}" vertical="BASELINE"/><hh:heading type="NONE" idRef="0" level="0"/>` +
      '<hh:breakSetting breakLatinWord="KEEP_WORD" breakNonLatinWord="KEEP_WORD" widowOrphan="0" keepWithNext="0" keepLines="0" pageBreakBefore="0" lineWrap="BREAK"/><hh:autoSpacing eAsianEng="0" eAsianNum="0"/>' +
      `<hp:switch><hp:case hp:required-namespace="http://www.hancom.co.kr/hwpml/2016/HwpUnitChar">${of}</hp:case><hp:default>${of}</hp:default></hp:switch>` +
      '<hh:border borderFillIDRef="2" offsetLeft="0" offsetRight="0" offsetTop="0" offsetBottom="0" connect="0" ignoreMargin="0"/></hh:paraPr>';
  });
  // A cell's lines and ground: `sides` the ones drawn, thick where doubled.
  const edges = ({ sides = "LRTB", fill, width = "0.12 mm", colour = "000000" } = {}) => kept("borderFills", [sides, fill, width, colour].join(), (id) => {
    const side = (name) => `<hh:${name.toLowerCase()}Border type="${sides.includes(name[0]) ? "SOLID" : "NONE"}" width="${width}" color="#${look[colour] ?? colour}"/>`;
    return `<hh:borderFill id="${id + 1}" threeD="0" shadow="0" centerLine="NONE" breakCellSeparateLine="0"><hh:slash type="NONE" Crooked="0" isCounter="0"/><hh:backSlash type="NONE" Crooked="0" isCounter="0"/>` +
      `${["Left", "Right", "Top", "Bottom"].map(side).join("")}<hh:diagonal type="SOLID" width="0.1 mm" color="#000000"/>` +
      `${fill ? `<hc:fillBrush><hc:winBrush faceColor="#${look[fill] ?? fill}" hatchColor="#999999" alpha="0"/></hc:fillBrush>` : ""}</hh:borderFill>`;
  }) + 1;
  let ids = 0;
  const run = (text, of) => pieces(text).map((piece) =>
    `<hp:run charPrIDRef="${letters({ ...of, bold: of.bold || piece.bold, ...(piece.muted ? { colour: "777777" } : {}) })}"><hp:t>${escape(piece.text)}</hp:t></hp:run>`).join("") || `<hp:run charPrIDRef="${letters(of)}"><hp:t></hp:t></hp:run>`;
  const line = (text, of = {}, at = {}) => `<hp:p id="${ids++}" paraPrIDRef="${paragraphs(at)}" styleIDRef="0" pageBreak="0" columnBreak="0" merged="0">${run(text, of)}</hp:p>`;
  // Rows of cells, each text, or { text, span, down, fill, align, bold, sides }; `false` is taken by one beside or above.
  const table = (widths, rows, { height = 2100, letter = {} } = {}) => {
    const all = widths.reduce((sum, one) => sum + one, 0);
    const sizes = widths.map((one) => Math.round((pageWidth * one) / all));
    // A row as tall as its cells' lines, where it is given no more.
    const linesOf = (cell) => (cell === false || cell.down > 1 ? 1 : String(cell.text ?? cell).split("\n").length);
    const high = rows.map((row) => Math.max(row.height ?? height, Math.max(...(row.cells ?? row).map(linesOf)) * 1450 + 400));
    const drawn = rows.map((row, rowAt) => `<hp:tr>${(row.cells ?? row).map((given, colAt) => {
      if (given === false) return "";
      const { text = "", span = 1, down = 1, fill, align = "LEFT", bold, sides, size, colour } = typeof given === "object" ? given : { text: given };
      const lines = (Array.isArray(text) ? text : String(text).split("\n")).map((one) => line(one, { size: size ?? 10, ...letter, bold, colour }, { align, spacing: 140 })).join("");
      const width = sizes.slice(colAt, colAt + span).reduce((sum, one) => sum + one, 0);
      return `<hp:tc name="" header="0" hasMargin="0" protect="0" editable="0" dirty="0" borderFillIDRef="${edges({ fill, sides })}">` +
        `<hp:subList id="" textDirection="HORIZONTAL" lineWrap="BREAK" vertAlign="CENTER" linkListIDRef="0" linkListNextIDRef="0" textWidth="0" textHeight="0" hasTextRef="0" hasNumRef="0">${lines}</hp:subList>` +
        `<hp:cellAddr colAddr="${colAt}" rowAddr="${rowAt}"/><hp:cellSpan colSpan="${span}" rowSpan="${down}"/><hp:cellSz width="${width}" height="${high.slice(rowAt, rowAt + down).reduce((sum, one) => sum + one, 0)}"/>` +
        '<hp:cellMargin left="510" right="510" top="141" bottom="141"/></hp:tc>';
    }).join("")}</hp:tr>`).join("");
    const id = ids++;
    return `<hp:p id="${ids++}" paraPrIDRef="${paragraphs({ align: "LEFT", spacing: 100 })}" styleIDRef="0" pageBreak="0" columnBreak="0" merged="0"><hp:run charPrIDRef="${letters()}">` +
      `<hp:tbl id="${1000 + id}" zOrder="${id}" numberingType="TABLE" textWrap="TOP_AND_BOTTOM" textFlow="BOTH_SIDES" lock="0" dropcapstyle="None" pageBreak="CELL" repeatHeader="1" rowCnt="${rows.length}" colCnt="${widths.length}" cellSpacing="0" borderFillIDRef="${edges()}" noAdjust="0">` +
      `<hp:sz width="${sizes.reduce((sum, one) => sum + one, 0)}" widthRelTo="ABSOLUTE" height="${high.reduce((sum, one) => sum + one, 0)}" heightRelTo="ABSOLUTE" protect="0"/>` +
      '<hp:pos treatAsChar="1" affectLSpacing="0" flowWithText="1" allowOverlap="0" holdAnchorAndSO="0" vertRelTo="PARA" horzRelTo="COLUMN" vertAlign="TOP" horzAlign="LEFT" vertOffset="0" horzOffset="0"/>' +
      `<hp:outMargin left="0" right="0" top="0" bottom="0"/><hp:inMargin left="510" right="510" top="141" bottom="141"/>${drawn}</hp:tbl><hp:t></hp:t></hp:run></hp:p>`;
  };
  const head = (text, more = {}) => ({ text, fill: "light", align: "CENTER", bold: true, ...more });
  const draw = {
    title: (text) => line(text, { size: 20, bold: true, sans: true }, { align: "CENTER", after: 600 }),
    bar: (text) => table([1], [{ height: 4200, cells: [{ text, fill: "light", align: "CENTER", bold: true, size: 18, colour: "dark" }] }], { letter: { sans: true } }) + draw.gap(),
    h1: (text) => line(text, { size: 13, bold: true, sans: true, colour: "accent" }, { before: 900, after: 300 }),
    p: (text) => line(text, {}, { after: 200 }),
    center: (text, size = 10.5) => line(text, { size }, { align: "CENTER" }),
    right: (text) => line(text, {}, { align: "RIGHT" }),
    items: (texts) => texts.map((text) => line(text, {}, { left: /^ *[-·]/u.test(text) ? 1400 : 300, hang: 1000, after: 100 })).join(""),
    gap: () => line("", { size: 6 }, { spacing: 100 }),
    table,
    fields: (entries, pairs = 1, height = 2300) => {
      const rows = [];
      for (let at = 0; at < entries.length; at += pairs) rows.push(entries.slice(at, at + pairs).flatMap(([name, value]) => [head(name), value]));
      return table(pairs === 2 ? [16, 34, 16, 34] : [20, 80], rows, { height });
    },
  };
  const body = blocks.map(([kind, ...of]) => draw[kind](...of)).join("");
  // The blank's first paragraph holds the page's own settings: it stays, the blocks after it, thin.
  const section = parts["Contents/section0.xml"].toString("utf8").replace(/<hp:linesegarray>.*?<\/hp:linesegarray>/gsu, "")
    .replace(/(<hp:p id="0" paraPrIDRef=")0(".*)<hp:run charPrIDRef="0"><hp:t><\/hp:t><\/hp:run><\/hp:p>/su, (_, opened, held) => `${opened}${paragraphs({ spacing: 100 })}${held}</hp:p>`)
    .replace(/<\/hs:sec>$/u, () => `${body}</hs:sec>`);
  const summary = blocks.flat(3).filter((one) => typeof one === "string").slice(0, 20).join("\r\n");
  const made = { ...parts, "Contents/header.xml": header, "Contents/section0.xml": section, "Preview/PrvText.txt": summary };
  delete made["META-INF/rhwp-hwp5-origin"];
  delete made["Preview/PrvImage.png"];
  made["Contents/content.hpf"] = parts["Contents/content.hpf"].toString("utf8").replace("<opf:title/>", `<opf:title>${escape(title)}</opf:title>`).replace(">rhwp<", ">Leafen<");
  return zip(made, new Set(["mimetype"]));
}
export const head = (text, more = {}) => ({ text, fill: "light", align: "CENTER", bold: true, ...more });

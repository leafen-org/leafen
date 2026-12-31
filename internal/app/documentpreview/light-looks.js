// A workbook's cell formats as the light view of a sheet draws them (light-sheet.js): each cell's letters — their
// face, size, weight, slant, lines and color —, its fill, its borders and where its words stand in it. They are
// read from the file's styles part, and each cell's format from its sheet's part (the s of each cell), which SheetJS
// reads but doesn't keep. The colors a file names by its theme are the theme's (SheetJS's Themes); a file without
// a theme draws those in the sheet's own ink.

import { formatOf, isNumberedIn, pageRegion, sayNumbers } from "./light-number-words.js";

const parse = (text) => new DOMParser().parseFromString(text || "<none/>", "application/xml");
const childrenOf = (element, name) => [...(element?.children ?? [])].filter((child) => child.localName === name);
const childOf = (element, name) => childrenOf(element, name)[0];
// An on/off property is on unless it says 0, false or none (an underline of none).
const isOn = (element) => Boolean(element) && !["0", "false", "none"].includes(element.getAttribute("val") ?? "1");

// Excel's colors by number: eight, said twice, then its old palette; 64 is the text's own color and 65 the
// window's, neither drawn as a color of its own.
const EIGHT = ["000000", "FFFFFF", "FF0000", "00FF00", "0000FF", "FFFF00", "FF00FF", "00FFFF"];
const PALETTE = [...EIGHT, ...EIGHT,
  "800000", "008000", "000080", "808000", "800080", "008080", "C0C0C0", "808080", "9999FF", "993366", "FFFFCC", "CCFFFF",
  "660066", "FF8080", "0066CC", "CCCCFF", "000080", "FF00FF", "FFFF00", "00FFFF", "800080", "800000", "008080", "0000FF",
  "00CCFF", "CCFFFF", "CCFFCC", "FFFF99", "99CCFF", "FF99CC", "CC99FF", "FFCC99", "3366FF", "33CCCC", "99CC00", "FFCC00",
  "FF9900", "FF6600", "666699", "969696", "003366", "339966", "003300", "333300", "993300", "993366", "333399", "333333"];

// tinted makes a color lighter (a tint above 0) or darker (below) by its lightness, its hue and saturation kept,
// as Excel's tint does.
function tinted(hex, tint) {
  if (!/^[0-9a-f]{6}$/iu.test(hex)) return null;
  if (!tint) return `#${hex}`;
  const [r, g, b] = [0, 2, 4].map((at) => parseInt(hex.slice(at, at + 2), 16) / 255);
  const most = Math.max(r, g, b);
  const least = Math.min(r, g, b);
  const light = (most + least) / 2;
  const spread = most - least;
  const saturation = spread === 0 ? 0 : spread / (1 - Math.abs(2 * light - 1));
  let hue = 0;
  if (spread) {
    if (most === r) hue = ((g - b) / spread + 6) % 6;
    else if (most === g) hue = (b - r) / spread + 2;
    else hue = (r - g) / spread + 4;
  }
  const lighter = tint < 0 ? light * (1 + tint) : light * (1 - tint) + tint;
  const chroma = (1 - Math.abs(2 * lighter - 1)) * saturation;
  const x = chroma * (1 - Math.abs((hue % 2) - 1));
  const base = lighter - chroma / 2;
  const sector = [[chroma, x, 0], [x, chroma, 0], [0, chroma, x], [0, x, chroma], [x, 0, chroma], [chroma, 0, x]][Math.floor(hue) % 6];
  return `#${sector.map((part) => Math.round(Math.min(1, Math.max(0, part + base)) * 255).toString(16).padStart(2, "0")).join("")}`;
}

// colorOf is a color element's color (rgb, a theme's color or a palette number, each with its tint), or null for
// the automatic one and one the file can't say.
export function colorOf(element, theme) {
  if (!element || ["1", "true"].includes(element.getAttribute("auto") ?? "")) return null;
  const tint = Number(element.getAttribute("tint")) || 0;
  const rgb = element.getAttribute("rgb");
  if (rgb) return tinted(rgb.slice(-6), tint);
  if (element.hasAttribute("theme")) {
    const color = theme[Number(element.getAttribute("theme"))];
    return color ? tinted(color, tint) : null;
  }
  const index = Number(element.getAttribute("indexed") ?? NaN);
  return PALETTE[index] ? tinted(PALETTE[index], tint) : null;
}

// letters is a font's look: the CSS of what it says (what it leaves out is the sheet's), its size in points, and
// whether it stands raised or lowered — set at 70% of its size, 0.3 of that higher or lower.
function letters(font, theme) {
  const css = {};
  const name = childOf(font, "name")?.getAttribute("val");
  const size = Number(childOf(font, "sz")?.getAttribute("val"));
  if (name) css.fontFamily = `"${name.replace(/["\\]/gu, "")}", Calibri, sans-serif`;
  if (size > 0) css.fontSize = `${size}pt`;
  if (isOn(childOf(font, "b"))) css.fontWeight = "700";
  if (isOn(childOf(font, "i"))) css.fontStyle = "italic";
  const lines = [isOn(childOf(font, "u")) && "underline", isOn(childOf(font, "strike")) && "line-through"].filter(Boolean);
  if (lines.length) css.textDecorationLine = lines.join(" ");
  const color = colorOf(childOf(font, "color"), theme);
  if (color) css.color = color;
  const shift = childOf(font, "vertAlign")?.getAttribute("val");
  return { css, size: size > 0 ? size : null, shift: shift === "superscript" || shift === "subscript" ? shift : null };
}

// fillOf is a fill's color: a solid one's, another pattern's background, or a gradient's stops.
function fillOf(fill, theme) {
  const pattern = childOf(fill, "patternFill");
  const kind = pattern?.getAttribute("patternType");
  if (kind === "solid") return colorOf(childOf(pattern, "fgColor"), theme);
  if (kind && kind !== "none") return colorOf(childOf(pattern, "bgColor"), theme);
  const gradient = childOf(fill, "gradientFill");
  const stops = childrenOf(gradient, "stop").map((stop) => `${colorOf(childOf(stop, "color"), theme) ?? "transparent"} ${Number(stop.getAttribute("position")) * 100}%`);
  return stops.length ? `linear-gradient(${90 + (Number(gradient.getAttribute("degree")) || 0)}deg, ${stops.join(", ")})` : null;
}

// A border's kinds as lines: a width in pixels and a CSS style.
const LINES = {
  hair: [1, "dotted"], thin: [1, "solid"], dotted: [1, "dotted"], dashed: [1, "dashed"], dashDot: [1, "dashed"], dashDotDot: [1, "dashed"],
  medium: [2, "solid"], mediumDashed: [2, "dashed"], mediumDashDot: [2, "dashed"], mediumDashDotDot: [2, "dashed"], slantDashDot: [2, "dashed"],
  thick: [3, "solid"], double: [3, "double"],
};

// edgesOf is a border's four lines as CSS, the ones it has.
function edgesOf(border, theme) {
  const edges = {};
  for (const [side, names] of [["left", ["left", "start"]], ["right", ["right", "end"]], ["top", ["top"]], ["bottom", ["bottom"]]]) {
    const edge = names.map((name) => childOf(border, name)).find((element) => LINES[element?.getAttribute("style")]);
    if (!edge) continue;
    const [width, style] = LINES[edge.getAttribute("style")];
    edges[side] = `${width}px ${style} ${colorOf(childOf(edge, "color"), theme) ?? "#000"}`;
  }
  return edges;
}

/**
 * bookLooks reads a workbook's cell formats (SheetJS's book read with bookFiles): the look of each, by its place
 * among the file's cell formats — its letters, fill, edges, and its words' place, wrapping and indent.
 */
export function bookLooks(book) {
  const theme = themeOf(book);
  const styles = parse(partText(book, String(book.Directory?.style || "xl/styles.xml").replace(/^\//u, "")));
  const sheet = styles.documentElement;
  const list = (group, name) => childrenOf(childOf(sheet, group), name);
  const fonts = list("fonts", "font").map((font) => letters(font, theme));
  const fills = list("fills", "fill").map((fill) => fillOf(fill, theme));
  const borders = list("borders", "border").map((border) => edgesOf(border, theme));
  const looks = list("cellXfs", "xf").map((xf) => {
    const placed = childOf(xf, "alignment");
    return {
      font: fonts[Number(xf.getAttribute("fontId")) || 0] ?? { css: {}, size: null, shift: null },
      fill: fills[Number(xf.getAttribute("fillId")) || 0] ?? null,
      edges: borders[Number(xf.getAttribute("borderId")) || 0] ?? {},
      horizontal: placed?.getAttribute("horizontal") ?? null,
      vertical: placed?.getAttribute("vertical") ?? null,
      wrap: ["1", "true"].includes(placed?.getAttribute("wrapText") ?? ""),
      indent: Number(placed?.getAttribute("indent")) || 0,
    };
  });
  return { looks, base: looks[0] ?? null };
}

/** The colors a workbook's theme names by number. */
export const themeOf = (book) => (book.Themes?.themeElements?.clrScheme ?? []).map((color) => String(color?.rgb ?? "").slice(-6));

/** What a rule's format (a dxf) gives a cell it takes: the CSS of the letters it names, a fill, lines, and a number format; each only where it says one. */
export function ruleLook(dxf, theme) {
  const [font, fill, format] = [childOf(dxf, "font"), childOf(dxf, "fill"), childOf(dxf, "numFmt")];
  const { css } = font ? letters(font, theme) : { css: {} };
  // A rule takes away what the cell's own format has, too.
  if (childOf(font, "b") && !isOn(childOf(font, "b"))) css.fontWeight = "400";
  if (childOf(font, "i") && !isOn(childOf(font, "i"))) css.fontStyle = "normal";
  const pattern = childOf(fill, "patternFill");
  // A rule's plain fill is its pattern's background.
  const plain = ["solid", null].includes(pattern?.getAttribute("patternType") ?? null) && (colorOf(childOf(pattern, "bgColor"), theme) ?? colorOf(childOf(pattern, "fgColor"), theme));
  return { css, fill: plain || (fill ? fillOf(fill, theme) : null), edges: edgesOf(childOf(dxf, "border"), theme), format: format?.getAttribute("formatCode") ?? null };
}

/** The formats a workbook's rules name by number. */
export function ruleLooks(book) {
  const theme = themeOf(book);
  const styles = parse(partText(book, String(book.Directory?.style || "xl/styles.xml").replace(/^\//u, "")));
  return childrenOf(childOf(styles.documentElement, "dxfs"), "dxf").map((dxf) => ruleLook(dxf, theme));
}

/** partText is a part of the file (read with bookFiles) as text, or its first `head` bytes. */
export function partText(book, path, head = Infinity) {
  const content = book.files?.[path]?.content;
  if (!content) return "";
  const bytes = content instanceof Uint8Array ? content : Uint8Array.from(content);
  return new TextDecoder().decode(head < bytes.length ? bytes.subarray(0, head) : bytes);
}

/**
 * markFormats marks each cell of a sheet's dense cells (SheetJS's !data) with the place of the cell format its
 * part names for it (xf), where that isn't the first; the first stands for a cell that names none. A number of the
 * workbook's `book` SheetJS left without words in its format is given them then (light-number-words.js), and in a
 * `region` every number of the sheet, as the region writes it.
 */
export function markFormats(XLSX, data, xml, book, region) {
  const marked = [], numbered = [];
  for (const [tag] of xml.matchAll(/<(?:[\w.-]+:)?c\s[^>]*>/gu)) {
    const format = /\ss="(\d+)"/u.exec(tag)?.[1];
    const place = /\sr="([A-Z]+\d+)"/u.exec(tag)?.[1];
    if (!format || format === "0" || !place) continue;
    const { r, c } = XLSX.utils.decode_cell(place);
    const cell = data[r]?.[c];
    if (!cell) continue;
    marked.push(Object.assign(cell, { xf: Number(format) }));
    // What SheetJS says of a format every region has its own of is the United States'.
    if (cell.t === "n" && isNumberedIn(book, cell) && formatOf(XLSX, book, cell, region)) {
      delete cell.w;
      numbered.push(cell);
    }
  }
  const cells = region ? data.flatMap((row) => (row ?? []).filter((cell) => cell?.t === "n")) : marked;
  const say = (cells, region) => sayNumbers(XLSX, cells, (cell) => formatOf(XLSX, book, cell, region), book.Workbook?.WBProps?.date1904, region);
  if (!region) say(numbered, pageRegion());
  say(cells, region);
}

/**
 * A book's looks in a sheet its file has from the right, where a cell starts at the right: a format that puts words at
 * the left or the right means the screen's, in such a sheet too, so each is the other end of its cell there. A line at
 * a cell's "left" is the one where it starts, as it is.
 */
export function looksFromRight({ looks }) {
  const other = { left: "right", right: "left" };
  const turned = looks.map((look) => (other[look.horizontal] ? { ...look, horizontal: other[look.horizontal] } : look));
  return { looks: turned, base: turned[0] ?? null };
}

// Where a cell's words stand across it, by its format's horizontal place.
const ACROSS = { left: "flex-start", center: "center", centerContinuous: "center", distributed: "center", right: "flex-end", fill: "flex-start", justify: "flex-start" };

// dressCell gives a cell its format's fill and lines. A line between two cells is drawn once, by the one after it
// (its start or top), whichever of the two cells it belongs to; with none, the grid's line between a filled cell and
// the one before takes the fill's color, so filled cells read as one.
export function dressCell(td, look, before, above) {
  if (look?.fill) td.style.background = look.fill;
  const plain = (fill) => (fill && !fill.startsWith("linear") ? fill : null);
  const line = (side, edge, beside) => {
    if (edge) td.style[`border${side}`] = edge;
    else if (plain(look?.fill) || plain(beside)) td.style[`border${side}Color`] = plain(look?.fill) ?? plain(beside);
  };
  line("InlineStart", look?.edges.left ?? before?.edges.right, before?.fill);
  line("BlockStart", look?.edges.top ?? above?.edges.bottom, above?.fill);
}

// wordsFromTop has words taller than their cell show their first line, cut below, wherever their format (vertical)
// stands them: in a row lower than one line of them (`line`, with the 2px under it), and on more lines (`lined`:
// wrapped, or broken where they say so) than their row holds. One line in a row just its height is short by the line
// over the cell: it may reach into that line and keeps its place, so only more lines than one start from the top.
export function wordsFromTop(words, vertical, lined, line, tall, over) {
  if (tall < Math.round(line)) words.style.alignItems = "flex-start";
  else if (lined) {
    const above = `max(0px, ${line - tall}px + ${over})`;
    words.style.alignItems = vertical === "center" ? "safe center" : vertical === "top" ? "flex-start" : "safe flex-end";
    words.style.marginBlockStart = `calc(-1 * ${above})`;
    words.style.maxHeight = `calc(${tall}px - ${over} + ${above})`;
  }
}

// placeWords sets a cell's words where its format puts them: across and up and down it, wrapped, indented, and
// raised or lowered at 70% of their size. A row taller than its words has them at its top or in its middle where their
// format says so (the cell's data-vertical, light.css), as the originals' sheets and previews do.
export function placeWords(td, words, look) {
  if (look.horizontal && ACROSS[look.horizontal]) {
    words.style.justifyContent = ACROSS[look.horizontal];
    words.style.textAlign = look.horizontal === "right" ? "end" : look.horizontal.startsWith("cent") || look.horizontal === "distributed" ? "center" : "start";
  }
  // Words not wrapped still break where they say so, as the originals' sheets and previews show them; a number is one line.
  if (look.wrap && td.dataset.t === "s") {
    words.style.whiteSpace = "pre-wrap";
    words.style.overflowWrap = "anywhere";
  } else if (words.textContent.includes("\n")) words.style.whiteSpace = "pre";
  if (look.vertical === "top") words.style.alignItems = "flex-start";
  else if (look.vertical === "center") words.style.alignItems = "center";
  if (look.vertical === "top" || look.vertical === "center") td.dataset.vertical = look.vertical;
  if (look.indent) words.style[look.horizontal === "right" ? "paddingInlineEnd" : "paddingInlineStart"] = `${look.indent * 9}px`;
  if (look.font.shift) {
    words.style.fontSize = "70%";
    words.style.translate = look.font.shift === "superscript" ? "0 -0.3em" : "0 0.3em";
  }
}

/**
 * Stands a number, a date, TRUE or an error (`kind`) in its cell where its format puts it across (`horizontal`), so that
 * one too wide is cut at its end and never at its front (light.css). In a sheet from the right its words start at the
 * cell's left: they are held there, and stand away from it by a margin that is none once they are too wide.
 */
export function standNumber(words, kind, horizontal, fromRight) {
  if (!fromRight && !ACROSS[horizontal]) return;
  const across = ACROSS[horizontal] ?? (kind === "n" ? "flex-end" : "center");
  const [start, end] = [across === "flex-start" ? "0" : "auto", across === "flex-end" ? "0" : "auto"];
  if (!fromRight) return void Object.assign(words.style, { marginInlineStart: start, marginInlineEnd: end });
  Object.assign(words.style, { width: "auto", margin: "0", justifyContent: "flex-end" });
  // What it holds reads its own way, whose start and end aren't the sheet's.
  Object.assign(words.firstElementChild.style, { marginRight: start, marginLeft: end });
}

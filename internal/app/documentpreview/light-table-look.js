// The lines, the fills and the parts of a Word document's tables in the light view (light.js), as Word and the file's
// editor have them. docx-preview gives every cell the lines a table has round it, leaves out those between its cells, and
// knows a style's first row, last column or band only in a file that says so of each cell. Here each cell is given what
// it has, before it is drawn: its own line first, then its row's, then those of the style's parts it is in — a corner over
// a row, a row over a column, a column over a band —, then the table's, round it or between its cells.
//
// Rows are as high as Word's too. A line takes its width from the cell under it, and the table's last from the one over
// it; a browser takes half of it from each, and as wide as so many whole pixels of the screen it draws it: thirty rows
// stood ten pixels lower. So each cell has as much less, or more, round its words.

const POINT = 4 / 3;
const SIDES = ["top", "left", "bottom", "right"];
/** A style's parts, each over those before it, and what docx-preview calls the rows and cells in them. */
const PARTS = {
  wholeTable: null, band1Vert: "odd-col", band2Vert: "even-col", band1Horz: "odd-row", band2Horz: "even-row", firstCol: "first-col",
  lastCol: "last-col", firstRow: "first-row", lastRow: "last-row", neCell: "ne-cell", nwCell: "nw-cell", seCell: "se-cell", swCell: "sw-cell",
};
/** Whether a document is laid out as Word 2010 and older lay one out, by its settings (word/settings.xml): a file without the setting was made before Word 2010 wrote it. */
export const laidOutAsOlder = (settings) => !(Number(/<\w+:compatSetting\b(?=[^>]*:name="compatibilityMode")[^>]*:val="(\d+)"/u.exec(settings ?? "")?.[1]) >= 15);

const ofRows = /Row$|Horz$/u;
const ofColumns = /Col$|Vert$/u;
const partNames = new Set(Object.values(PARTS));
/** Said of a row whose height is exactly so (tablesSaid): docx-preview reads no such thing, and no row is a corner. */
const EXACTLY = "ne-cell";
/** What a row's own lines are handed on after, where it has some (light-tables.js). */
export const ROW_LINES = "lines:";
const STYLES = /<(\w+):style\s[^>]*?\b\1:styleId="([^"]*)"[^>]*>.*?<\/\1:style>/gsu;

const inside = (element, name) => [...(element?.children ?? [])].find((child) => child.localName === name);
const said = (element, name) => element?.getAttributeNS(element.namespaceURI, name) || null;

// A line as { width, kind, color }, its width in points; null where there is to be none; undefined where nothing is said.
const NO_LINE = /^(?:nil|none)$/u;
const kindOf = (name) => (/^(?:double|triple)/u.test(name) ? "double" : /^dot/u.test(name) ? "dotted" : /^dash(?:ed|SmallGap)$/u.test(name) ? "dashed" : "solid");
const colorOf = (element, name, theme, none) => {
  const color = said(element, name);
  if (color && color !== "auto") return `#${color}`;
  return said(element, theme) && !color ? `var(--docx-${said(element, theme)}-color)` : none;
};
function lineSaid(element) {
  const kind = said(element, "val");
  if (!kind) return undefined;
  const width = Math.min(12, Math.max(0.25, Number(said(element, "sz")) / 8 || 0));
  return NO_LINE.test(kind) ? null : { width: kind === "thick" ? Math.max(1.5, width) : width, kind: kindOf(kind), color: colorOf(element, "color", "themeColor", "black") };
}
/** A line as docx-preview wrote it, the same one for the same words. */
const linesRead = new Map([[undefined, undefined]]);
function lineWritten(value) {
  if (!linesRead.has(value)) {
    const [, width, kind, color] = /^([\d.]+)pt (\S+) (.+)$/u.exec(value) ?? [];
    // One that says no color is black, as one of the file's own choice is.
    linesRead.set(value, width ? { width: Number(width), kind, color: /^(?:null|undefined)$/u.test(color) ? "black" : color } : null);
  }
  return linesRead.get(value);
}
const linesSaid = (borders) => Object.fromEntries([...(borders?.children ?? [])]
  .map((line) => [{ start: "left", end: "right" }[line.localName] ?? line.localName, lineSaid(line)]).filter(([, line]) => line !== undefined));

/** The lines a row has by itself, over its table's, as light-tables.js hands them on: the same ones for the same words. */
const rowsRead = new Map([[undefined, {}]]);
function linesOfRow(handed) {
  if (!rowsRead.has(handed)) {
    rowsRead.set(handed, linesSaid({ children: handed.slice(ROW_LINES.length).split(";").filter(Boolean).map((line) => {
      const [localName, ...says] = line.split(" ");
      const values = new Map(says.map((one) => one.split("=")));
      return { localName, getAttributeNS: (_, name) => values.get(name) };
    }) }));
  }
  return rowsRead.get(handed);
}

const pixels = (length) => (/pt$/u.test(length ?? "") ? POINT : 1) * (parseFloat(length) || 0);
/** How wide a line is, in pixels: a double one as two with the room of a third between them. */
const wide = (line) => (line.kind === "double" ? Math.max(3, line.width * POINT * 2.4) : line.width * POINT).toFixed(3);
// As wide as the browser draws it: each rounds a line to the screen's pixels in its own way, and is asked once for each width.
let asked = { dots: 0, widths: new Map(), lines: new WeakMap() };
function drawn(line) {
  if (!line) return 0;
  if (asked.dots !== globalThis.devicePixelRatio) asked = { dots: globalThis.devicePixelRatio, widths: new Map(), lines: new WeakMap() };
  if (!asked.lines.has(line)) asked.lines.set(line, drawnAs(wide(line)));
  return asked.lines.get(line);
}
function drawnAs(width) {
  if (!asked.widths.has(width)) {
    const probe = document.createElement("i");
    Object.assign(probe.style, { display: "none", borderTop: `${width}px solid` });
    document.documentElement.append(probe);
    asked.widths.set(width, parseFloat(getComputedStyle(probe).borderTopWidth) || 0);
    probe.remove();
  }
  return asked.widths.get(width);
}
const css = (line) => (line ? `${wide(line)}px ${line.kind} ${line.color}` : "none");
/** A line a border says, as it is drawn and how wide, in pixels; null where it says there is none. */
export function borderOf(element) {
  const line = lineSaid(element);
  return line ? { css: css(line), wide: Number(wide(line)) } : null;
}

/** The table styles of a document, by its styles' part as it is written: what each gives a table, those it is based on under it. */
export function tableStyles(xml) {
  // Each read by itself, and only where a table is in it: a document has a hundred, and tables of one or two.
  let own = null;
  const [around, prefix] = /<(\w+):styles\b[^>]*>/u.exec(xml ?? "") ?? [];
  const read = (id) => {
    own ??= new Map([...(xml ?? "").matchAll(STYLES)].map(([style, , id]) => [id, style]));
    const style = around && own.has(id) ? new DOMParser().parseFromString(`${around}${own.get(id)}</${prefix}:styles>`, "application/xml").documentElement.firstElementChild : null;
    return said(style, "type") === "table" ? style : null;
  };
  const known = new Map();
  const give = (part, properties, lines) => {
    Object.assign((part.lines ??= {}), linesSaid(lines));
    const shade = inside(properties, "shd");
    part.fill = (shade && colorOf(shade, "fill", "themeFill", undefined)) ?? part.fill;
    part.stands = said(inside(properties, "vAlign"), "val") ?? part.stands;
  };
  const of = (id, seen = new Set()) => {
    if (known.has(id)) return known.get(id);
    const style = seen.has(id) ? null : read(id);
    if (!style) return null;
    seen.add(id);
    const base = of(said(inside(style, "basedOn"), "val"), seen);
    const whole = { ...base, margins: { ...base?.margins }, parts: Object.fromEntries(Object.entries(base?.parts ?? {}).map(([name, part]) => [name, { ...part, lines: { ...part.lines } }])) };
    const properties = inside(style, "tblPr");
    for (const margin of inside(properties, "tblCellMar")?.children ?? []) whole.margins[margin.localName] = (Number(said(margin, "w")) || 0) / 20 * POINT;
    whole.rows = Number(said(inside(properties, "tblStyleRowBandSize"), "val")) || whole.rows || 0;
    whole.columns = Number(said(inside(properties, "tblStyleColBandSize"), "val")) || whole.columns || 0;
    give((whole.parts.wholeTable ??= {}), properties, inside(properties, "tblBorders"));
    give(whole.parts.wholeTable, inside(style, "tcPr"));
    for (const part of style.children) {
      if (part.localName !== "tblStylePr" || !(said(part, "type") in PARTS)) continue;
      const cells = inside(part, "tcPr");
      give((whole.parts[said(part, "type")] ??= {}), cells, inside(cells, "tcBorders") ?? inside(inside(part, "tblPr"), "tblBorders"));
    }
    known.set(id, whole);
    return whole;
  };
  return of;
}

/** The parts of a table a cell is in, each over those before it. */
function partsAt(look, style, { row, rows, from, to, columns }) {
  const [head, foot] = [look.has("first-row") && row === 0, look.has("last-row") && row === rows - 1 && rows > 1];
  const [first, last] = [look.has("first-col") && from === 0, look.has("last-col") && to >= columns && columns > 1];
  const band = (at, size) => Math.floor(at / size) % 2 === 0;
  const across = !look.has("no-hband") && !head && style?.rows > 0 ? band(row - (look.has("first-row") ? 1 : 0), style.rows) : null;
  const down = !look.has("no-vband") && !first && style?.columns > 0 ? band(from - (look.has("first-col") ? 1 : 0), style.columns) : null;
  const is = {
    wholeTable: true, band1Vert: down === true, band2Vert: down === false, band1Horz: across === true, band2Horz: across === false, firstCol: first, lastCol: last,
    firstRow: head, lastRow: foot, neCell: head && last, nwCell: head && first, seCell: foot && last, swCell: foot && first,
  };
  return Object.keys(PARTS).filter((name) => is[name]);
}

/** The line a set of lines has at a cell's side: one of a table's, or of a part's of whole rows or columns, between its cells where the cell isn't at its edge. */
const lineAt = (lines, side, edge, across = true, down = true) => {
  const between = side === "top" || side === "bottom" ? across && "insideH" : down && "insideV";
  return lines?.[edge[side] || !between ? side : between];
};

/** Gives the cells of a table docx-preview read the lines, the fill and the parts they have, and its rows their height. */
export function lookOf(table, styleOf) {
  const rows = (table.children ?? []).filter(({ type }) => type === "row");
  const style = table.styleName ? styleOf(table.styleName) : null;
  const look = new Set((table.className ?? "").split(" "));
  const place = (table.cssStyle ??= {});
  const round = table.cellStyle ?? {};
  // The table's own: round it, as docx-preview gives them to its cells, and between them (tablesSaid).
  const own = { insideH: lineWritten(place["border-top"]), insideV: lineWritten(place["border-left"]) };
  for (const side of ["border-top", "border-left"]) delete place[side];
  for (const side of SIDES) own[side] = lineWritten(round[`border-${side}`]);
  const whole = { ...style?.parts.wholeTable?.lines, ...Object.fromEntries(Object.entries(own).filter(([, line]) => line !== undefined)) };
  const grid = rows.map((row) => {
    let at = row.gridBefore ?? 0;
    return (row.children ?? []).filter(({ type }) => type === "cell").map((cell) => ({ cell, from: at, to: (at += cell.span || 1) }));
  });
  const columns = Math.max(1, ...grid.map((cells, at) => (cells.at(-1)?.to ?? 0) + (rows[at].gridAfter ?? 0)));
  grid.forEach((cells, row) => {
    const rowStyle = (rows[row].cssStyle ??= {});
    const names = (rows[row].className ?? "").split(" ").filter(Boolean);
    const exactly = names.includes(EXACTLY);
    const rowLines = linesOfRow(rowStyle["vertical-align"]);
    delete rowStyle["vertical-align"];
    for (const one of cells) {
      const { cell, from, to } = one;
      const values = (cell.cssStyle ??= {});
      const edge = { top: row === 0, bottom: row === rows.length - 1, left: one === cells[0], right: one === cells.at(-1) && to >= columns - (rows[row].gridAfter ?? 0) };
      const parts = partsAt(look, style, { row, rows: rows.length, from, to, columns });
      const lines = (one.lines = {});
      for (const side of SIDES) {
        let line = lineWritten(values[`border-${side}`]);
        if (line === undefined) line = lineAt(rowLines, side, edge);
        for (const name of line === undefined ? [...parts].reverse() : []) {
          if (name === "wholeTable") break;
          line = lineAt(style?.parts[name]?.lines, side, edge, ofColumns.test(name), ofRows.test(name));
          if (line !== undefined) break;
        }
        lines[side] = (line === undefined ? lineAt(whole, side, edge) : line) ?? null;
      }
      for (const name of parts) {
        const part = style?.parts[name];
        if (part?.fill) one.fill = part.fill;
        if (part?.stands) one.stands = part.stands;
      }
      if (one.fill && !values["background-color"]) values["background-color"] = one.fill;
      if (one.stands && !values["vertical-align"]) values["vertical-align"] = { center: "middle" }[one.stands] ?? one.stands;
      cell.className = named(cell.className, parts.filter((name) => ofColumns.test(name)));
      one.parts = parts;
    }
    rows[row].className = named(names.join(" "), (cells[0]?.parts ?? []).filter((name) => ofRows.test(name)));
    rows[row].exactly = exactly;
  });
  joinDown(grid);
  for (const cells of grid) for (const { cell, lines } of cells) for (const side of SIDES) cell.cssStyle[`border-${side}`] = css(lines[side]);
  // All a cell has is its own by now: what the table says of its cells docx-preview would write on each as it draws them.
  for (const { cell } of grid.flat()) for (const side of SIDES) if (round[`padding-${side}`]) cell.cssStyle[`padding-${side}`] ??= round[`padding-${side}`];
  table.cellStyle = {};
  const marginOf = (cell, side) => {
    const written = cell.cssStyle[`padding-${side}`];
    return written === undefined ? style?.margins[side] : pixels(written);
  };
  if (place["border-collapse"] === "separate") return;
  // A line between two cells is the wider of theirs. A table laid out from the right has them at the other sides, and its
  // cells' margins where they are named.
  const turned = place.direction === "rtl";
  const across = (cells, at) => {
    const [before, one, after] = [cells[at - 1], cells[at], cells[at + 1]].map((cell) => cell?.lines);
    return { left: Math.max(drawn(one.left), drawn(before?.right)), right: Math.max(drawn(one.right), drawn(after?.left)) };
  };
  for (const cells of grid) {
    cells.forEach(({ cell }, at) => {
      const { left, right } = across(cells, at);
      for (const [side, line] of [["left", turned ? right : left], ["right", turned ? left : right]]) {
        const margin = marginOf(cell, side);
        if (margin !== undefined) cell.cssStyle[`padding-${side}`] = `${Math.max(0, margin - line / 2).toFixed(3)}px`;
      }
    });
  }
  stand(rows, grid, (cell, side) => marginOf(cell, side) ?? 0);
  if (place.float) return;
  // A browser keeps the lines round a table inside its box, and the box inside the page's words; half of each stands past it.
  const most = (cells, side) => Math.max(0, ...cells.map(({ lines }) => drawn(lines[side]))) / 2;
  const past = { top: most(grid[0] ?? [], "top"), bottom: most(grid.at(-1) ?? [], "bottom") };
  const [first, last] = [most(grid.flatMap((cells) => cells.slice(0, 1)), "left"), most(grid.flatMap((cells) => cells.slice(-1)), "right")];
  if (/^[\d.]+(?:pt|px|%)$/u.test(place.width ?? "")) place.width = `calc(${place.width} + ${first + last}px)`;
  if (place["margin-right"] === undefined && !(turned && place["margin-left"] === "auto")) {
    past.right = last + (place["margin-left"] === "auto" ? 0 : first);
    // One laid out from the right is wider by them too, and ends where it did.
    if (turned) Object.assign(place, { position: "relative", left: `${-past.right}px` });
  }
  for (const [side, by] of Object.entries(past)) if (by) place[`margin-${side}`] = `${-by}px`;
}

const named = (names, parts) => [...(names ?? "").split(" ").filter((name) => name && !partNames.has(name)), ...parts.map((name) => PARTS[name])].join(" ");

/** Has a cell joined to those under it end with the last one's line. */
function joinDown(grid) {
  grid.forEach((cells, row) => {
    for (const one of cells) {
      one.last = row;
      if (one.cell.verticalMerge !== "restart") continue;
      for (let next = row + 1; next < grid.length; next += 1) {
        const under = grid[next].find(({ from, cell }) => from === one.from && cell.verticalMerge && cell.verticalMerge !== "restart");
        if (!under) break;
        [one.last, one.lines.bottom] = [next, under.lines.bottom];
      }
    }
  });
}

/** Has each cell's words as far from its lines as Word has them, and a row that is said to be so high as high. */
function stand(rows, grid, marginOf) {
  const beside = (cells, { from, to }) => (cells ?? []).filter((other) => other.from < to && from < other.to);
  grid.forEach((cells, row) => {
    const [over, under] = ["top", "bottom"].map((side) => Math.max(0, ...cells.map(({ cell }) => marginOf(cell, side))));
    let most = 0;
    for (const one of cells) {
      if (one.cell.verticalMerge && one.cell.verticalMerge !== "restart") continue;
      const above = beside(grid[row - 1], one).map(({ lines }) => lines.bottom);
      const below = beside(grid[one.last + 1], one).map(({ lines }) => lines.top);
      const room = (line) => (line ? line.width * POINT : 0);
      const takes = room(one.lines.top) || Math.max(0, ...above.map(room));
      const ends = one.last === grid.length - 1 ? room(one.lines.bottom) : 0;
      const first = over + takes - Math.max(drawn(one.lines.top), ...above.map(drawn)) / 2;
      const last = under + ends - Math.max(drawn(one.lines.bottom), ...below.map(drawn)) / 2;
      const values = one.cell.cssStyle;
      values["padding-top"] = `${Math.max(0, first).toFixed(3)}px`;
      values["padding-bottom"] = `${Math.max(0, last).toFixed(3)}px`;
      // More than there is room for is taken from under the words: a cell has no margin, and hands this one on (light-cell-looks.js underLast).
      const less = Math.min(0, first) + Math.min(0, last);
      if (less < -0.005) values["margin-top"] = `${less.toFixed(3)}px`;
      most = Math.max(most, over + under + takes + ends);
    }
    const { height } = rows[row].cssStyle;
    if (height) rows[row].cssStyle.height = `${(pixels(height) + (rows[row].exactly ? under : most)).toFixed(3)}px`;
  });
}

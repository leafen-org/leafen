// A chart of a sheet as what draws a deck's charts is given it (light-sheet-pieces.js): its values, names and labels are
// those of the cells it is of, as the sheet beside it shows them, where it can be told which — a file may keep none with
// the chart, or old ones —, and those kept with it where it can't (cells of another file). As the sheet's editor draws it,
// a hidden row or column is left out, words among values count as nothing, and a chart that says no ground, edge or
// letters of its own has a white one, a thin grey one and small grey letters.
import { chartStill, firstAtFoot, reachesEdges, standLegend, standRound } from "./light-chart-said.js";
import { piecesOf, placeOf } from "./light-formula-refs.js";
import { formatOf, numberWords } from "./light-number-words.js";
import { allOf, childOf, childrenOf } from "./light-sheet-parts.js";

const CELLS_MOST = 100_000;
const DRAWING = "http://schemas.openxmlformats.org/drawingml/2006/main";
const isOn = (element) => !["0", "false"].includes(element?.getAttribute("val") ?? "1");
const isOff = (element) => Boolean(element) && !isOn(element);

/** The cells a formula names, a range after another — { sheet, s, e } —, or null where they aren't cells of this book. */
function areasOf(book, formula, on = null, depth = 0) {
  const pieces = piecesOf(String(formula ?? "").replace(/^=/u, "")).filter(({ kind, text }) => kind !== "space" && !["(", ")"].includes(text));
  const areas = [];
  for (let at = 0, sheet = on; at < pieces.length; at += 1) {
    const { kind, text } = pieces[at];
    if (kind === "sheet") {
      const name = text.slice(0, -1).replace(/^'|'$/gu, "").replace(/''/gu, "'");
      sheet = book.SheetNames.find((one) => one.toLowerCase() === name.toLowerCase()) ?? null;
      if (!sheet) return null;
    } else if (["cell", "rows", "columns"].includes(kind)) {
      const place = placeOf(pieces[at]);
      if (!place || !sheet) return null;
      let [r, c, toR, toC] = place;
      if (pieces[at + 1]?.text === ":") {
        const other = pieces[at + 2]?.kind === "sheet" ? at + 3 : at + 2;
        const end = pieces[other]?.kind === "cell" ? placeOf(pieces[other]) : null;
        if (!end) return null;
        [r, c, toR, toC] = [Math.min(r, end[0]), Math.min(c, end[1]), Math.max(r, end[2]), Math.max(c, end[3])];
        at = other;
      }
      areas.push({ sheet, s: { r, c }, e: { r: toR, c: toC } });
    } else if (kind === "word" && depth < 8) {
      const names = (book.Workbook?.Names ?? []).filter((name) => name.Name.toLowerCase() === text.toLowerCase());
      const name = names.find(({ Sheet }) => Sheet != null && book.SheetNames[Sheet] === sheet) ?? names.find(({ Sheet }) => Sheet == null) ?? names[0];
      const meant = name && areasOf(book, name.Ref, sheet, depth + 1);
      if (!meant) return null;
      areas.push(...meant);
    } else if (text === ",") sheet = on;
    else return null;
  }
  return areas.length ? areas : null;
}

/** The cells of the areas, a line after another: across each row where they are wider than tall, down each column else; without those hidden where `shown`. */
function linesOf(XLSX, book, areas, shown) {
  const lines = [];
  let count = 0;
  for (const { sheet, s, e } of areas) {
    const ws = book.Sheets[sheet];
    const used = ws?.["!ref"] ? XLSX.utils.decode_range(ws["!ref"]).e : { r: -1, c: -1 };
    // A whole column goes as far as the sheet does.
    const [toR, toC] = [e.r - s.r > 100_000 ? Math.min(e.r, used.r) : e.r, e.c - s.c > 10_000 ? Math.min(e.c, used.c) : e.c];
    const along = (from, to, hidden) => Array.from({ length: Math.max(0, to - from + 1) }, (_, i) => from + i).filter((i) => !shown || !hidden?.[i]?.hidden);
    const [rows, columns] = [along(s.r, toR, ws?.["!rows"]), along(s.c, toC, ws?.["!cols"])];
    if ((count += rows.length * columns.length) > CELLS_MOST) return null;
    const cell = (r, c) => ws?.["!data"]?.[r]?.[c];
    if (columns.length > rows.length) lines.push(...rows.map((r) => columns.map((c) => cell(r, c))));
    else lines.push(...columns.map((c) => rows.map((r) => cell(r, c))));
  }
  return lines;
}

/** The cells a formula of `sheet` names, one after another, those hidden left out; none where it names none of this book. */
export function cellsNamed(XLSX, book, formula, sheet) {
  const areas = areasOf(book, formula, sheet);
  return (areas && linesOf(XLSX, book, areas, true))?.flat() ?? [];
}

const words = (cell) => (cell && cell.t !== "z" ? cell.w ?? (cell.v == null ? "" : String(cell.v)) : "");
const hasWords = (cells) => cells.some((cell) => cell?.t === "s" && words(cell));
/** A cell no value is known of: its formula's isn't kept, or couldn't be worked out (light-sheet-formulas.js). */
const isUnknown = (cell) => cell?.t === "z" && Boolean(cell.f);

/** What makes an element of a chart's own names. */
const makerOf = (chart) => (name, attributes = {}, text) => {
  const element = chart.ownerDocument.createElementNS(chart.namespaceURI, chart.prefix ? `${chart.prefix}:${name}` : name);
  for (const [key, value] of Object.entries(attributes)) element.setAttribute(key, value);
  if (text !== undefined) element.textContent = text;
  return element;
};
/** What a reference keeps of the values it is of; those that are null aren't there. */
const cacheOf = (make, name, values, format) => {
  const kept = make(name);
  if (format !== undefined) kept.append(make("formatCode", {}, format || "General"));
  kept.append(make("ptCount", { val: values.length }));
  values.forEach((value, idx) => {
    if (value === null || value === undefined) return;
    const point = make("pt", { idx });
    point.append(make("v", {}, String(value)));
    kept.append(point);
  });
  return kept;
};
/** Names a series that has no name. */
function nameSeries(make, one, says) {
  if (childOf(one, "tx")) return;
  const [name, ref] = [make("tx"), make("strRef")];
  ref.append(make("f"), cacheOf(make, "strCache", [says]));
  name.append(ref);
  (childOf(one, "order") ?? childOf(one, "idx"))?.after(name);
}

/** Has an axis of numbers whose format is its values' say theirs. */
function axesSay(make, area) {
  for (const group of [...(area?.children ?? [])].filter((one) => /Chart$/u.test(one.localName) && childOf(one, "grouping")?.getAttribute("val") !== "percentStacked")) {
    const code = allOf(group, "ser").map((one) => childOf(one, childOf(one, "yVal") ? "yVal" : "val", "numRef", "numCache", "formatCode")?.textContent).find(Boolean);
    const across = childrenOf(area, "valAx").filter((one) => childrenOf(group, "axId").some((id) => id.getAttribute("val") === childOf(one, "axId")?.getAttribute("val"))).at(-1);
    const format = childOf(across, "numFmt");
    if (!code || !across || (format && format.getAttribute("sourceLinked") !== "1")) continue;
    format?.remove();
    across.insertBefore(make("numFmt", { formatCode: code, sourceLinked: "1" }), ["majorTickMark", "minorTickMark", "tickLblPos", "spPr", "txPr", "crossAx"].map((name) => childOf(across, name)).find(Boolean) ?? null);
  }
}

/**
 * The chart's part (`root`) as text with the values kept in it, as a document's is drawn (light-doc-charts.js): its
 * editor gives a chart that says no ground or edge none. series(n) names one that has no name.
 */
export function chartAsKept(root, series) {
  const chart = root.cloneNode(true);
  const make = makerOf(chart);
  allOf(chart, "ser").forEach((one, at) => nameSeries(make, one, series(at + 1)));
  axesSay(make, childOf(chart, "chart", "plotArea"));
  withLooks(chart, make, { ground: false, title: 1400 });
  firstAtFoot(chart);
  return new XMLSerializer().serializeToString(chart);
}

/**
 * The chart's part (`root`) as text, its values the cells'. marked(name) has a sheet's cells know their formats;
 * series(n) names one that has no name.
 */
export function chartOfCells(XLSX, book, root, { marked, region, series }) {
  const chart = root.cloneNode(true);
  const make = makerOf(chart);
  const date1904 = Boolean(book.Workbook?.WBProps?.date1904);
  const shown = !isOff(childOf(chart, "chart", "plotVisOnly"));
  const formatted = (cell) => cell?.z || formatOf(XLSX, book, cell ?? {}, region);
  const cache = (...given) => cacheOf(make, ...given);
  // The lines a reference names, or null where they are to be left as the file keeps them.
  const read = (ref) => {
    const areas = areasOf(book, childOf(ref, "f")?.textContent);
    if (!areas) return null;
    for (const { sheet } of areas) marked(sheet);
    const lines = linesOf(XLSX, book, areas, shown);
    return !lines || lines.some((line) => line.some(isUnknown)) ? null : lines;
  };
  const renew = (ref, name, kept) => {
    for (const old of [...ref.children]) if (/Cache$/u.test(old.localName)) old.remove();
    const other = make(name);
    other.append(...ref.childNodes);
    childOf(other, "f")?.after(kept);
    ref.replaceWith(other);
  };
  // The days or numbers along an axis that says a format of its own are in it.
  const axis = childOf(chart, "chart", "plotArea");
  const along = [...childrenOf(axis, "dateAx"), ...childrenOf(axis, "catAx")].map((one) => childOf(one, "numFmt")).find((format) => format?.getAttribute("sourceLinked") === "0")?.getAttribute("formatCode");
  const label = (cell) => (cell?.t === "n" && along && !/^general$/iu.test(along) ? numberWords(XLSX, along, cell.v, date1904, region) : words(cell));
  const number = (cell) => (cell?.t === "n" ? cell.v : cell?.t === "b" ? Number(cell.v) : cell?.t === "s" && words(cell) ? 0 : null);

  for (const [at, one] of allOf(chart, "ser").entries()) {
    for (const source of one.children) {
      const ref = childrenOf(source, "strRef")[0] ?? childrenOf(source, "numRef")[0] ?? childrenOf(source, "multiLvlStrRef")[0];
      const lines = ref && read(ref);
      if (!lines) continue;
      const cells = lines.flat();
      if (source.localName === "tx") renew(ref, "strRef", cache("strCache", [cells.map(words).filter(Boolean).join(" ")]));
      else if (source.localName === "cat") {
        // Labels on more levels than one are each what its levels say, the outer one said once.
        const levels = ref.localName === "multiLvlStrRef" && lines.length > 1 ? lines : [cells];
        renew(ref, "strRef", cache("strCache", levels[0].map((_, i) => levels.map((level) => label(level[i])).filter(Boolean).join(" "))));
      } else if (source.localName === "xVal" && hasWords(cells)) renew(ref, "numRef", cache("numCache", cells.map((_, i) => i + 1), "General"));
      else renew(ref, "numRef", cache("numCache", cells.map(number), formatted(cells.find((cell) => cell?.t === "n"))));
    }
    nameSeries(make, one, series(at + 1));
  }
  axesSay(make, axis);
  // The words of a title kept in a cell.
  for (const title of allOf(chart, "title")) {
    const ref = childOf(title, "tx", "strRef");
    const lines = ref && read(ref);
    if (lines) renew(ref, "strRef", cache("strCache", [lines.flat().map(words).filter(Boolean).join(" ")]));
  }
  withLooks(chart, make);
  firstAtFoot(chart);
  return new XMLSerializer().serializeToString(chart);
}

/** Gives a chart that says no ground, edge, lines or letters of its own those the editor gives it, the first two where `ground`; a title is of the size `title`, in hundredths of a point. */
function withLooks(chart, make, { ground = true, title: large = 1050 } = {}) {
  const parsed = (xml) => chart.ownerDocument.importNode(new DOMParser().parseFromString(`<a:x xmlns:a="${DRAWING}">${xml}</a:x>`, "application/xml").documentElement, true).childNodes;
  const line = (color) => `<a:ln w="9525"><a:solidFill><a:srgbClr val="${color}"/></a:solidFill></a:ln>`;
  const put = (element, name, xml, before) => {
    if (childOf(element, name)) return;
    const said = make(name);
    said.append(...parsed(xml));
    element.insertBefore(said, before.map((one) => childOf(element, one)).find(Boolean) ?? null);
  };
  const grey = '<a:solidFill><a:srgbClr val="595959"/></a:solidFill>';
  const letters = '<a:bodyPr/><a:lstStyle/><a:p><a:pPr><a:defRPr sz="900">' + grey + '</a:defRPr></a:pPr><a:endParaRPr lang="en-US"/></a:p>';
  put(chart, "spPr", ground ? `<a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill>${line("D9D9D9")}` : "<a:noFill/><a:ln><a:noFill/></a:ln>", ["txPr", "externalData", "printSettings", "userShapes", "extLst"]);
  put(chart, "txPr", letters, ["externalData", "printSettings", "userShapes", "extLst"]);
  const area = childOf(chart, "chart", "plotArea");
  for (const axis of [...(area?.children ?? [])].filter(({ localName }) => /Ax$/u.test(localName))) {
    for (const lines of childrenOf(axis, "majorGridlines")) put(lines, "spPr", line("E3E3E3"), []);
    put(axis, "spPr", line("BFBFBF"), ["txPr", "crossAx"]);
    put(axis, "txPr", letters, ["crossAx"]);
  }
  for (const labels of allOf(area, "dLbls")) if (!childOf(labels, "delete")) put(labels, "txPr", letters, ["dLblPos", "showLegendKey", "showVal", "showCatName", "showSerName", "showPercent", "showBubbleSize", "separator", "showLeaderLines", "extLst"]);
  // A title's letters where it says none of their size: no larger than a chart in a sheet has room for.
  for (const title of allOf(chart, "title")) {
    for (const said of [...allOf(title, "defRPr"), ...allOf(title, "rPr")].filter((one) => !one.hasAttribute("sz") && !one.children.length)) {
      said.setAttribute("sz", title.parentNode.localName === "chart" ? String(large) : "900");
      if (!said.hasAttribute("b")) said.setAttribute("b", "0");
      said.append(...parsed(grey));
    }
  }
  const groups = [...(area?.children ?? [])].filter(({ localName }) => /Chart$/u.test(localName));
  for (const group of groups) {
    // Its points are each of a color of their own only where it says so.
    if (!childOf(group, "varyColors") && !/^(?:pie|pie3D|doughnut|ofPie|stock|surface|surface3D)Chart$/u.test(group.localName)) group.insertBefore(make("varyColors", { val: "0" }), childrenOf(group, "ser")[0] ?? null);
    // Charts of more kinds than one in one count their series' colors on from one another.
    if (groups.length < 2) continue;
    for (const one of childrenOf(group, "ser")) {
      const color = `<a:solidFill><a:schemeClr val="accent${((Number(childOf(one, "idx")?.getAttribute("val")) || 0) % 6) + 1}"/></a:solidFill>`;
      put(one, "spPr", /^(?:line|scatter|radar)/u.test(group.localName) ? `<a:ln w="28575">${color}</a:ln>` : color, ["invertIfNegative", "pictureOptions", "marker", "explosion", "dPt", "dLbls", "trendline", "errBars", "cat", "val", "xVal", "yVal"]);
    }
  }
}

/** Has each axis of points that are all far from nothing begin near them, as the editor does, where the file doesn't say where it does. */
function farAxes(drawn, option, root) {
  const axes = childrenOf(childOf(root, "plotArea"), "valAx");
  const spans = ["xAxis", "yAxis"].map((name, at) => {
    const said = axes.find((axis) => ["b", "t"].includes(childOf(axis, "axPos")?.getAttribute("val")) === (at === 0));
    const values = option.series.flatMap(({ data }) => data ?? []).map((point) => (point?.value ?? point)?.[at]).filter(Number.isFinite);
    const [low, high] = [Math.min(...values), Math.max(...values)];
    if (childOf(said, "scaling", "min") || childOf(said, "scaling", "max") || !(low > 0) || !(high > low) || (high - low) * 6 > high) return {};
    const size = 10 ** Math.floor(Math.log10((high - low) / 5));
    const interval = [1, 2, 5, 10].map((step) => step * size).find((step) => step * 6 >= high - low);
    return { [name]: [{ min: Math.floor(low / interval) * interval, max: (Math.floor(high / interval) + 1) * interval, interval }] };
  });
  drawn.setOption(Object.assign({}, ...spans));
}

/** Has a chart drawn stand in a frame as small as a sheet's are, where the file doesn't say where in it: its title close to the top, and the rest in what the title, the legend and an axis's own title leave. */
export function standInFrame(drawn, chart, wide, tall) {
  const [option, root] = [drawn.getOption(), childOf(chart, "chart")];
  // One of a kind that isn't drawn comes as words that it is; one of nothing yet is its empty frame.
  if (!option.series?.length) {
    if (allOf(root, "ser").length) throw new Error("the chart can't be drawn");
    return drawn.clear();
  }
  const held = (element) => Boolean(childOf(element, "layout", "manualLayout"));
  const [title, legend] = [option.title?.[0]?.text && childOf(root, "title"), childOf(root, "legend")];
  const side = legend && !["1", "true"].includes(childOf(legend, "overlay")?.getAttribute("val") ?? "") ? childOf(legend, "legendPos")?.getAttribute("val") ?? "r" : "";
  // A sheet only read moves none of it, and may be printed as soon as it is drawn.
  chartStill(drawn);
  if (title && !held(title)) drawn.setOption({ title: [{ top: 7 }] });
  if (option.xAxis?.[0]?.type === "category") drawn.setOption({ xAxis: option.xAxis.map(() => ({ boundaryGap: !reachesEdges(chart) })) });
  if (option.xAxis?.[0]?.type === "value" && option.yAxis?.[0]?.type === "value" && allOf(root, "scatterChart").length) farAxes(drawn, option, root);
  const over = title && !["1", "true"].includes(childOf(title, "overlay")?.getAttribute("val") ?? "") ? 15 + Math.round((option.title[0].textStyle?.fontSize ?? 14) * 1.36) : 12;
  standLegend(drawn, option, title && over);
  if (held(childOf(root, "plotArea")) || tall < 80) return;
  const beside = Math.min(wide * 0.4, 28 + 13 * Math.max(0, ...(option.legend?.[0]?.data ?? []).map((one) => String(one?.name ?? one).length)));
  const room = { left: side === "l" ? beside : 0, right: ["r", "tr"].includes(side) ? beside : 0, top: over + (side === "t" ? 24 : 0), bottom: side === "b" ? 38 : 10 };
  if (option.grid?.length) {
    // Numbers under it that would run into one another are fewer.
    drawn.setOption({ xAxis: option.xAxis.map(() => ({ axisLabel: { hideOverlap: true } })) });
    const named = option.yAxis?.some(({ name, position }) => name && position !== "right");
    drawn.setOption({ grid: [{ top: room.top, ...(named && typeof option.grid[0].left === "number" ? { left: option.grid[0].left + 18 } : {}) }] });
    return;
  }
  const center = [(wide + room.left - room.right) / 2, (tall + room.top - room.bottom) / 2];
  const radius = Math.max(10, Math.min(wide - room.left - room.right - 16, tall - room.top - room.bottom) / 2);
  if (option.radar?.length) drawn.setOption({ radar: [{ center, radius: Math.max(10, radius - 18) }] });
  if (!option.series.some(({ type }) => type === "pie")) return;
  // Shares are said whole, but where their format says more.
  const said = allOf(root, "dLbls").map((labels) => childOf(labels, "numFmt")?.getAttribute("formatCode")).find((code) => code?.includes("%"));
  drawn.setOption({ series: option.series.map(() => ({ percentPrecision: /\.(0+)/u.exec(said ?? "")?.[1].length ?? 0 })) });
  standRound(drawn, option, center, radius);
}

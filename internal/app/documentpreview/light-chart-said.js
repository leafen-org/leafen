// What a chart says of itself, in what pptx-renderer (vendor/) draws as the editors do: for a deck's charts, a sheet's and
// a document's, which it all draws (light-deck.js).
import { allOf, childOf, childrenOf } from "./light-sheet-parts.js";

const MAIN = "http://schemas.openxmlformats.org/drawingml/2006/main";
/** A point, in the pixels of a page. */
const POINT = 4 / 3;
const FILLS = ["noFill", "solidFill", "gradFill", "blipFill", "pattFill", "grpFill"];
const AFTER_FILL = ["ln", "effectLst", "effectDag", "scene3d", "sp3d", "extLst"];
const AFTER_LOOKS = ["invertIfNegative", "pictureOptions", "dPt", "dLbls", "trendline", "errBars", "cat", "val", "shape", "extLst"];

/** How large, in points, the marks of an area, which has none, are said to be where it reaches the chart's edges: what draws it knows no word for that. */
const TO_EDGES = 2;

/**
 * Whether the points of a chart (its root element) reach from one edge of it to the other, as its axis of values says that
 * it crosses the other: at a point there. Else, and round bars, there is half of a point's room at each end.
 */
export function reachesEdges(chart) {
  const area = childOf(chart, "chart", "plotArea");
  const groups = [...(area?.children ?? [])].filter(({ localName }) => /^(?:area|line|bar)(?:3D)?Chart$/u.test(localName));
  if (!groups.length || groups.some(({ localName }) => localName.startsWith("bar"))) return false;
  const named = childrenOf(groups[0], "axId").map((one) => one.getAttribute("val"));
  const across = childrenOf(area, "valAx").find((axis) => named.includes(childOf(axis, "axId")?.getAttribute("val")));
  return childOf(across, "crossBetween")?.getAttribute("val") === "midCat";
}

/** A chart's part, in text, with its letters of the size they say: what draws it takes that, in points, for pixels, but for the chart's own. As it came where it can't be read. */
export function chartSaid(xml) {
  const doc = new DOMParser().parseFromString(xml, "application/xml");
  const space = doc.documentElement;
  if (space.localName !== "chartSpace" || doc.querySelector("parsererror")) return xml;
  const own = childOf(space, "txPr");
  for (const letters of [...allOf(space, "defRPr"), ...allOf(space, "rPr"), ...allOf(space, "endParaRPr")]) {
    const size = Number(letters.getAttribute("sz"));
    if (size && !own?.contains(letters)) letters.setAttribute("sz", String(Math.round(size * POINT)));
  }
  const toEdges = reachesEdges(space);
  for (const one of [...allOf(space, "areaChart"), ...allOf(space, "area3DChart")].flatMap((group) => childrenOf(group, "ser"))) {
    bareEdge(one);
    if (!toEdges) continue;
    const [marker, size] = ["marker", "size"].map((name) => madeIn(one, name));
    size.setAttribute("val", TO_EDGES);
    marker.append(size);
    one.append(marker);
  }
  return new XMLSerializer().serializeToString(doc);
}

const filled = (looks) => FILLS.some((name) => childOf(looks, name));
const madeIn = (one, name) => one.ownerDocument.createElementNS(one.namespaceURI, one.prefix ? `${one.prefix}:${name}` : name);
/** How a series says it looks, its element for that made where it has none. */
function looksOf(one) {
  const said = childOf(one, "spPr");
  if (said) return said;
  return one.insertBefore(madeIn(one, "spPr"), AFTER_LOOKS.map((name) => childOf(one, name)).find(Boolean) ?? null);
}

/** Has a series that says no color of its own say the one its place gives it, to keep it in another place. */
function ownColor(one, nth) {
  const [doc, looks] = [one.ownerDocument, looksOf(one)];
  if (filled(looks)) return;
  const [fill, color] = [doc.createElementNS(MAIN, "a:solidFill"), doc.createElementNS(MAIN, "a:schemeClr")];
  color.setAttribute("val", `accent${(nth % 6) + 1}`);
  fill.append(color);
  looks.insertBefore(fill, AFTER_FILL.map((name) => childOf(looks, name)).find(Boolean) ?? null);
}

/** Has an area that names no line round it have none, as the editors do: what draws it draws a thick one, over the areas in front of it too. */
function bareEdge(one) {
  const [doc, looks] = [one.ownerDocument, looksOf(one)];
  const said = childOf(looks, "ln");
  if (said && filled(said)) return;
  const line = said ?? looks.insertBefore(doc.createElementNS(MAIN, "a:ln"), AFTER_FILL.slice(1).map((name) => childOf(looks, name)).find(Boolean) ?? null);
  line.prepend(doc.createElementNS(MAIN, "a:noFill"));
}

/**
 * Has the first of the bars that lie beside one another nearest the foot of a chart (its root element), and last in the
 * legend, as the editors of a sheet and of a document draw them; a deck's has it on top, as pptx-renderer does.
 */
export function firstAtFoot(chart) {
  for (const group of [...allOf(chart, "barChart"), ...allOf(chart, "bar3DChart")]) {
    const grouping = childOf(group, "grouping")?.getAttribute("val") ?? "clustered";
    const all = childrenOf(group, "ser").map((one, at) => ({ one, order: Number(childOf(one, "order")?.getAttribute("val") ?? at) })).sort((a, b) => a.order - b.order);
    if (childOf(group, "barDir")?.getAttribute("val") !== "bar" || grouping !== "clustered" || all.length < 2) continue;
    all.forEach(({ one }, at) => {
      ownColor(one, at);
      childOf(one, "order")?.setAttribute("val", String(all.length - 1 - at));
    });
  }
}

/**
 * Has a chart drawn stand at once as it does at the end of its coming, as one that is printed or made a picture is to.
 * Only told to come no longer, the marks of its lines, which grow, stayed as small as they were then: nothing.
 */
export function chartStill(chart) {
  const option = chart.getOption();
  chart.clear();
  chart.setOption({ ...option, animation: false });
}

/**
 * Stands the round charts of `option`, a chart's drawn, round a middle, with `radius` pixels from it for the widest of them
 * and what stands out of it: words beside its slices, and slices pulled from the others.
 */
export function standRound(chart, option, center, radius) {
  const round = option.series.filter(({ type }) => type === "pie");
  const most = Math.max(...round.map(({ radius: said }) => parseFloat([said].flat().at(-1))));
  const outside = round.some(({ label }) => label?.show !== false && label?.position !== "inside" && label?.position !== "center");
  const pulled = Math.max(0, ...round.filter(({ data }) => data?.some(({ selected }) => selected)).map(({ selectedOffset }) => selectedOffset || 0));
  const reach = Math.max(4, outside ? radius * 0.82 : radius - pulled);
  const part = (said) => (parseFloat(said) / most) * reach;
  const stood = ({ radius: said }) => ({ center, radius: Array.isArray(said) ? said.map(part) : part(said), labelLine: { length: 5, length2: 3 } });
  chart.setOption({ series: option.series.map((one) => (one.type === "pie" ? stood(one) : {})) });
}

/**
 * Has the legend of a chart drawn stand `under` pixels down where it lies along the top, under the title that had come over
 * it, and name the series of a stacked area in their order, not the last first, as the editors do.
 */
export function standLegend(chart, option, under) {
  const legend = chart.getDom().parentElement?.querySelector(".pptx-chart-custom-legend");
  if (!legend) return;
  if (option.series.some(({ areaStyle, stack }) => areaStyle && stack)) legend.append(...[...legend.children].reverse());
  if (under && legendOnTop(option)) legend.style.top = `${under}px`;
}
/** Whether a chart's legend lies along its top, where the file doesn't say another place for it. */
const legendOnTop = ({ legend: [legend] = [] }) => legend?.data?.length > 0 && legend.orient === "horizontal" && typeof legend.top === "number" && legend.bottom == null;

/** What a line of a deck's title or legend takes beside its letters, and what is left round a chart, of its frame. */
const [BESIDE_WORDS, ROUND_CHART] = [8, 1 / 16];

/**
 * Has a deck's chart, just drawn, stand as the editor of decks has it: a round one in what its title and its legend leave,
 * where it is drawn as if it had no title; and an area from edge to edge only where its file says so.
 */
function standInDeck(chart) {
  const option = chart.getOption();
  if (!option.series?.length) return;
  const areas = option.series.filter(({ type, areaStyle }) => type === "line" && areaStyle);
  if (areas.length && option.xAxis?.[0]?.type === "category") {
    const bars = option.series.some(({ type }) => type === "bar");
    chart.setOption({ xAxis: [{ boundaryGap: bars || !areas.some(({ symbolSize }) => Math.round(symbolSize / POINT) === TO_EDGES) }] });
  }
  const [wide, tall] = [chart.getWidth(), chart.getHeight()];
  const [title, legend] = [option.title?.[0], option.legend?.[0]];
  const lineOf = ({ fontSize }) => fontSize * 1.2 + BESIDE_WORDS;
  standLegend(chart, option, title?.text && tall * ROUND_CHART + lineOf(title.textStyle) - BESIDE_WORDS);
  if (title?.text && legendOnTop(option) && typeof option.grid?.[0]?.top === "number") {
    chart.setOption({ grid: [{ top: 16 + lineOf(title.textStyle) + lineOf(legend.textStyle) }] });
  }
  const round = option.series.find(({ type }) => type === "pie");
  if (!round) return;
  // On which side its legend has room of its own is told by which way what draws it moved it from the middle.
  const [across, down] = round.center.map(parseFloat);
  const pen = document.createElement("canvas").getContext("2d");
  pen.font = `${legend?.textStyle?.fontSize ?? 12}px ${legend?.textStyle?.fontFamily ?? "sans-serif"}`;
  const beside = across === 50 ? 0 : Math.max(0, ...legend.data.map((one) => pen.measureText(one.name ?? one).width)) + legend.itemWidth + BESIDE_WORDS;
  const room = {
    left: wide * ROUND_CHART + (across > 50 ? beside : 0), right: wide * ROUND_CHART + (across < 50 ? beside : 0),
    top: tall * ROUND_CHART + (title?.text ? lineOf(title.textStyle) : 0) + (down === 60 ? lineOf(legend.textStyle) : 0),
    bottom: tall * ROUND_CHART + (down === 45 ? lineOf(legend.textStyle) : 0),
  };
  const center = [(wide + room.left - room.right) / 2, (tall + room.top - room.bottom) / 2];
  standRound(chart, option, center, Math.min(wide - room.left - room.right, tall - room.top - room.bottom) / 2);
}

/** Where what draws a deck puts its charts: each stands as the editor has it, and is told to `also`, another such place. */
export class DeckCharts extends Set {
  constructor(also) {
    super();
    this.also = also;
  }

  add(chart) {
    standInDeck(chart);
    this.also?.add(chart);
    return super.add(chart);
  }

  delete(chart) {
    this.also?.delete(chart);
    return super.delete(chart);
  }
}

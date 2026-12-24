// A sheet's charts: the kinds offered, by the engine's names for them, what the engine tells of one, and one put in —
// columns of the cells chosen, or of those around the cell the person is in, named after what it shows — with its
// editor open beside the sheet (ChartEditor.tsx), where it is made any other.
import { t, type MessageKey } from "../i18n";
import type { Do } from "./types";

type Engine = (command: string, params?: object) => Promise<unknown>;
export type SeriesTold = { name: string | null; values: string; color: string | null; smooth: boolean; trendlines: number };
/** What a chart is made of and shows; `parts`, its data and what it is drawn with, from an engine that tells them: what changes them is shown with what they are now, or not at all. */
export type ChartTold = {
  id: number; kind: string; title: string | null; series: number; dataTable: object | null;
  parts?: {
    source: string | null; byRows: boolean; categories: string | null; series: SeriesTold[]; legend: string; xTitle: string | null; yTitle: string | null;
    dataLabels: boolean; gridlines: boolean; holeSize: number;
  };
};

/** A kind of chart: its mark (chartMarks.tsx), its name, the engine's name for it once made, and what it is asked for by; `smooth` for a line drawn in curves. */
export type ChartKind = { key: string; label: MessageKey; told: string; type: string; subtype?: string; smooth?: boolean };
const kind = (key: string, label: MessageKey, told: string, type: string, subtype?: string, smooth?: boolean): ChartKind => ({ key, label, told, type, subtype, smooth });
export const chartKinds: { label: MessageKey; kinds: ChartKind[] }[] = [
  { label: "chart.line", kinds: [kind("line", "chart.line", "Line", "line"), kind("smooth", "chart.smooth", "Line", "line", undefined, true), kind("markers", "chart.markers", "LineMarkers", "line", "markers")] },
  { label: "chart.combo", kinds: [kind("combo", "chart.combo", "Combo", "combo")] },
  { label: "chart.area", kinds: [
    kind("area", "chart.area", "Area", "area"), kind("areaStacked", "chart.areaStacked", "AreaStacked", "area", "stacked"), kind("areaFull", "chart.areaFull", "AreaStacked100", "area", "stacked100")] },
  { label: "chart.column", kinds: [
    kind("column", "chart.column", "ColumnClustered", "column"), kind("columnStacked", "chart.columnStacked", "ColumnStacked", "column", "stacked"),
    kind("columnFull", "chart.columnFull", "ColumnStacked100", "column", "stacked100")] },
  { label: "chart.bar", kinds: [
    kind("bar", "chart.bar", "BarClustered", "bar"), kind("barStacked", "chart.barStacked", "BarStacked", "bar", "stacked"), kind("barFull", "chart.barFull", "BarStacked100", "bar", "stacked100")] },
  { label: "chart.pie", kinds: [kind("pie", "chart.pie", "Pie", "pie"), kind("doughnut", "chart.doughnut", "Doughnut", "doughnut")] },
  { label: "chart.scatter", kinds: [kind("scatter", "chart.scatter", "Scatter", "scatter"), kind("bubble", "chart.bubble", "Bubble", "bubble")] },
  { label: "chart.statistics", kinds: [kind("histogram", "chart.histogram", "Histogram", "histogram"), kind("box", "chart.box", "BoxWhisker", "boxWhisker")] },
  { label: "chart.other", kinds: [
    kind("waterfall", "chart.waterfall", "Waterfall", "waterfall"), kind("radar", "chart.radar", "Radar", "radar"), kind("treemap", "chart.treemap", "Treemap", "treemap"),
    kind("sunburst", "chart.sunburst", "Sunburst", "sunburst"), kind("funnel", "chart.funnel", "Funnel", "funnel"), kind("stock", "chart.stock", "Stock", "stock")] },
];
const all = chartKinds.flatMap(({ kinds }) => kinds);
/** The kinds of a file's own that the list hasn't, by the nearest it has. */
const nearest: Record<string, string> = { LineStacked: "line", LineStacked100: "line", LineStacked100Markers: "markers", ScatterLines: "scatter" };
export function kindOfChart({ kind: told, parts }: ChartTold): ChartKind {
  const smooth = told === "Line" && Boolean(parts?.series.length) && parts!.series.every((one) => one.smooth);
  return all.find((one) => one.told === told && Boolean(one.smooth) === smooth) ?? all.find(({ key }) => key === nearest[told]) ?? all.find(({ key }) => key === "column")!;
}
/** The kinds that are one but for how they stand on each other: as they are, stacked, and stacked to the whole. */
export const stacking = ({ type }: ChartKind): ChartKind[] => (["area", "column", "bar"].includes(type) ? all.filter((one) => one.type === type) : []);
/** Whether a kind is drawn between two axes, which have titles and lines across. */
export const onAxes = ({ type }: ChartKind) => !["pie", "doughnut", "treemap", "sunburst", "funnel", "radar"].includes(type);

const area = /^(?:(.*)!)?\$?([A-Z]{1,3})\$?(\d+)(?::\$?([A-Z]{1,3})\$?(\d+))?$/iu;
const placeOf = (letters: string) => [...letters.toUpperCase()].reduce((sum, letter) => sum * 26 + letter.charCodeAt(0) - 64, 0);
const lettersOf = (place: number): string => (place > 0 ? lettersOf(Math.floor((place - 1) / 26)) + String.fromCharCode(65 + ((place - 1) % 26)) : "");
/** A reference without its dollars, and without its sheet where that is the one shown. */
export function plain(reference: string, sheet: string): string {
  const [, on, c1, r1, c2, r2] = area.exec(reference) ?? [];
  if (!c1) return reference;
  const cells = `${c1}${r1}${c2 && (c2 !== c1 || r2 !== r1) ? `:${c2}${r2}` : ""}`;
  return on && on.replace(/^'|'$/gu, "").replaceAll("''", "'") !== sheet ? `${on}!${cells}` : cells;
}
/** The cells a chart is drawn from: those it was made of, else the block its names, labels and values are in, as one from a file has. */
export function rangeOfChart({ parts }: ChartTold, sheet: string): string {
  if (!parts) return "";
  if (parts.source) return plain(parts.source, sheet);
  const found = [parts.categories, ...parts.series.flatMap(({ name, values }) => [name, values])].map((one) => area.exec(one ?? "")).filter((one): one is RegExpExecArray => Boolean(one));
  if (!found.length || new Set(found.map(([, on]) => on)).size > 1) return "";
  const columns = found.flatMap(([, , c1, , c2 = c1]) => [placeOf(c1), placeOf(c2)]);
  const rows = found.flatMap(([, , , r1, , r2 = r1]) => [Number(r1), Number(r2)]);
  return plain(`${found[0][1] ? `${found[0][1]}!` : ""}${lettersOf(Math.min(...columns))}${Math.min(...rows)}:${lettersOf(Math.max(...columns))}${Math.max(...rows)}`, sheet);
}

/** The words a reference, or a name written in the chart itself, says. */
export async function saidAt(engine: Engine, reference: string | null): Promise<string> {
  if (!reference) return "";
  const said = await engine("formulas.evaluate", { formula: `=${reference}` }).catch(() => "");
  return typeof said === "string" || typeof said === "number" ? String(said) : "";
}
/** The names of a chart's series, by their number where one has none. */
export const namesOf = (engine: Engine, { parts }: ChartTold): Promise<string[]> =>
  Promise.all((parts?.series ?? []).map(async ({ name }, at) => (await saidAt(engine, name)) || t("chart.seriesNamed", { n: at + 1 })));

type Book = { activeSheet: number; sheets: { name: string; charts?: ChartTold[] }[] };
/** A chart of the sheet shown, by its number, and that sheet's name. */
export async function chartHere(engine: Engine, id: number): Promise<{ chart: ChartTold; sheet: string } | null> {
  const { sheets, activeSheet } = (await engine("document.inspect")) as Book;
  const chart = sheets[activeSheet]?.charts?.find((one) => one.id === id);
  return chart ? { chart, sheet: sheets[activeSheet].name } : null;
}

/** Insert › Chart, and the toolbar's button. */
export const insertChart: Do = async (doing) => {
  const made = (await doing.run("insert.chart", { type: "column" })) as { chart?: number } | undefined;
  if (typeof made?.chart !== "number") return;
  // One of several series is named after them: the engine's own name for it is a word of its language. In the theme's
  // colours too: the engine's first style for a chart is grey.
  const here = await chartHere(doing.run, made.chart).catch(() => null);
  const names = await Promise.all((here?.chart.parts?.series ?? []).map(({ name }) => saidAt(doing.run, name)));
  const named = (here?.chart.series ?? 0) > 1 ? { title: names.length && names.every(Boolean) ? names.join(", ") : null } : {};
  await doing.run("chart.set", { chart: made.chart, style: 2, ...named });
  doing.chips?.panel("chart");
};

// Charts put in a document or a presentation from a spreadsheet of the drive
// (Insert › Chart › From spreadsheet) and kept linked to it, as the original's
// linked objects: the file keeps, beside itself in the drive, which chart of
// which spreadsheet each came from and the version of the spreadsheet it last
// took its values from, and a chart is filled again from the spreadsheet's
// newest version when asked to (Tools › Linked objects). A presentation's chart
// is found again by its slide and its own number; a document's charts have no
// name the engine keeps, so one is found by the words it draws — those it was
// last filled with.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { answer } from "./api";
import { chartsOf, type ChartKind, type SheetChart } from "./sheetCharts";

type Engine = (command: string, params?: object) => Promise<unknown>;
export type Linked = { key: string; sheet: string; chart: number; anchor: string; seen: string };
export type Source = { name: string; version: string; gone: boolean };

const prefix = "leafenChart.";
/** The file open, a document or a presentation. */
export const fileHere = () => {
  const match = /^\/office\/(?:document|presentation)\/d\/([^/]+)\//u.exec(window.location.pathname);
  return match ? decodeURIComponent(match[1]) : null;
};
const fields = (id: string, which: string) => `/drive/v3/files/${encodeURIComponent(id)}?supportsAllDrives=true&fields=${which}`;

/** The charts the file keeps linked. */
export async function linksOf(fileId: string): Promise<Linked[]> {
  const { appProperties = {} } = await answer<{ appProperties?: Record<string, string> }>(await fetchSignedIn(fields(fileId, "appProperties")));
  return Object.entries(appProperties).flatMap(([key, value]) => {
    const [sheet, chart, anchor, seen = ""] = value.split(" ");
    return key.startsWith(prefix) && sheet && anchor ? [{ key, sheet, chart: Number(chart), anchor, seen }] : [];
  });
}
/** Keeps a link, or (null) lets it go; each in one property, as the drive takes them (124 bytes, its key with it). */
async function keep(fileId: string, key: string, link: Omit<Linked, "key"> | null): Promise<void> {
  await answer(await fetchSignedIn(fields(fileId, "id"), {
    method: "PATCH", headers: { "content-type": "application/json" },
    body: JSON.stringify({ appProperties: { [key]: link && `${link.sheet} ${link.chart} ${link.anchor} ${link.seen}` } }),
  }));
}
export const unlink = (fileId: string, key: string) => keep(fileId, key, null);

/** The spreadsheet a chart came from, as the drive has it now. */
export async function sourceOf(sheet: string): Promise<Source> {
  const read = await fetchSignedIn(fields(sheet, "name,headRevisionId,trashed")).catch(() => null);
  if (!read?.ok) return { name: "", version: "", gone: true };
  const { name = "", headRevisionId = "", trashed = false } = (await read.json()) as { name?: string; headRevisionId?: string; trashed?: boolean };
  return { name, version: headRevisionId, gone: trashed };
}

/** The slide engine's names for a chart's kind. */
const slideKinds: Record<ChartKind, string> = {
  column: "column", columnStacked: "stackedColumn", bar: "bar", barStacked: "stackedBar", line: "line", area: "area", pie: "pie", doughnut: "doughnut", scatter: "scatter",
};
const data = (chart: SheetChart) => ({ categories: chart.categories, series: chart.series });

/** A short mark of the words a document's chart draws, to know it again. */
const markOf = (graphic: unknown) => {
  const words = JSON.stringify(((graphic as { items?: { type?: string; text?: string }[] } | undefined)?.items ?? []).flatMap((item) => (item.type === "text" ? [item.text] : [])));
  let sum = 0x811c9dc5;
  for (const letter of words) sum = Math.imul(sum ^ letter.charCodeAt(0), 0x01000193) >>> 0;
  return `w${sum.toString(16).padStart(8, "0")}`;
};
type Drawn = { block: number; off: number; type?: string; w?: number; graphic?: unknown };
/** A document's drawn objects in its order — what Select › Objects counts. */
async function drawnOf(engine: Engine): Promise<Drawn[]> {
  const { blocks = [] } = ((await engine("document.inspect", {})) ?? {}) as { blocks?: { index: number; objects?: Drawn[] }[] };
  return blocks.flatMap((block) => (block.objects ?? []).filter((one) => typeof one.w === "number").map((one) => ({ ...one, block: block.index })));
}

/** Puts the chart in where the person is: what finds it again. */
export async function putChart(engine: Engine, kind: "docx" | "pptx", chart: SheetChart): Promise<string> {
  if (kind === "pptx") {
    const { id } = (await engine("insert.chart", { type: slideKinds[chart.kind], ...data(chart) })) as { id: number };
    await engine("chart.options", { title: chart.title || null, id }).catch(() => undefined);
    const slide = (await engine("slide.inspect", {})) as { id: number };
    return `s${slide.id}.${id}`;
  }
  await engine("insert.chart", { type: chart.kind, data: data(chart), ...(chart.title ? { title: chart.title } : {}) });
  const { anchor, focus } = ((await engine("document.selection")) ?? {}) as { anchor?: { off: number; path: number[] }; focus?: { off: number } };
  const till = Math.max(anchor?.off ?? 0, focus?.off ?? 0);
  const put = (await drawnOf(engine)).filter((one) => one.type === "graphic" && one.block === anchor?.path[0] && one.off <= till).pop();
  return markOf(put?.graphic);
}

/** Finds the linked chart, and picks it where `pick`: its place among a document's drawn objects (0 on a slide), null where it isn't. */
export async function pickChart(engine: Engine, anchor: string, pick = true): Promise<number | null> {
  const slide = /^s(\d+)\.(\d+)$/u.exec(anchor);
  if (slide) {
    const { slides = [] } = ((await engine("document.inspect", {})) ?? {}) as { slides?: unknown[] };
    for (let index = 0; index < slides.length; index += 1) {
      const { id, shapes = [] } = ((await engine("slide.inspect", { index }).catch(() => null)) ?? {}) as { id?: number; shapes?: { id: number; kind?: string }[] };
      if (String(id) !== slide[1] || !shapes.some((shape) => String(shape.id) === slide[2] && shape.kind === "chart")) continue;
      if (!pick) return 0;
      await engine("slide.go", { index });
      await engine("selection.select", { id: Number(slide[2]) });
      return 0;
    }
    return null;
  }
  const index = (await drawnOf(engine)).findIndex((one) => one.type === "graphic" && markOf(one.graphic) === anchor);
  if (index < 0) return null;
  if (pick) await engine("select.objects", { index });
  return index;
}

/** Fills the linked chart again from the spreadsheet as it is now, and keeps the link with what finds it now. */
export async function refill(engine: Engine, fileId: string, link: Linked): Promise<boolean> {
  const source = await sourceOf(link.sheet);
  const bytes = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(link.sheet)}?alt=media`).then((read) => (read.ok ? read.arrayBuffer() : null));
  const chart = bytes && (await chartsOf(new Uint8Array(bytes)))[link.chart];
  const at = chart ? await pickChart(engine, link.anchor) : null;
  if (!chart || at === null) return false;
  let anchor = link.anchor;
  const slide = /^s\d+\.(\d+)$/u.exec(anchor);
  if (slide) {
    const id = Number(slide[1]);
    await engine("chart.type", { type: slideKinds[chart.kind], id }).catch(() => undefined);
    await engine("chart.data", { ...data(chart), id });
    await engine("chart.options", { title: chart.title || null, id }).catch(() => undefined);
  } else {
    await engine("chart.type", { type: chart.kind }).catch(() => undefined);
    await engine("chart.editData", { data: data(chart) });
    await engine("chart.title", { text: chart.title || null }).catch(() => undefined);
    anchor = markOf((await drawnOf(engine))[at]?.graphic);
  }
  await keep(fileId, link.key, { ...link, anchor, seen: source.version });
  return true;
}

/** Keeps a chart just put in linked to the spreadsheet it came from. */
export async function linkChart(fileId: string, sheet: string, chart: number, anchor: string): Promise<void> {
  const source = await sourceOf(sheet);
  await keep(fileId, `${prefix}${Date.now().toString(36)}`, { sheet, chart, anchor, seen: source.version });
}

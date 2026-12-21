// Charts put in a document or a presentation from a spreadsheet of the drive
// (Insert › Chart › From spreadsheet) and kept linked to it, as the original's
// linked objects: the file keeps, beside itself in the drive, which chart of
// which spreadsheet each came from and the version of the spreadsheet it last
// took its values from, and a chart is filled again from the spreadsheet's
// newest version when asked to (Tools › Linked objects). A presentation's chart
// is found again by its slide and its own number; a document's charts have no
// name the engine keeps, so one is found by the words it draws — those it was
// last filled with —, and of charts drawn alike, as those of one spreadsheet's
// chart are, by the order they were put in. A chart is filled while the person
// goes on writing: where they are stays theirs. The spreadsheet is kept as the drive names one item from
// another, which it takes only from someone who may read that item: anyone who
// may change the file may write beside it what they like, and a spreadsheet
// only its next reader may open would be read as them into the file. A link
// not kept so isn't followed.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { shownFileName } from "@leafen/shared-web/fileNames";
import { answer } from "./api";
import type { FileChange, FileResource } from "./filesWire.generated";
import { onSlide } from "./deckCalls";
import { aside, together, type Call } from "./engineCalls";
import { chartsOf, type ChartKind, type SheetChart } from "./sheetCharts";

type Engine = (command: string, params?: object) => Promise<unknown>;
export type Linked = { key: string; sheet: string; chart: number; anchor: string; seen: string };
export type Source = { name: string; version: string; gone: boolean };

const prefix = "leafenChart.";
/** How the drive names an item from a property's value. */
const named = "drive:";
/** The file open, a document or a presentation. */
export const fileHere = () => {
  const match = /^\/office\/(?:document|presentation)\/d\/([^/]+)\//u.exec(window.location.pathname);
  return match ? decodeURIComponent(match[1]) : null;
};
const fields = (id: string, which: string) => `/drive/v3/files/${encodeURIComponent(id)}?supportsAllDrives=true&fields=${which}`;

/** The charts the file keeps linked. */
export async function linksOf(fileId: string): Promise<Linked[]> {
  const { appProperties = {} } = await answer<Partial<Pick<FileResource, "appProperties">>>(await fetchSignedIn(fields(fileId, "appProperties")));
  return Object.entries(appProperties).sort(([one], [other]) => (one < other ? -1 : 1)).flatMap(([key, value]) => {
    const [source = "", chart, anchor, seen = ""] = value.split(" ");
    const sheet = source.startsWith(named) ? source.slice(named.length) : "";
    return key.startsWith(prefix) && sheet && anchor ? [{ key, sheet, chart: Number(chart), anchor, seen }] : [];
  });
}
/** Keeps a link, or (null) lets it go; each in one property, as the drive takes them (124 bytes, its key with it). */
async function keep(fileId: string, key: string, link: Omit<Linked, "key"> | null): Promise<void> {
  await answer(await fetchSignedIn(fields(fileId, "id"), {
    method: "PATCH", headers: { "content-type": "application/json" },
    body: JSON.stringify({ appProperties: { [key]: link && `${named}${link.sheet} ${link.chart} ${link.anchor} ${link.seen}` } } satisfies FileChange),
  }));
}
export const unlink = (fileId: string, key: string) => keep(fileId, key, null);

/** The spreadsheet a chart came from, as the drive has it now. */
export async function sourceOf(sheet: string): Promise<Source> {
  const read = await fetchSignedIn(fields(sheet, "name,headRevisionId,trashed")).catch(() => null);
  if (!read?.ok) return { name: "", version: "", gone: true };
  const { name = "", headRevisionId = "", trashed = false } = (await read.json()) as Partial<Pick<FileResource, "name" | "headRevisionId" | "trashed">>;
  return { name: shownFileName(name), version: headRevisionId, gone: trashed };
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
/** A document's drawn objects in its order, as it tells them — what Select › Objects counts. */
function drawnIn(inspected: unknown): Drawn[] {
  const { blocks = [] } = (inspected ?? {}) as { blocks?: { index: number; objects?: Drawn[] }[] };
  return blocks.flatMap((block) => (block.objects ?? []).filter((one) => typeof one.w === "number").map((one) => ({ ...one, block: block.index })));
}

/** Puts the chart in where the person is: what finds it again. In a document they go on writing after it: left chosen, the next letter would take its place. */
export async function putChart(engine: Engine, kind: "docx" | "pptx", chart: SheetChart): Promise<string> {
  if (kind === "pptx") {
    const { id } = (await engine("insert.chart", { type: slideKinds[chart.kind], ...data(chart) })) as { id: number };
    await engine("chart.options", { title: chart.title || null, id }).catch(() => undefined);
    const slide = (await engine("slide.inspect", {})) as { id: number };
    return `s${slide.id}.${id}`;
  }
  const [, put, , after] = await together({ execute: engine }, [
    ["insert.chart", { type: chart.kind, data: data(chart), ...(chart.title ? { title: chart.title } : {}) }], ["document.selection"], ["select.collapse", { end: true }], ["document.inspect"],
  ]);
  const { anchor, focus } = (put ?? {}) as { anchor?: { off: number; path: number[] }; focus?: { off: number } };
  const till = Math.max(anchor?.off ?? 0, focus?.off ?? 0);
  return markOf(drawnIn(after).filter((one) => one.type === "graphic" && one.block === anchor?.path[0] && one.off <= till).pop()?.graphic);
}

/** Where a linked chart is: its slide by number, or its place among a document's drawn objects; null where it isn't. `links` are all the file's, as they are now. */
async function placeOf(engine: Engine, link: Linked, links: Linked[]): Promise<number | null> {
  const slide = onASlide(link);
  const inspected = await engine("document.inspect", {});
  if (slide) {
    const { slides = [] } = (inspected ?? {}) as { slides?: { id: number }[] };
    const index = slides.findIndex(({ id }) => id === slide.slide);
    const { shapes = [] } = index < 0 ? {} : (((await engine("slide.inspect", { index }).catch(() => null)) ?? {}) as { shapes?: { id: number; kind?: string }[] });
    return shapes.some(({ id, kind }) => id === slide.id && kind === "chart") ? index : null;
  }
  const alike = drawnIn(inspected).flatMap((one, index) => (one.type === "graphic" && markOf(one.graphic) === link.anchor ? [index] : []));
  return alike[links.filter(({ anchor }) => anchor === link.anchor).findIndex(({ key }) => key === link.key)] ?? null;
}
/** The slide and the number of a presentation's chart, as its anchor names them; null for a document's. */
function onASlide({ anchor }: Linked): { slide: number; id: number } | null {
  const match = /^s(\d+)\.(\d+)$/u.exec(anchor);
  return match && { slide: Number(match[1]), id: Number(match[2]) };
}
export const chartThere = async (engine: Engine, link: Linked, links: Linked[]) => (await placeOf(engine, link, links)) !== null;

/** Picks the linked chart in the file, for the person. */
export async function pickChart(engine: Engine, link: Linked, links: Linked[]): Promise<void> {
  const index = await placeOf(engine, link, links);
  if (index === null) return;
  const slide = onASlide(link);
  if (slide) await together({ execute: engine }, [["slide.go", { index }], ["selection.select", { id: slide.id }]]);
  else await engine("select.objects", { index });
}

/** Fills the linked chart again from the spreadsheet as it is now, the person left where they are, and keeps the link with what finds it now: that link, null where it couldn't be filled. */
export async function refill(engine: Engine, fileId: string, link: Linked, links: Linked[]): Promise<Linked | null> {
  const source = await sourceOf(link.sheet);
  const bytes = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(link.sheet)}?alt=media`).then((read) => (read.ok ? read.arrayBuffer() : null));
  const chart = bytes && (await chartsOf(new Uint8Array(bytes)))[link.chart];
  const index = chart ? await placeOf(engine, link, links) : null;
  if (!chart || index === null) return null;
  let { anchor } = link;
  const slide = onASlide(link);
  if (slide) {
    const { id } = slide;
    const told = await onSlide({ execute: engine }, index, [
      ["chart.type", { type: slideKinds[chart.kind], id }], ["chart.data", { ...data(chart), id }], ["chart.options", { title: chart.title || null, id }],
    ]);
    if (told[1] === null) return null;
  } else {
    // The commands are of the chart chosen: with the caret out of the way first, one gone meanwhile fills no other the person has chosen.
    const calls: Call[] = [["caret.docStart"], ["select.objects", { index }], ["chart.type", { type: chart.kind }], ["chart.editData", { data: data(chart) }],
      ["chart.title", { text: chart.title || null }], ["document.inspect"]];
    const [told] = await aside({ execute: engine }, [calls]);
    if (!told?.[3]) return null;
    anchor = markOf(drawnIn(told[5])[index]?.graphic);
  }
  const now = { ...link, anchor, seen: source.version };
  await keep(fileId, link.key, now);
  return now;
}

/** Keeps a chart just put in linked to the spreadsheet it came from. */
export async function linkChart(fileId: string, sheet: string, chart: number, anchor: string): Promise<void> {
  const source = await sourceOf(sheet);
  await keep(fileId, `${prefix}${Date.now().toString(36)}`, { sheet, chart, anchor, seen: source.version });
}

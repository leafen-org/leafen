// What the menus and the toolbar show of where the person is: the engine is
// asked how the text, cell or shape they are at is written, each time they
// have typed or pressed something, and what its window shows.
import type { Kind } from "../engine";
import { sheetShows } from "./sheetShows";
import { functionsKnown, knowFunctions } from "./sheetsMore";
import type { Here } from "./types";

type Control = { execute: (command: string, params?: object) => Promise<unknown>; uiInspect: () => Promise<unknown> };
type Shown = Record<string, unknown>;

export const nowhere: Here = { picked: false, view: {} };

const text = (value: unknown) => (typeof value === "string" ? value : undefined);

/** A colour as an engine tells it — "FF0000", { Rgb: 16711680 }, "auto" — as RRGGBB, or null for none or one of a theme. */
function colourOf(value: unknown): string | null {
  if (typeof value === "string") return /^#?[0-9A-Fa-f]{6}$/u.test(value) ? value.replace("#", "").toUpperCase() : null;
  const rgb = (value as { Rgb?: unknown } | null)?.Rgb;
  return typeof rgb === "number" ? (rgb & 0xffffff).toString(16).padStart(6, "0").toUpperCase() : null;
}

type Spot = { path: number[]; off: number; story: unknown };

/**
 * What is chosen in a document where it is one object and nothing else — "picture", or another of the engine's
 * kinds (a chart, a shape) —, null where it isn't: the place of one the engine lists, and no longer than it.
 * (The engine's own ribbon, folded, stays on its Home tab, whatever is chosen.)
 */
export async function objectChosen(control: Control, { anchor, focus }: { anchor: Spot; focus: Spot }): Promise<string | null> {
  const path = JSON.stringify([anchor.path, anchor.story]);
  if (path !== JSON.stringify([focus.path, focus.story]) || Math.abs(anchor.off - focus.off) !== objectLength) return null;
  const objects = (await control.execute("arrange.selectionPane").catch(() => null)) as { kind: string; pos: Spot }[] | null;
  const from = Math.min(anchor.off, focus.off);
  return objects?.find(({ pos }) => pos.off === from && JSON.stringify([pos.path, pos.story]) === path)?.kind ?? null;
}
/** The bytes of the one character that stands for an object in its paragraph. */
const objectLength = 3;

async function inWord(control: Control): Promise<Here> {
  const at = (await control.execute("document.selection")) as { anchor: Spot; focus: Spot; format: Shown };
  const view = (await control.execute("view.state")) as Shown;
  const { trackChanges } = (await control.execute("file.info")) as Shown;
  const { focus, format } = at;
  const paragraph = (await control.execute("document.paragraph", { path: focus.path }).catch(() => null)) as { resolved?: Shown } | null;
  const { resolved = {} } = paragraph ?? {};
  const object = await objectChosen(control, at);
  const seen = (await control.uiInspect().catch(() => null)) as { ui?: { tab?: string }; focused?: boolean } | null;
  const numbering = resolved.numbering as { level?: number; num?: number } | null | undefined;
  const table = focus.path.length > 1;
  return {
    ...(await listAndCell(control, at, numbering, table)),
    bold: Boolean(format.bold), italic: Boolean(format.italic), underline: Boolean(format.underline), strike: Boolean(format.strike),
    superscript: Boolean(format.superscript), subscript: Boolean(format.subscript), smallCaps: Boolean(format.smallCaps),
    font: text(format.fontEastAsia) ?? text(format.font), size: format.size as number, style: text(format.style), align: text(resolved.align),
    bullets: Boolean(numbering), picked: true, nothing: JSON.stringify(at.anchor) === JSON.stringify(focus), table,
    // In an equation the engine's ribbon is on its Equation tab — asked without a command that fails, which its status bar would say.
    equation: seen?.ui?.tab === "Equation", boxed: seen?.focused === false,
    object: object !== null, picture: object === "picture",
    block: (focus as Spot & { story?: unknown }).story === "body" ? focus.path[0] : undefined,
    colours: { text: colourOf(format.color) ?? "000000", fill: colourOf(format.highlight) ?? colourOf(format.shading) },
    view: { ...view, trackChanges },
  };
}

/**
 * In a document's list, its level and whether that level is numbered; in a table, whether the cell is merged and
 * whether more than one cell is chosen (Format › Table's Merge and Unmerge cells, as the original greys them).
 */
async function listAndCell(control: Control, { anchor, focus }: { anchor: Spot; focus: Spot }, numbering: { level?: number; num?: number } | null | undefined, table: boolean): Promise<Partial<Here>> {
  const found: Partial<Here> = {};
  if (numbering) {
    const level = numbering.level ?? 0;
    const list = (await control.execute("list.get", { num: numbering.num }).catch(() => null)) as { levels?: { format?: string }[] } | null;
    found.list = { level, numbered: Boolean(list?.levels?.[level]?.format) && list?.levels?.[level]?.format !== "bullet" };
  }
  if (table) {
    const cellOf = (spot: Spot) => JSON.stringify([spot.story, spot.path.slice(0, -1)]);
    found.cells = anchor.path.length > 1 && cellOf(anchor) !== cellOf(focus);
    const { cell } = ((await control.execute("table.properties", {}).catch(() => null)) ?? {}) as { cell?: { span?: number; vmerge?: string } };
    found.merged = (cell?.span ?? 1) > 1 || (cell?.vmerge ?? "none") !== "none";
  }
  return found;
}

async function inSheets(control: Control): Promise<Here> {
  const { style } = (await control.execute("cell.get")) as { style: { align: Shown; font: Shown; num_fmt: string; fill?: { fg?: unknown; pattern?: string } } };
  const { sheets, activeSheet, selection, activeCell } = (await control.execute("document.inspect")) as {
    sheets: { zoom: number; name: string; visibility?: string; autofilter?: string | null }[]; activeSheet: number; selection?: string; activeCell?: string;
  };
  const { editor } = ((await control.uiInspect().catch(() => null)) ?? {}) as { editor?: unknown };
  // The workbook's functions, read once, for Insert › Function's categories.
  if (!functionsKnown()) knowFunctions(((await control.execute("formulas.functions", {}).catch(() => null)) ?? []) as { name: string; category: string }[]);
  // What is chosen sums to, counts and the rest, which the sheet tabs' row shows (StageFoot.tsx).
  const stats = await control.execute("selection.stats").catch(() => null);
  const { align, font } = style;
  return {
    bold: Boolean(font.bold), italic: Boolean(font.italic), underline: font.underline !== "None", strike: Boolean(font.strike),
    font: text(font.name), size: font.size as number, style: style.num_fmt, align: text(align.h), valign: text(align.v), wrap: Boolean(align.wrap),
    picked: true, nothing: false, boxed: Boolean(editor),
    // The sheet shown by its name, and whether it shows its gridlines, headings and formulas (sheetShows.ts); the cell the
    // person is at, and whether the sheet has a filter (sheetPlaces.ts).
    view: { zoom: sheets[activeSheet]?.zoom, stats, oneCell: !/[:,]/u.test(selection ?? ""), selection, sheet: sheets[activeSheet]?.name,
      ...sheetShows(sheets[activeSheet]?.name ?? ""), activeCell, filtered: Boolean(sheets[activeSheet]?.autofilter) },
    colours: { text: colourOf(font.color) ?? "000000", fill: style.fill?.pattern === "Solid" ? colourOf(style.fill.fg) : "FFFFFF" },
    hiddenSheets: sheets.flatMap(({ name, visibility }, index) => (visibility === "Hidden" ? [{ index, name }] : [])),
  };
}

/** Whether the hidden field an engine types through has the keys and stands beside its page (in its points), over a box of a pane's. */
function typesBeside(page: [left: number, top: number, width: number, height: number] | null | undefined): boolean {
  const field = document.activeElement;
  const canvas = document.querySelector(".office-stage canvas:not([hidden])")?.getBoundingClientRect();
  if (!page || !canvas || !(field instanceof HTMLInputElement) || !field.matches(".office-stage > input")) return false;
  const [x, y] = [field.getBoundingClientRect().x - canvas.x, field.getBoundingClientRect().y - canvas.y];
  return x < page[0] || x > page[0] + page[2] || y < page[1] || y > page[1] + page[3];
}

/** The last press on the engine's page, on its canvas, till it is read, and the slides chosen in the list that a press on the slide left behind. */
type Press = { at: { x: number; y: number } | null; left: string };

/**
 * Whether slides are chosen in the list down the side: the engine goes on saying so once the person has pressed on
 * the slide itself, where nothing is chosen then, as the original's.
 */
function slidesChosen(slides: number[] | undefined, page: [number, number, number, number] | null | undefined, press: Press): boolean {
  const chosen = JSON.stringify(slides ?? []);
  if (press.at) {
    const { x, y } = press.at;
    press.left = page && x >= page[0] && x <= page[0] + page[2] && y >= page[1] && y <= page[1] + page[3] ? chosen : "";
    press.at = null;
  }
  return Boolean(slides?.length) && chosen !== press.left;
}

/**
 * In the theme builder, what is being edited: the theme, or one of its layouts by its name and its place (which the
 * engine renames it by), and how many of the slides it is used by.
 */
function themeBuilt(theme: unknown, layouts: { name: string }[], slides: { layout?: string }[], target: { kind?: string; layout?: number; master?: number } = {}) {
  const layout = target.kind === "layout" ? layouts[target.layout ?? -1]?.name ?? "" : null;
  const used = layout === null ? slides.length : slides.filter((slide) => slide.layout === layout).length;
  return { theme: text(theme) ?? "", layout, at: { master: target.master ?? 0, layout: target.layout ?? 0 }, used, all: slides.length };
}
export type Built = ReturnType<typeof themeBuilt>;

async function inSlides(control: Control, press: Press): Promise<Here> {
  const format = (await control.execute("format.state")) as Shown;
  const { selection, layouts, theme, slides = [] } = (await control.execute("document.inspect")) as {
    selection: { shapes: number[]; slides?: number[]; text: { anchor?: unknown; caret?: unknown; notes?: boolean } | null; target?: { kind?: string; layout?: number; master?: number } };
    layouts: { name: string }[];
    theme?: unknown;
    slides?: { layout?: string }[];
  };
  const master = (selection.target?.kind ?? "slides") !== "slides";
  const seen = (await control.uiInspect()) as { ui: Shown; canvasScale?: number; canvasRect?: [number, number, number, number] | null; dialog?: unknown };
  // Snapping to the grid is a grid option, not a setting of the screen's: asked for with one given as it is, which
  // answers them all and changes nothing (asked with none, the engine opens its Grid Options window).
  const grid = (await control.execute("view.gridOptions", { smartGuides: Boolean(seen.ui.smartGuides) }).catch(() => null)) as { snap?: boolean } | null;
  return {
    bold: Boolean(format.bold), italic: Boolean(format.italic), underline: Boolean(format.underline), strike: Boolean(format.strike),
    superscript: Boolean(format.superscript), subscript: Boolean(format.subscript), bullets: Boolean(format.bullets), numbering: Boolean(format.numbering),
    font: text(format.font), size: format.size as number | null, align: text(format.align),
    layouts: [...new Set(layouts.map(({ name }) => name))],
    picked: selection.shapes.length > 0 || Boolean(selection.text),
    boxed: Boolean(seen.dialog) || (!selection.text?.notes && typesBeside(seen.canvasRect)),
    // Slides chosen in the list down the side are something chosen too.
    nothing: selection.text ? JSON.stringify(selection.text.anchor) === JSON.stringify(selection.text.caret) : !selection.shapes.length && !slidesChosen(selection.slides, seen.canvasRect, press),
    // A slide master or layout being edited (the theme builder), where the slides' list down the side is the masters'.
    // Its zoom as drawn; fitted to the window where the engine has none of its own (`fit`, as a document's says it).
    view: {
      ...seen.ui, zoom: seen.canvasScale, fit: seen.ui.zoom == null ? "window" : "", snap: grid?.snap, master,
      // The slide shown and the last one's place, for Slide › Move slide.
      slideAt: (selection as { slide?: number }).slide ?? 0, slideCount: Math.max(0, slides.length - 1),
      ...(master ? { built: themeBuilt(theme, layouts, slides, selection.target) } : {}),
    },
  };
}

const reads: Record<Kind, (control: Control, press: Press) => Promise<Here>> = { docx: inWord, xlsx: inSheets, pptx: inSlides };

/** How long after a key or a press the engine has taken it. */
const settles = 120;

/** The keys that change what is chosen or written, which `unread` counts; not those a slide's guard weighs (clipboardKeys.ts), nor a modifier alone. */
const weighed = new Set(["Enter", "Delete", "Backspace", "Shift", "Control", "Alt", "Meta", "CapsLock"]);

/**
 * Tells `shown` where the person is now and after each key or press, until the answer's stop; `again` looks at once;
 * `unread` says whether the person has pressed a key on the page since what `shown` was told was read: typed on, or
 * chosen another shape by Tab, faster than it settles, which leaves the last reading behind.
 */
export function watchHere(control: Control, kind: Kind, shown: (here: Here) => void): { again: () => void; stop: () => void; unread: () => boolean } {
  let timer = 0;
  let looking = false;
  let stopped = false;
  let composing = false;
  let keys = 0;
  let read = 0;
  const press: Press = { at: null, left: "" };
  const pressed = (event: PointerEvent) => {
    if (event.target instanceof HTMLCanvasElement) press.at = { x: event.offsetX, y: event.offsetY };
  };
  const keyed = (event: KeyboardEvent) => {
    if (!weighed.has(event.key) && event.target instanceof Element && event.target.matches(".office-stage canvas, .office-stage > input")) keys += 1;
  };
  const look = async () => {
    if (looking || stopped || composing) return;
    looking = true;
    const asked = keys;
    const here = await reads[kind](control, press).catch(() => null);
    looking = false;
    if (here && !stopped) (shown(here), (read = asked));
  };
  const soon = (event?: Event) => {
    if (event) composing = event.type === "compositionupdate" || event.type === "compositionstart";
    window.clearTimeout(timer);
    timer = window.setTimeout(() => void look(), settles);
  };
  const kinds = ["keyup", "pointerup", "compositionstart", "compositionend"];
  for (const one of kinds) window.addEventListener(one, soon, true);
  window.addEventListener("pointerdown", pressed, true);
  window.addEventListener("keydown", keyed, true);
  // A window made wider or narrower draws the file anew, at another zoom where it is fitted to it.
  const resized = () => soon();
  window.addEventListener("resize", resized);
  soon();
  return {
    again: () => soon(),
    unread: () => keys !== read,
    stop: () => {
      stopped = true;
      window.clearTimeout(timer);
      for (const one of kinds) window.removeEventListener(one, soon, true);
      window.removeEventListener("pointerdown", pressed, true);
      window.removeEventListener("keydown", keyed, true);
      window.removeEventListener("resize", resized);
    },
  };
}

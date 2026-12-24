// What the menus and the toolbar show of where the person is: the engine is
// asked how the text, cell or shape they are at is written, each time they
// have typed or pressed something, and what its window shows.
import type { EngineControl, Kind } from "../engine";
import { sheetShows } from "./sheetShows";
import { functionsKnown, knowFunctions } from "./sheetsMore";
import { guardSlides } from "./slideKeys";
import type { Chosen, Here } from "./types";

type Control = { execute: (command: string, params?: object) => Promise<unknown>; uiInspect: () => Promise<unknown> };
type Rect = [left: number, top: number, width: number, height: number];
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

/** Where a paragraph's lines stand on the page. One that reads from the right has its "left" where it starts, at the right, and the other way round. */
function alignOf({ align, bidi }: Shown): string | null | undefined {
  const said = text(align);
  return bidi ? ({ left: "right", right: "left" }[said ?? ""] ?? said) : said;
}

async function inWord(control: Control): Promise<Reading> {
  const seen = (await control.uiInspect().catch(() => null)) as { ui?: { tab?: string }; focused?: boolean } | null;
  const at = (await control.execute("document.selection")) as { anchor: Spot; focus: Spot; format: Shown };
  const object = await objectChosen(control, at);
  const chosen = { nothing: JSON.stringify(at.anchor) === JSON.stringify(at.focus), boxed: seen?.focused === false, picked: true, object: object !== null };
  return { chosen, here: () => wordHere(control, at, chosen, object === "picture", seen?.ui?.tab === "Equation") };
}

async function wordHere(control: Control, at: { anchor: Spot; focus: Spot; format: Shown }, chosen: Chosen, picture: boolean, equation: boolean): Promise<Here> {
  const view = (await control.execute("view.state")) as Shown;
  const { trackChanges } = (await control.execute("file.info")) as Shown;
  const { focus, format } = at;
  const paragraph = (await control.execute("document.paragraph", { path: focus.path }).catch(() => null)) as { resolved?: Shown } | null;
  const { resolved = {} } = paragraph ?? {};
  const numbering = resolved.numbering as { level?: number; num?: number } | null | undefined;
  const table = focus.path.length > 1;
  return {
    ...(await listAndCell(control, at, numbering, table)),
    bold: Boolean(format.bold), italic: Boolean(format.italic), underline: Boolean(format.underline), strike: Boolean(format.strike),
    superscript: Boolean(format.superscript), subscript: Boolean(format.subscript), smallCaps: Boolean(format.smallCaps),
    // The text's one font by its name: the Latin letters', also where the words are Korean, which have another beside it.
    font: text(format.font) ?? text(format.fontEastAsia), size: format.size as number, style: text(format.style), align: alignOf(resolved), rightward: Boolean(resolved.bidi),
    bullets: Boolean(numbering), ...chosen, table,
    // In an equation the engine's ribbon is on its Equation tab — asked without a command that fails, which its status bar would say.
    equation, picture,
    block: (focus as Spot & { story?: unknown }).story === "body" ? focus.path[0] : undefined,
    colours: { text: colourOf(format.color) ?? "000000", fill: colourOf(format.highlight) ?? colourOf(format.shading) },
    view: { ...view, trackChanges },
  };
}

/**
 * In a document's list, its level and whether that level is numbered; in a table, whether the cell is merged and
 * whether more than one cell is chosen (which greys Format › Table's Merge and Unmerge cells).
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

async function inSheets(control: Control): Promise<Reading> {
  const { editor } = ((await control.uiInspect().catch(() => null)) ?? {}) as { editor?: unknown };
  const chosen = { picked: true, nothing: false, boxed: Boolean(editor) };
  return { chosen, here: () => sheetHere(control, chosen) };
}

async function sheetHere(control: Control, chosen: Chosen): Promise<Here> {
  const { style } = (await control.execute("cell.get")) as { style: { align: Shown; font: Shown; num_fmt: string; fill?: { fg?: unknown; pattern?: string } } };
  const { sheets, activeSheet, selection, activeCell } = (await control.execute("document.inspect")) as {
    sheets: { zoom: number; name: string; visibility?: string; autofilter?: string | null }[]; activeSheet: number; selection?: string; activeCell?: string;
  };
  // The workbook's functions, read once, for Insert › Function's categories.
  if (!functionsKnown()) knowFunctions(((await control.execute("formulas.functions", {}).catch(() => null)) ?? []) as { name: string; category: string }[]);
  // What is chosen sums to, counts and the rest, which the sheet tabs' row shows (StageFoot.tsx).
  const stats = await control.execute("selection.stats").catch(() => null);
  const { align, font } = style;
  return {
    bold: Boolean(font.bold), italic: Boolean(font.italic), underline: font.underline !== "None", strike: Boolean(font.strike),
    font: text(font.name), size: font.size as number, style: style.num_fmt, align: text(align.h), valign: text(align.v), wrap: Boolean(align.wrap),
    ...chosen,
    // The sheet shown by its name, and whether it shows its gridlines, headings and formulas (sheetShows.ts); the cell the
    // person is at, and whether the sheet has a filter (sheetPlaces.ts).
    view: { zoom: sheets[activeSheet]?.zoom, stats, oneCell: !/[:,]/u.test(selection ?? ""), selection, sheet: sheets[activeSheet]?.name,
      ...sheetShows(sheets[activeSheet]?.name ?? ""), activeCell, filtered: Boolean(sheets[activeSheet]?.autofilter) },
    colours: { text: colourOf(font.color) ?? "000000", fill: style.fill?.pattern === "Solid" ? colourOf(style.fill.fg) : "FFFFFF" },
    hiddenSheets: sheets.flatMap(({ name, visibility }, index) => (visibility === "Hidden" ? [{ index, name }] : [])),
  };
}

/** Whether the hidden field an engine types through has the keys and stands beside its page (in its points), over a box of a pane's. */
function typesBeside(page: Rect | null | undefined): boolean {
  const field = document.activeElement;
  const canvas = document.querySelector(".office-stage canvas:not([hidden])")?.getBoundingClientRect();
  if (!page || !canvas || !(field instanceof HTMLInputElement) || !field.matches(".office-stage > input")) return false;
  const [x, y] = [field.getBoundingClientRect().x - canvas.x, field.getBoundingClientRect().y - canvas.y];
  return x < page[0] || x > page[0] + page[2] || y < page[1] || y > page[1] + page[3];
}

/**
 * The last press on the engine's page, on its canvas, till it is read; whether the person is in the slides' list down
 * the side; and as last read, the slides there were, by their numbers, and where the slide's own part of the page
 * stands, the list at its left and the notes under it: none in the grid of all the slides, which is a list whole.
 */
type Press = { at: { x: number; y: number } | null; list: boolean; slides: Set<number> | null; page: Rect | null };

const within = (page: Rect | null, at: { x: number; y: number }) => Boolean(page && at.x >= page[0] && at.x <= page[0] + page[2] && at.y >= page[1] && at.y <= page[1] + page[3]);

/**
 * Whether slides are chosen in the list down the side: only with the person in it, by a press there or by a slide made
 * anew, which is chosen in it. The engine goes on saying so once they are on the slide itself — have pressed on it, or
 * have something chosen there (`picked`) —, and says it of each slide it shows them then, by a key or an undo: cut or
 * deleted, it would be the slide that goes. A file opens with the person on its slide.
 */
function slidesChosen(chosen: number[] = [], slides: Set<number>, picked: boolean, at: Press["at"], press: Press): boolean {
  if (at) press.list = !press.page || at.x < press.page[0];
  if (picked) press.list = false;
  else if (press.slides && chosen.some((id) => !press.slides?.has(id))) press.list = true;
  press.slides = slides;
  return press.list && chosen.length > 0;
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

type Deck = {
  selection: { shapes: number[]; slides?: number[]; text: { anchor?: unknown; caret?: unknown; notes?: boolean } | null; target?: { kind?: string; layout?: number; master?: number } };
  layouts: { name: string }[];
  theme?: unknown;
  slides?: { id: number; layout?: string }[];
};

async function inSlides(control: Control, press: Press): Promise<Reading> {
  const { at } = press;
  press.at = null;
  const seen = (await control.uiInspect()) as { ui: Shown; canvasScale?: number; canvasRect?: Rect | null; dialog?: unknown };
  press.page = seen.ui.view === "sorter" ? null : seen.canvasRect ?? null;
  const deck = (await control.execute("document.inspect")) as Deck;
  const { selection, slides = [] } = deck;
  const picked = selection.shapes.length > 0 || Boolean(selection.text);
  const slidesToo = slidesChosen(selection.slides, new Set(slides.map(({ id }) => id)), picked, at, press);
  const chosen = {
    // Slides chosen in the list down the side are something chosen too.
    nothing: selection.text ? JSON.stringify(selection.text.anchor) === JSON.stringify(selection.text.caret) : !selection.shapes.length && !slidesToo,
    boxed: Boolean(seen.dialog) || (!selection.text?.notes && typesBeside(seen.canvasRect)),
    picked, words: Boolean(selection.text),
  };
  return { chosen, here: () => slideHere(control, seen, deck, chosen) };
}

async function slideHere(control: Control, seen: { ui: Shown; canvasScale?: number }, { selection, layouts, theme, slides = [] }: Deck, chosen: Chosen): Promise<Here> {
  const master = (selection.target?.kind ?? "slides") !== "slides";
  const format = (await control.execute("format.state")) as Shown;
  // Snapping to the grid is a grid option, not a setting of the screen's: asked for with one given as it is, which
  // answers them all and changes nothing (asked with none, the engine opens its Grid Options window).
  const grid = (await control.execute("view.gridOptions", { smartGuides: Boolean(seen.ui.smartGuides) }).catch(() => null)) as { snap?: boolean } | null;
  return {
    bold: Boolean(format.bold), italic: Boolean(format.italic), underline: Boolean(format.underline), strike: Boolean(format.strike),
    superscript: Boolean(format.superscript), subscript: Boolean(format.subscript), bullets: Boolean(format.bullets), numbering: Boolean(format.numbering),
    font: text(format.font), size: format.size as number | null, align: text(format.align),
    layouts: [...new Set(layouts.map(({ name }) => name))],
    ...chosen,
    // A slide master or layout being edited (the theme builder), where the slides' list down the side is the masters'.
    // Its zoom as drawn; fitted to the window where the engine has none of its own (`fit`, as a document's says it).
    view: {
      ...seen.ui, zoom: seen.canvasScale, fit: seen.ui.zoom == null ? "window" : "", snap: grid?.snap, master,
      // The slide shown and the last one's place, for Slide › Move slide.
      slideAt: (selection as { slide?: number }).slide ?? 0, layout: slides[(selection as { slide?: number }).slide ?? 0]?.layout, slideCount: Math.max(0, slides.length - 1),
      ...(master ? { built: themeBuilt(theme, layouts, slides, selection.target) } : {}),
    },
  };
}

/** What is chosen, asked first and by itself, and never of the engine's first answer, which may be as of before a key it was just given; and the rest of where the person is, asked after. */
type Reading = { chosen: Chosen; here: () => Promise<Here> };
const reads: Record<Kind, (control: Control, press: Press) => Promise<Reading>> = { docx: inWord, xlsx: inSheets, pptx: inSlides };

/** How long after a key or a press the engine has taken it. */
const settles = 120;

export type Watched = {
  /** Looks again, after what the page did itself. */
  again: () => void;
  stop: () => void;
  /** What is chosen as last read, null where a key or a press came since — but keys typed in a box of the engine's, which stay its. */
  chosen: () => Chosen | null;
  /** The same, asked of the engine where one did, or in any case (`anew`); null where it doesn't say. */
  now: (anew?: boolean) => Promise<Chosen | null>;
};

/**
 * Tells `shown` where the person is now and after each key or press, until the answer's stop. What comes while the
 * engine is being asked is asked about again after: where it draws slowly, its answers take a while.
 */
export function watchHere(control: Control & Pick<EngineControl, "request">, kind: Kind, shown: (here: Here) => void): Watched {
  let timer = 0;
  let looking = false;
  let wanted = false;
  let stopped = false;
  let composing = false;
  // How many keys and presses came, what was chosen as last read, and after how many of them.
  let came = 0;
  let asOf = -1;
  let last: Chosen | null = null;
  const press: Press = { at: null, list: false, slides: null, page: null };
  const chosen = () => (asOf === came || last?.boxed ? last : null);
  const read = async (): Promise<Reading | null> => {
    const asked = came;
    const { at } = press;
    const found = await reads[kind](control, press).catch(() => null);
    // Not answered, the press is still to be read.
    if (!found) press.at ??= at;
    else if (asked === came) ([last, asOf] = [found.chosen, asked], guard?.told(found.chosen));
    return found;
  };
  const now = async (anew = false) => (chosen() && !anew) || stopped || composing ? chosen() : ((await read())?.chosen ?? null);
  // A box of the engine's beside the slide, its notes', has the keys as soon as it is pressed.
  const inBox = () => typesBeside(press.page) && !(press.at && within(press.page, press.at));
  const guard = kind === "pptx" ? guardSlides(now, inBox, control) : null;
  const look = async () => {
    wanted = true;
    if (looking) return;
    looking = true;
    while (wanted && !stopped && !composing) {
      wanted = false;
      const here = await read().then((found) => found?.here()).catch(() => null);
      if (here && !stopped) shown(here);
    }
    looking = false;
  };
  const moved = () => {
    came += 1;
    guard?.moved();
  };
  const soon = (event?: Event) => {
    if (event) composing = event.type === "compositionupdate" || event.type === "compositionstart";
    if (event?.type === "pointerup") moved();
    window.clearTimeout(timer);
    timer = window.setTimeout(() => void look(), settles);
  };
  const pressed = (event: PointerEvent) => {
    if (event.target instanceof HTMLCanvasElement) press.at = { x: event.offsetX, y: event.offsetY };
    if (guard) last = null;
    moved();
    guard?.letGo();
  };
  const keyed = (event: KeyboardEvent) => {
    if (["Shift", "Control", "Alt", "Meta", "CapsLock"].includes(event.key)) return;
    if (!(event.target instanceof Element) || !event.target.matches(".office-stage canvas, .office-stage > input")) return moved();
    if (guard?.keeps(event)) return;
    // The browser's own copying and cutting come of the key after this, of what was chosen as it was pressed.
    if ((event.metaKey || event.ctrlKey) && (/^[cx]$/iu.test(event.key) || event.code === "KeyC" || event.code === "KeyX")) return void window.setTimeout(moved);
    came += 1;
    if (guard && (event.key === "Enter" || event.key === "Escape")) last = null;
    guard?.passed(event, press.list);
  };
  const wrote = ({ target }: Event) => {
    if (target instanceof Element && target.matches(".office-stage > input")) guard?.wrote();
  };
  const kinds = ["keyup", "pointerup", "compositionstart", "compositionend"];
  for (const one of kinds) window.addEventListener(one, soon, true);
  window.addEventListener("pointerdown", pressed, true);
  window.addEventListener("keydown", keyed, true);
  window.addEventListener("input", wrote, true);
  // A window made wider or narrower draws the file anew, at another zoom where it is fitted to it.
  const resized = () => soon();
  window.addEventListener("resize", resized);
  soon();
  return {
    again: () => (moved(), soon()),
    chosen,
    now,
    stop: () => {
      stopped = true;
      window.clearTimeout(timer);
      for (const one of kinds) window.removeEventListener(one, soon, true);
      window.removeEventListener("pointerdown", pressed, true);
      window.removeEventListener("keydown", keyed, true);
      window.removeEventListener("input", wrote, true);
      window.removeEventListener("resize", resized);
    },
  };
}

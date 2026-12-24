// Where in an engine's document the right button was pressed, and what is chosen there for the menu to act
// on: pressed in what is chosen, that stays; elsewhere the caret, the cell, the row or column, the shape
// or the slide under the pointer is chosen first. Each engine draws a menu of its own on a right press;
// none shows here (ContextMenu.tsx keeps the press from the word processor and the presentations, and the
// spreadsheet's closes before it has come up).
import type { Kind } from "../../engine";
import { aside } from "../../engineCalls";
import { objectChosen } from "../here";
import { onMac } from "../keys";

export type Control = {
  execute: (command: string, params?: object) => Promise<unknown>;
  uiInspect: () => Promise<unknown>;
  request: (method: string, params?: object) => Promise<unknown>;
};
/** A press on an engine's canvas, in the page's points. */
export type Press = { canvas: HTMLCanvasElement; x: number; y: number; pointer: number; time: number };

/** A link in a document: where it leads, and the words it is on. */
export type Linked = { address: string; words?: { anchor: object; focus: object } };
export type Place =
  /** The cells chosen, by number from 1; `whole` where rows or columns are chosen from end to end. */
  | { in: "cells"; rows: [number, number]; columns: [number, number]; whole: "rows" | "columns" | "sheet" | null; linked: Linked | null }
  | { in: "tab"; sheet: number; name: string; shown: number[]; at: Press }
  | { in: "words"; chosen: boolean; link: Linked | null; suggestions: string[]; table: { rows: number; columns: number } | null; unlisted: boolean }
  | { in: "object"; picture: boolean; chart?: boolean }
  | { in: "slide"; slide: number; hidden: boolean }
  | { in: "strip"; slide: number; hidden: boolean }
  /** `what` the one object chosen is, where it is no shape, and the address a text's caret is in. */
  | { in: "shape"; writing: boolean; chosen: boolean; several: boolean; group: boolean; what: What; link: string | null };

const frames = async (n: number) => {
  for (let left = n; left > 0; left--) await new Promise((next) => requestAnimationFrame(next));
};

/** Presses a key for the person on what an engine reads keys from: its own hidden field, else its canvas. */
function keyFor(canvas: HTMLCanvasElement, key: KeyboardEventInit) {
  const reads = canvas.parentElement?.querySelector<HTMLInputElement>(":scope > input") ?? canvas;
  for (const type of ["keydown", "keyup"]) reads.dispatchEvent(new KeyboardEvent(type, { ...key, bubbles: true, cancelable: true }));
}

/**
 * The left button pressed and let go for the person. Not a click unless asked for: moved a little and back
 * first, so it opens no link and ticks no box, and what is under it is only chosen.
 */
async function pressLeft({ canvas, x, y, pointer }: Press, click = false) {
  const send = (type: string, at: number, button: number, buttons: number) =>
    canvas.dispatchEvent(new PointerEvent(type, { pointerId: pointer, pointerType: "mouse", isPrimary: true, clientX: at, clientY: y, button, buttons, bubbles: true, cancelable: true }));
  // The person's own pointer, elsewhere by now or moving, would make a drag of it.
  const theirs = (event: PointerEvent) => event.isTrusted && event.stopImmediatePropagation();
  window.addEventListener("pointermove", theirs, true);
  try {
    send("pointermove", x, -1, 0);
    send("pointerdown", x, 0, 1);
    await frames(1);
    if (!click) {
      for (const at of [x + 9, x]) {
        send("pointermove", at, -1, 1);
        await frames(1);
      }
    }
    send("pointerup", x, 0, 0);
    await frames(1);
  } finally {
    window.removeEventListener("pointermove", theirs, true);
  }
}

/** How long after one press another at the same place is counted with it, by the engines. */
const countedFor = 350;

/**
 * Presses a tab twice in a row for the person, once the menu it was picked in has gone, the keys are the
 * engine's again, and the press that opened the menu is no longer counted with them.
 */
export async function pressTwice(press: Press) {
  await frames(2);
  await new Promise((next) => setTimeout(next, countedFor - (performance.now() - press.time)));
  await pressLeft(press, true);
  await pressLeft(press, true);
  // All of the name is chosen, to be written over.
  await frames(2);
  keyFor(press.canvas, { key: "a", code: "KeyA", keyCode: 65, metaKey: onMac, ctrlKey: !onMac });
}

type Rect = [left: number, top: number, width: number, height: number];
const holds = ([left, top, width, height]: Rect, x: number, y: number) => x >= left && x <= left + width && y >= top && y <= top + height;
/** The press in the engine's own points. */
function inEngine({ canvas, x, y }: Press, window: [number, number]) {
  const { left, top, width } = canvas.getBoundingClientRect();
  const scale = width / window[0];
  return { x: (x - left) / scale, y: (y - top) / scale };
}

const numberOf = (letters: string) => [...letters].reduce((sum, letter) => sum * 26 + letter.charCodeAt(0) - 64, 0);
export function lettersOf(column: number): string {
  let letters = "";
  for (let n = column; n > 0; n = Math.floor((n - 1) / 26)) letters = String.fromCharCode(65 + ((n - 1) % 26)) + letters;
  return letters;
}

/** A workbook's "B3:C7", "2:6" or "B:C", its first range. */
function cellsOf(selection: string): Pick<Extract<Place, { in: "cells" }>, "rows" | "columns" | "whole"> {
  const [from, to = from] = (selection.split(",")[0] ?? "").replace(/\$|^.*!/gu, "").split(":");
  const part = (ref: string) => /^([A-Z]*)(\d*)$/u.exec(ref) ?? ["", "", ""];
  const [, c0, r0] = part(from);
  const [, c1, r1] = part(to);
  const rows: [number, number] = [Number(r0) || 1, Number(r1) || 1048576];
  const columns: [number, number] = [c0 ? numberOf(c0) : 1, c1 ? numberOf(c1) : 16384];
  const everyRow = !r0 || (rows[0] === 1 && rows[1] === 1048576);
  const everyColumn = !c0 || (columns[0] === 1 && columns[1] === 16384);
  return { rows, columns, whole: everyRow && everyColumn ? "sheet" : everyRow ? "columns" : everyColumn ? "rows" : null };
}

type Sheets = { selection: string; activeSheet: number; sheets: { name: string; visibility?: string }[] };
/** Where the tabs start, how wide each is at least, and how high their row is: the spreadsheet's own measures. */
const tabs = { from: 88, least: 72, around: 32, high: 32 };

/** Whether the press is on one of the sheets' tabs, rather than on what is beside them. */
function onTabs(x: number, sheets: Sheets["sheets"]): boolean {
  const pen = document.createElement("canvas").getContext("2d");
  if (!pen) return false;
  pen.font = "bold 13px system-ui, sans-serif";
  const wide = sheets.filter((sheet) => sheet.visibility !== "Hidden").reduce((sum, { name }) => sum + Math.max(tabs.least, pen.measureText(name).width + tabs.around), 0);
  return x >= tabs.from && x <= tabs.from + wide;
}

/** In a workbook the engine took the press itself: it chose what is under it, and its own menu is put away. */
async function inSheets(control: Control, press: Press): Promise<Place | null> {
  type Seen = { window: [number, number]; grid: Rect | null; editor: unknown; dialog: unknown; selectedObject: { id: number; kind?: string } | null };
  const seen = (await control.uiInspect()) as Seen;
  // A cell being typed in keeps what is typed: Escape would take it back.
  if (seen.editor || seen.dialog || !seen.grid) return null;
  keyFor(press.canvas, { key: "Escape", code: "Escape", keyCode: 27 });
  await frames(1);
  const { x, y } = inEngine(press, seen.window);
  const [{ selection, activeSheet, sheets }, { hyperlink }] = (await Promise.all([control.execute("document.inspect"), control.execute("cell.get")])) as [Sheets, { hyperlink?: { target?: string } | string | null }];
  const foot = seen.grid[1] + seen.grid[3];
  if (y > foot) {
    if (y > foot + tabs.high || !onTabs(x, sheets)) return null;
    return { in: "tab", sheet: activeSheet, name: sheets[activeSheet]?.name ?? "", at: press, shown: sheets.flatMap((sheet, n) => (sheet.visibility === "Hidden" ? [] : [n])) };
  }
  if (seen.selectedObject) {
    await control.request("ui.object.select", { id: seen.selectedObject.id, kind: seen.selectedObject.kind }).catch(() => undefined);
    return { in: "object", picture: false, chart: seen.selectedObject.kind === "chart" };
  }
  const address = typeof hyperlink === "string" ? hyperlink : hyperlink?.target;
  return { in: "cells", ...cellsOf(selection), linked: address ? { address } : null };
}

type Spot = { path: number[]; off: number; story: unknown };
type Words = { anchor: Spot; focus: Spot };
const sooner = (one: Spot, other: Spot): number => {
  for (let n = 0; n < Math.max(one.path.length, other.path.length); n++) {
    const by = (one.path[n] ?? -1) - (other.path[n] ?? -1);
    if (by) return by;
  }
  return one.off - other.off;
};
/** The cells two places of one table are in, as from the first row and column to the last; null outside one. */
function cellsBetween({ anchor, focus }: Words): { rows: [number, number]; columns: [number, number] } | null {
  if (anchor.path.length < 4 || focus.path.length < 4 || anchor.path[0] !== focus.path[0]) return null;
  const [rows, columns] = [1, 2].map((n) => [anchor.path[n], focus.path[n]].sort((one, other) => one - other) as [number, number]);
  return { rows, columns };
}

/** Whether a place in the document is in what is chosen: between its ends, or in one of the cells chosen. */
function chosenHolds(words: Words, at: Spot): boolean {
  if (JSON.stringify(at.story) !== JSON.stringify(words.anchor.story)) return false;
  const cells = cellsBetween(words);
  if (cells && (cells.rows[0] !== cells.rows[1] || cells.columns[0] !== cells.columns[1])) {
    const [table, row, column] = at.path;
    return table === words.anchor.path[0] && row >= cells.rows[0] && row <= cells.rows[1] && column >= cells.columns[0] && column <= cells.columns[1];
  }
  const [first, last] = [words.anchor, words.focus].sort(sooner);
  return sooner(first, at) <= 0 && sooner(at, last) <= 0;
}

async function inWords(control: Control, press: Press): Promise<Place | "engine" | null> {
  type Seen = { window: [number, number]; canvasRect: Rect | null; pages: Rect[]; caret: { x: number; y: number } | null; ui?: { tab?: string } };
  const [seen, was] = (await Promise.all([control.uiInspect(), control.execute("document.selection")])) as [Seen, Words];
  const { x, y } = inEngine(press, seen.window);
  const on = seen.pages.findIndex((page) => holds(page, x, y));
  if (seen.canvasRect && !holds(seen.canvasRect, x, y)) return "engine";
  if (on < 0) return null;
  const chosen = sooner(was.anchor, was.focus) !== 0;
  let kept = false;
  // The pages on the screen are told without their numbers: counted from the caret's, which is told with it.
  const caretOn = chosen && seen.caret ? seen.pages.findIndex((page) => holds(page, seen.caret!.x, seen.caret!.y)) : -1;
  if (caretOn >= 0) {
    const layout = (await control.execute("document.layout")) as { caret: { page: number }; pages: { w: number }[] };
    const page = layout.caret.page + on - caretOn;
    const [left, top, width] = seen.pages[on];
    const points = (layout.pages[page]?.w ?? 0) / width;
    // Where the press is, read with the caret put there and back in a frame.
    const [pressed] = await aside(control, [[["caret.set", { page, x: (x - left) * points, y: (y - top) * points }]]]);
    kept = chosenHolds(was, ((pressed?.[0] ?? was) as Words).focus);
  }
  if (!kept) await pressLeft(press);
  return wordsNow(control);
}

type Styles = { id: string; name?: string; basedOn?: string | null }[];
/** Whether a paragraph is a heading, or the Title, by its style and is kept out of the outline by a level of its own. */
async function leftOut(control: Control, props: { style?: string; outlineLevel?: number } | undefined): Promise<boolean> {
  if (props?.outlineLevel !== 9 || !props.style) return false;
  const listed = (await control.execute("styles.list").catch(() => [])) as Styles | { styles?: Styles };
  const styles = new Map((Array.isArray(listed) ? listed : listed.styles ?? []).map((style) => [style.id, style]));
  const seen = new Set<string>();
  for (let id: string | null | undefined = props.style; id && !seen.has(id); id = styles.get(id)?.basedOn) {
    if (/^(?:heading [1-9]|title)$/iu.test(styles.get(id)?.name ?? "")) return true;
    seen.add(id);
  }
  return false;
}

/** What is chosen in a document now. */
export async function wordsNow(control: Control): Promise<Place> {
  const [now, found] = (await Promise.all([control.execute("document.selection"), control.execute("review.suggestions").catch(() => null)])) as [Words, { suggestions?: string[] } | null];
  const object = await objectChosen(control, now);
  if (object) return { in: "object", picture: object === "picture" };
  const { path, off } = now.focus;
  type Said = { props?: { style?: string; outlineLevel?: number }; runs?: { len: number; props?: { link?: string } }[] };
  const { paragraph } = ((await control.execute("document.paragraph", { path, story: now.focus.story }).catch(() => null)) ?? {}) as { paragraph?: Said };
  let end = 0;
  const run = paragraph?.runs?.find(({ len, props }) => (end += len) > off || (end === off && props?.link));
  const address = run?.props?.link;
  const spot = (at: number) => ({ path, off: at, story: now.focus.story });
  const cells = cellsBetween(now);
  return {
    in: "words", chosen: sooner(now.anchor, now.focus) !== 0, suggestions: (found?.suggestions ?? []).slice(0, 5),
    link: run && address ? { address, words: { anchor: spot(end - run.len), focus: spot(end) } } : null,
    table: cells && { rows: cells.rows[1] - cells.rows[0] + 1, columns: cells.columns[1] - cells.columns[0] + 1 },
    unlisted: !cells && path.length === 1 && (await leftOut(control, paragraph?.props)),
  };
}

type Deck = { selection: { shapes: number[]; text: { notes?: boolean; anchor?: unknown; caret?: unknown } | null; slide: number; slides: number[] }; slides: { id: number; hidden: boolean }[] };

let turns = 0;
/**
 * Where a slide in the list is pressed for the right button's press on it: in the same slide, to one side and then
 * another of where that was. Pressed there, right after the person's own press or one before it, it is the engine's
 * double press, which starts the slideshow.
 */
function besideLast(x: number, end: number): number {
  const spots = [40, -40, 80, -80].map((by) => x + by).filter((at) => at >= 30 && at <= end - 20);
  return spots[turns++ % spots.length] ?? x;
}

async function inSlides(control: Control, press: Press): Promise<Place | "engine" | null> {
  type Seen = { window: [number, number]; canvasRect: Rect | null; slideRect: Rect | null; canvasScale: number };
  const seen = (await control.uiInspect()) as Seen;
  const { x, y } = inEngine(press, seen.window);
  const { canvasRect, slideRect } = seen;
  if (!canvasRect || !slideRect) return null;
  if (x < canvasRect[0]) {
    // The slides down the side: the one pressed is chosen, and the others chosen with it stay.
    const { selection: was } = (await control.execute("document.inspect")) as Deck;
    const { left, width } = press.canvas.getBoundingClientRect();
    await pressLeft({ ...press, x: left + (besideLast(x, canvasRect[0]) * width) / seen.window[0] }, true);
    const { selection, slides } = (await control.execute("document.inspect")) as Deck;
    if (was.slides.length > 1 && was.slides.includes(slides[selection.slide]?.id ?? -1)) await control.execute("slide.selectSlides", { ids: was.slides }).catch(() => undefined);
    return { in: "strip", slide: selection.slide, hidden: Boolean(slides[selection.slide]?.hidden) };
  }
  if (!holds(canvasRect, x, y)) return "engine";
  const on = { x: (x - slideRect[0]) / seen.canvasScale, y: (y - slideRect[1]) / seen.canvasScale };
  const { result } = ((await control.request("ui.pointer", { events: [{ kind: "contextclick", ...on }] })) ?? {}) as { result?: { hit?: { kind?: string } } };
  // A shape's points being edited: the menu of a point is the engine's own.
  if (/vertex|segment/iu.test(result?.hit?.kind ?? "")) return "engine";
  return slideNow(control);
}

/** What is chosen on a slide now. */
export async function slideNow(control: Control): Promise<Place> {
  const { selection, slides } = (await control.execute("document.inspect")) as Deck;
  if (!selection.shapes.length && !selection.text) return { in: "slide", slide: selection.slide, hidden: Boolean(slides[selection.slide]?.hidden) };
  const { text, shapes } = selection;
  const chosen = Boolean(text && JSON.stringify(text.anchor) !== JSON.stringify(text.caret));
  // Whether one is a group is the object's to say: the engine has Ungroup for whatever is chosen.
  const all = await Promise.all(shapes.map((id) => shapeNow(control, id, text)));
  const { what, link } = all.length === 1 ? all[0] : { what: null, link: null };
  return { in: "shape", writing: Boolean(text), chosen, several: shapes.length > 1, group: !text && all.some((one) => one.what === "group"), what, link };
}

const whats = ["picture", "table", "chart", "group"] as const;
type What = (typeof whats)[number] | null;
type Shape = { kind?: { type?: string }; text?: { paragraphs?: { runs?: { text?: string; props?: { link?: { action?: { url?: string } } | null } }[] }[] } | null };
/** What an object on a slide is, and the address its text leads to where the caret is. */
async function shapeNow(control: Control, id: number, text: Deck["selection"]["text"]): Promise<{ what: What; link: string | null }> {
  const { shape = {} } = ((await control.execute("shape.inspect", { id }).catch(() => null)) ?? {}) as { shape?: Shape };
  const type = shape.kind?.type;
  const what = whats.find((one) => one === type) ?? null;
  if (!text || what || text.notes || !Array.isArray(text.caret)) return { what, link: null };
  const [paragraph, caret] = text.caret as [number, number];
  let end = 0;
  const run = shape.text?.paragraphs?.[paragraph]?.runs?.find((one) => (end += [...(one.text ?? "")].length) > caret || (end === caret && one.props?.link));
  return { what, link: run?.props?.link?.action?.url ?? null };
}

/**
 * Chooses what is under the press, and tells what is chosen then; null where there is no menu, or the engine is
 * asking something; "engine" where the menu is the engine's own: beside the document, in its panes.
 */
export const placeAt: Record<Kind, (control: Control, press: Press) => Promise<Place | "engine" | null>> = { docx: inWords, xlsx: inSheets, pptx: inSlides };

/** What is chosen now, for the menu opened by its keys. */
export async function placeNow(kind: Kind, control: Control): Promise<Place | null> {
  if (kind === "docx") return wordsNow(control);
  if (kind === "pptx") return slideNow(control);
  const { selection } = (await control.execute("document.inspect")) as Sheets;
  return { in: "cells", ...cellsOf(selection), linked: null };
}

// Where a document's page stands: in the middle of the room it is shown in, or,
// where it would come under the sidebar down the left, past the sidebar, a
// gutter and a little room (`apart`, at the page's zoom) — the window then
// scrolls sideways as far as the page's end and that little room again. Fit
// makes the page as wide as the room beside the sidebar leaves it, never under
// half its size. A page read (ReadingDoc.tsx) and a version read
// (VersionHistory.tsx) are placed here; an editor's page is its engine's, which
// centres it between its ruler and the canvas's end or puts it a gap past its
// ruler, and the outline moves the canvas till the page clears it by the same
// rule (menus/useEditorOutline.tsx), so a page drawn before the editor comes
// stands where the editor will draw it (firstLook.ts).
import { foldedWidth, outlineWidth } from "./OutlinePane";

/** The least room left between the sidebar's gutter and the page, and after the page's end: at the page's zoom. */
export const apart = 5;
/** The column down the left of a page read, where an editor's vertical ruler stands. */
const readGutter = 16;
/** What Fit leaves past the page and its room at the end. */
const fitEnd = 10;
/** The least Fit makes a page: half its size, the least the zoom offers. */
const leastFit = 0.5;

/** The width the sidebar takes beside the page: open, or folded to its round button's column. */
export const sideOf = (shown: boolean) => (shown ? outlineWidth : foldedWidth);

/** A page read: its zoom, where it starts in its room, and where what can be scrolled to ends. */
export type Placed = { zoom: number; left: number; end: number };

/**
 * A page `page` wide at 100% read at a size picked or Fit, in a room `room` wide with a sidebar `side` wide down its left;
 * `beside` the room the page keeps past it for comments beside it, the page then standing in the middle of the rest.
 */
export function placeRead(room: number, page: number, side: number, zoom: number | "fit", beside = 0): Placed {
  const clear = side + readGutter;
  const scale = zoom === "fit" ? Math.max(leastFit, (room - clear - fitEnd) / (page + 2 * apart)) : zoom / 100;
  const left = Math.max((room - page * scale - beside) / 2, clear + apart * scale);
  return { zoom: scale, left, end: left + (page + apart) * scale };
}

/** The width WordCraft draws its rulers at, down the left and over the page, beside which the outline stands. */
export const engineRuler = 18;
/** The room WordCraft leaves past its ruler before a page too wide to be centred, which it scrolls sideways. */
export const engineGap = 18;
/** The column WordCraft keeps beside a page for the comments it shows there: 216 points, at 100% and smaller. */
export const commentsColumn = 288;

/**
 * Where the middle has a page start: alone, or together with the column of comments beside it, `beside` wide — or as wide
 * as leaves a second page no room beside it, where the page is less than half of the room with it (pageRow.ts).
 */
const centredAt = (room: number, page: number, ruler: number, beside: number) =>
  (ruler + room - page - (beside && Math.max(beside, room / 2 - page))) / 2;

/**
 * Where WordCraft draws a page `page` wide at 100% in a stage `room` wide, its ruler `ruler` wide (0 where it is hidden),
 * once the outline `side` wide beside it has moved it clear. `beside` the column of the comments it shows past the page.
 */
export function placeEdited(room: number, page: number, ruler: number, side: number, beside = 0): number {
  const centred = centredAt(room, page, ruler, beside);
  return Math.max(centred < ruler + engineGap ? ruler + engineGap : centred, ruler + side + apart);
}

/** How much further right the canvas starts for a page that, the canvas unmoved, would be centred `centred` from the stage's start. */
function clearOf(centred: number, ruler: number, side: number): number {
  const clear = ruler + side + apart;
  return centred < clear ? Math.max(0, Math.round(Math.min(2 * (clear - centred), clear - ruler - engineGap))) : 0;
}

/**
 * How much further right that has the editor's canvas start. The engine centres the page — and the column of comments
 * beside it, where it keeps one — between its ruler and the canvas's end, or puts it `engineGap` past its ruler where they
 * are too wide to be: the canvas moved, a centred page moves half of that, the other all of it — as far as it must and no
 * further.
 */
export function canvasClear(room: number, page: number, ruler: number, side: number, beside = 0): number {
  return clearOf(centredAt(room, page, ruler, beside), ruler, side);
}

/**
 * The same, from where the engine has drawn its page `page` wide: `left` from the start of its canvas `width` wide, in a
 * stage `room` wide. Where it centred the page, what it keeps beside it is what is left over on either side; one it put
 * `engineGap` past its ruler — too wide to be centred, or fitted to the window with its comments beside it — stands as far
 * right as the canvas moves, and moves all of it. A page `fitted` to the canvas's width, and centred alone, takes the same
 * share of it however wide it is.
 */
export function canvasClearDrawn(room: number, drawn: { width: number; left: number; page: number; fitted: boolean }, ruler: number, side: number): number {
  const { width, left, page, fitted } = drawn;
  if (left <= ruler + engineGap + 0.5) return clearOf(-Infinity, ruler, side);
  const beside = Math.max(0, width + ruler - 2 * left - page);
  if (!fitted) return clearOf((ruler + room - page - beside) / 2, ruler, side);
  const share = page / (width - ruler - 2 * engineGap);
  const by = (2 * (ruler + side + apart) - ruler - room + share * (room - ruler - 2 * engineGap)) / (1 + share);
  return Math.max(0, Math.round(Math.min(by, side + apart - engineGap)));
}

/** Has an editor's canvas start `by` further right than its stage, and as much narrower. */
export function startCanvas(canvas: HTMLCanvasElement, by: number): void {
  if (by === (Number.parseFloat(canvas.style.marginLeft) || 0)) return;
  // The page's own side: an engine lays it from the left in every language, the sidebar left of it (outline-pane.css).
  canvas.style.marginLeft = by ? `${by}px` : "";
  canvas.style.width = by ? `calc(100% - ${by}px)` : "";
  canvas.parentElement?.classList.toggle("outline-room", by > 0);
}

// Where a document's page stands, as the original's (Google Docs, measured on
// a Word file it opens): in the middle of the room it is shown in, or, where
// it would come under the sidebar down the left, past the sidebar, a gutter
// and a little room (`apart`, at the page's zoom) — the window then scrolls
// sideways as far as the page's end and that little room again. Fit makes the
// page as wide as the room beside the sidebar leaves it, never under half its
// size. A page read (ReadingDoc.tsx) and a version read (VersionHistory.tsx)
// are placed here; an editor's page is its engine's, which centres it between
// its ruler and the canvas's end or puts it a gap past its ruler, and the
// outline moves the canvas till the page clears it by the same rule
// (menus/useEditorOutline.tsx), so a page drawn before the editor comes
// stands where the editor will draw it (firstLook.ts).
import { foldedWidth, outlineWidth } from "./OutlinePane";

/** The least room the original leaves between the sidebar's gutter and the page, and after the page's end: at the page's zoom. */
export const apart = 5;
/** The column down the left of a page read, where an editor's vertical ruler stands. */
const readGutter = 16;
/** What the original's Fit leaves past the page and its room at the end. */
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

/**
 * Where WordCraft draws a page `page` wide at 100% in a stage `room` wide, its ruler `ruler` wide (0 where it is hidden),
 * once the outline `side` wide beside it has moved it clear.
 */
export function placeEdited(room: number, page: number, ruler: number, side: number): number {
  const centred = (ruler + room) / 2 - page / 2;
  return Math.max(centred < ruler + engineGap ? ruler + engineGap : centred, ruler + side + apart);
}

/**
 * How much further right that has the editor's canvas start. The engine centres the page between its ruler and the canvas's
 * end, or puts it `engineGap` past its ruler where it is too wide to be: the canvas moved, a centred page moves half of that,
 * the other all of it — as far as it must and no further.
 */
export function canvasClear(room: number, page: number, ruler: number, side: number): number {
  const centred = (ruler + room) / 2 - page / 2;
  const clear = ruler + side + apart;
  return centred < clear ? Math.max(0, Math.round(Math.min(2 * (clear - centred), clear - ruler - engineGap))) : 0;
}

/** Has an editor's canvas start `by` further right than its stage, and as much narrower. */
export function startCanvas(canvas: HTMLCanvasElement, by: number): void {
  if (by === (Number.parseFloat(canvas.style.marginInlineStart) || 0)) return;
  canvas.style.marginInlineStart = by ? `${by}px` : "";
  canvas.style.width = by ? `calc(100% - ${by}px)` : "";
  canvas.parentElement?.classList.toggle("outline-room", by > 0);
}

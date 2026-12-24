// While one of an engine's own windows is up, the engine is shown whole (engineWhole.ts), so that a tall window
// isn't cut under the page's bar; its own title bar and folded ribbon above and its status bar below would show
// around the window then, with words of the engine's own (a search, an autosave switch, a person). They are covered
// with the page's head colour, leaving the window itself in view. Each engine says where its open window is
// (`dialogRect`, in its window's points, `window`).
import type { Kind } from "./engine";

/** What an engine's inspection says of its open window. */
export type Seen = { dialogRect?: unknown; window?: unknown };

type Box = { x: number; y: number; w: number; h: number };

const numbers = (value: unknown, count: number): number[] | null =>
  Array.isArray(value) && value.length === count && value.every((n) => typeof n === "number" && Number.isFinite(n)) ? value : null;

/** `band` without what `hole` takes of it: up to four boxes. */
function around(band: Box, hole: Box): Box[] {
  const [x1, x2] = [Math.max(band.x, hole.x), Math.min(band.x + band.w, hole.x + hole.w)];
  const [y1, y2] = [Math.max(band.y, hole.y), Math.min(band.y + band.h, hole.y + hole.h)];
  if (x1 >= x2 || y1 >= y2) return [band];
  return [
    { x: band.x, y: band.y, w: band.w, h: y1 - band.y },
    { x: band.x, y: y2, w: band.w, h: band.y + band.h - y2 },
    { x: band.x, y: y1, w: x1 - band.x, h: y2 - y1 },
    { x: x2, y: y1, w: band.x + band.w - x2, h: y2 - y1 },
  ].filter((box) => box.w > 0 && box.h > 0);
}

/**
 * Covers the engine's bars on `stage` around the window `seen` says is open, or takes the cover away (`null`, or no
 * window to leave in view). Draws again only what changed.
 */
export function coverAround(stage: HTMLElement | null, kind: Kind | null, seen: Seen | null): void {
  const old = stage?.querySelector<HTMLElement>(":scope > .engine-cover");
  const canvas = stage?.querySelector<HTMLCanvasElement>(":scope > canvas");
  const at = numbers(seen?.dialogRect, 4), size = numbers(seen?.window, 2);
  // Not yet shown whole: the next look covers it, at the engine's new size.
  if (!stage || !canvas || canvas.classList.contains("crop") || !kind || !at || !size || !size[0] || !size[1]) {
    old?.remove();
    return;
  }
  const [sx, sy] = [canvas.clientWidth / size[0], canvas.clientHeight / size[1]];
  const { offsetLeft: x, offsetTop: y, clientWidth: w, clientHeight: h } = canvas;
  const hole = { x: x + at[0] * sx, y: y + at[1] * sy, w: at[2] * sx, h: at[3] * sy };
  // How high the engine draws its bars, as the page cuts them away when it shows the engine under its own bar (menubar.css).
  const style = getComputedStyle(stage);
  const [top, end] = ["top", "end"].map((side) => parseFloat(style.getPropertyValue(`--engine-${side}-${kind}`)) || 0);
  const boxes = [{ x, y, w, h: top }, { x, y: y + h - end, w, h: end }].flatMap((band) => around(band, hole));
  const cover = old ?? stage.appendChild(Object.assign(document.createElement("div"), { className: "engine-cover", dir: "ltr" }));
  const key = JSON.stringify(boxes);
  if (cover.dataset.key === key) return;
  cover.dataset.key = key;
  cover.replaceChildren(...boxes.map((box) => {
    const piece = document.createElement("div");
    Object.assign(piece.style, { insetInlineStart: `${box.x}px`, insetBlockStart: `${box.y}px`, inlineSize: `${box.w}px`, blockSize: `${box.h}px` });
    return piece;
  }));
}

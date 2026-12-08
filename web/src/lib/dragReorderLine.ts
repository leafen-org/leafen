import { withoutChosenLook } from "./carriedChoice";
import { holdWhileCarried } from "./pageFloats";

type Side = "before" | "after";
type Input = { clientX: number; clientY: number };
export type LineLanding = { target: string; side: Side };

/**
 * How much of the carried copy of a dragged row shows, as Notion's copy of a
 * dragged block (opacity .4, seen 2026-11-07).
 */
const CARRIED_OPACITY = "0.4";

/**
 * A line list's row dragged by the pointer's own events (dragReorderPointer):
 * a see-through copy of the row goes with the pointer, keeping where the row
 * was pressed under it, as the browser's own drag drew its picture of the
 * row — and one of each row it carries (`others`), as they are drawn, apart
 * as they stand, as Notion's views carry their chosen rows (seen
 * 2026-11-24); the rows stay put and the list shows a line where the row
 * would land (`hit`, `show`). Letting go lands it where the line is shown,
 * or nowhere.
 */
export function startLineReorder({ row, others = [], start, hit, show }: {
  row: HTMLElement;
  others?: readonly HTMLElement[];
  start: Input;
  /** Where the dragged row lands with the pointer here, given where it was last shown landing. */
  hit(input: Input, shown: LineLanding | null): LineLanding | null;
  show(landing: LineLanding | null): void;
}) {
  const copies = [row, ...others].flatMap((drawn) => { const copy = carriedCopy(drawn); return copy ? [copy] : []; });
  let shown: LineLanding | null = null;
  return {
    place(input: Input) {
      for (const copy of copies) copy.style.transform = `translate(${input.clientX - start.clientX}px, ${input.clientY - start.clientY}px)`;
      const next = hit(input, shown);
      if (next?.target === shown?.target && next?.side === shown?.side) return;
      shown = next;
      show(next);
    },
    landing: () => shown,
    end() {
      for (const copy of copies) copy.remove();
      shown = null;
      show(null);
    },
  };
}

/**
 * A copy of the row drawn over it, beside it among its list's rows so its
 * list's styles still reach it, fixed to the window and taking no pointer —
 * over everything else, as Notion draws its copy of a dragged row in a layer
 * over the whole window (seen 2026-12-08 in two tabs: over the sidebar). A
 * row's list often stacks on its own under the sidebar (a block's row of the
 * page, z-index 1), which kept the copy under it whatever its own z-index, so
 * it goes up to the page's top layer as a manual popover, where nothing
 * stacked around it holds it (carryOverAll); where the browser has no
 * popovers it stays in its list, holding the page area over the sidebar
 * (pageFloats.ts). A chosen row's copy wears no chosen look
 * (withoutChosenLook).
 */
export function carriedCopy(row: HTMLElement) {
  const box = row.getBoundingClientRect();
  if (!row.isConnected || box.width === 0 || box.height === 0) return null;
  const copy = row.cloneNode(true) as HTMLElement;
  for (const element of [copy, ...copy.querySelectorAll<HTMLElement>("[id]")]) element.removeAttribute("id");
  withoutChosenLook(copy);
  copy.removeAttribute("data-dragging");
  copy.removeAttribute("data-drop-side");
  copy.setAttribute("aria-hidden", "true");
  copy.inert = true;
  copy.dataset.dragCopy = "";
  Object.assign(copy.style, {
    position: "fixed", left: `${box.left}px`, top: `${box.top}px`, right: "auto", bottom: "auto",
    width: `${box.width}px`, height: `${box.height}px`, margin: "0", boxSizing: "border-box",
    transform: "none", transition: "none", opacity: CARRIED_OPACITY, pointerEvents: "none", zIndex: "2147483647",
  });
  row.after(copy);
  if (carryOverAll(copy)) return copy;
  holdWhileCarried(copy);
  // A box that holds fixed boxes itself (a transform, a container) moves the copy by its own place.
  const placed = copy.getBoundingClientRect();
  if (placed.left !== box.left) copy.style.left = `${2 * box.left - placed.left}px`;
  if (placed.top !== box.top) copy.style.top = `${2 * box.top - placed.top}px`;
  return copy;
}

// What the browser's own look of a popover sets, which a row's styles may leave unset (no border, no padding of its own).
const SIDES = ["block-start", "block-end", "inline-start", "inline-end"];
const POPOVER_LOOK = [...SIDES.flatMap((side) => ["width", "style", "color"].map((part) => `border-${side}-${part}`)),
  ...SIDES.map((side) => `padding-${side}`), "overflow-x", "overflow-y", "background-color"];

/**
 * Lays the copy, still in its place among the rows, in the page's top layer:
 * placed by the window alone, over every box however stacked, and still
 * styled by its list. Its own look is kept as drawn there before; its colour
 * still comes from the row's list. Taken out of the list, it leaves the top
 * layer too. False where the browser has no popovers.
 */
function carryOverAll(copy: HTMLElement) {
  if (typeof copy.showPopover !== "function") return false;
  const drawn = getComputedStyle(copy), look = POPOVER_LOOK.map((name) => [name, drawn.getPropertyValue(name)] as const);
  for (const [name, value] of look) copy.style.setProperty(name, value);
  copy.style.setProperty("color", "inherit");
  copy.setAttribute("popover", "manual");
  try {
    copy.showPopover();
    return true;
  } catch {
    copy.removeAttribute("popover");
    return false;
  }
}

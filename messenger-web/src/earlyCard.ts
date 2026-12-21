// The early access card (shared-web/earlyAccess), in the window's corner,
// stands clear over the boxes messages are written in there — their send
// button is in that corner —, following the tallest of them as they grow,
// and at the corner itself where there is none; over the pills of workflows
// going on too, which stand above the box in the same corner. Each is counted
// while it stands within its own height of the window's bottom. A pane open
// beside the conversation — a profile, a channel's details — is no box's: the
// card stands at the end of the column of the box furthest that way, so it
// covers none of the pane's buttons, as it covers none of the box's.
const boxes = new Map<HTMLElement, number>();

/** What a box stands in: its widest ancestor no wider than it and its edges. */
function columnOf(box: HTMLElement): HTMLElement {
  let column = box;
  while (column.parentElement && column.parentElement.offsetWidth <= box.offsetWidth + 64) column = column.parentElement;
  return column;
}

function place(): void {
  let over = 0;
  let beside: number | null = null;
  const backwards = getComputedStyle(document.documentElement).direction === "rtl";
  for (const [box, within] of boxes) {
    const { top, bottom, height } = box.getBoundingClientRect();
    const under = window.innerHeight - bottom;
    // One along the window's bottom, not an edit or a card higher up.
    if (height > 0 && under >= 0 && under < within) {
      over = Math.max(over, window.innerHeight - top);
      // A column too narrow for the card leaves it at the window's corner, as
      // does the frame's own edge beside a column with no pane after it.
      const column = columnOf(box).getBoundingClientRect();
      const gap = backwards ? column.left : window.innerWidth - column.right;
      const after = column.width < 352 || gap < 64 ? 0 : gap;
      beside = beside === null ? after : Math.min(beside, after);
    }
  }
  document.documentElement.style.setProperty("--over-composer", `${Math.round(over)}px`);
  document.documentElement.style.setProperty("--beside-composer", `${Math.round(beside ?? 0)}px`);
}

const sized = new ResizeObserver(place);
// One that moves down to the bottom as what is over it comes, its size the same.
const moved = new IntersectionObserver(place, { rootMargin: "-90% 0px 0px 0px" });
window.addEventListener("resize", place);

function keepClear(box: HTMLElement | null, within: number) {
  if (!box) return;
  boxes.set(box, within);
  place();
  sized.observe(box);
  moved.observe(box);
  return () => {
    boxes.delete(box);
    sized.unobserve(box);
    moved.unobserve(box);
    place();
  };
}

/** A box messages are written in, or a canvas's bar that puts things in, as its element's ref. */
export const clearOfCard = (box: HTMLElement | null) => keepClear(box, 80);

/** The pills of workflows going on, as their element's ref. */
export const pillsClearOfCard = (box: HTMLElement | null) => keepClear(box, 160);

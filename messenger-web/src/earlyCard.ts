// The early access card (shared-web/earlyAccess), in the window's corner,
// stands clear over the boxes messages are written in there — their send
// button is in that corner —, following the tallest of them as they grow,
// and at the corner itself where there is none; over the pills of workflows
// going on too, which stand above the box in the same corner. Each is counted
// while it stands within its own height of the window's bottom.
const boxes = new Map<HTMLElement, number>();

function place(): void {
  let over = 0;
  for (const [box, within] of boxes) {
    const { top, bottom, height } = box.getBoundingClientRect();
    const under = window.innerHeight - bottom;
    // One along the window's bottom, not an edit or a card higher up.
    if (height > 0 && under >= 0 && under < within) over = Math.max(over, window.innerHeight - top);
  }
  document.documentElement.style.setProperty("--over-composer", `${Math.round(over)}px`);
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

/** A box messages are written in, as its element's ref. */
export const clearOfCard = (box: HTMLElement | null) => keepClear(box, 80);

/** The pills of workflows going on, as their element's ref. */
export const pillsClearOfCard = (box: HTMLElement | null) => keepClear(box, 160);

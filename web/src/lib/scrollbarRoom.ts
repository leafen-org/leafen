/** The box the scrollbar is measured in, kept in the document so a change of the platform's setting is seen. */
let probe: HTMLElement | null = null;

function scrollbarProbe() {
  if (probe?.isConnected) return probe;
  probe = document.createElement("div");
  probe.setAttribute("aria-hidden", "true");
  probe.style.cssText = "position: fixed; inset-block-start: -200px; inset-inline-start: 0; inline-size: 100px; block-size: 100px; overflow: scroll; visibility: hidden; pointer-events: none";
  probe.append(document.createElement("div"));
  document.body.append(probe);
  return probe;
}

/** The room a scrollbar takes beside what it scrolls here: none where scrollbars are laid over the page. */
export function scrollbarRoom() {
  const box = scrollbarProbe();
  return Math.max(0, box.offsetWidth - box.clientWidth);
}

/**
 * Marks the body where scrollbars take no room (`data-overlay-scrollbars`), from now on: a Mac's follow its setting and
 * the mouse plugged into it, and what is in a scrolling box is laid out again as they change.
 */
export function markScrollbarRoom() {
  const update = () => {
    if (scrollbarRoom() === 0) document.body.setAttribute("data-overlay-scrollbars", "true");
    else document.body.removeAttribute("data-overlay-scrollbars");
  };
  update();
  const inside = scrollbarProbe().firstElementChild;
  if (inside) new ResizeObserver(update).observe(inside);
}

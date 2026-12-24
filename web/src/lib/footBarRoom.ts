// What stands along the window's foot stands over a bar of the screen's own
// that is down there: the corner's card that says whose account a link logged
// in to (shared-web signedInByLink.css) and a toast. A bar that stays at the
// foot by itself says its room in its styles (StartBar.module.css,
// PhoneFoot.module.css); one that sticks to the foot of a scroll and lies
// further up under short words is measured here (2026-12-22: the card over
// "변경 사항 저장" took its press, and nothing was saved).

// Over the card that says its room, a toast stands this much higher.
const ONE_MORE = 62;

/** Has the window's foot leave room for `bar` while it stands there, in a scroll of its own; returns the way to stop. */
export function keepFootBarClear(bar: HTMLElement, scroller: HTMLElement): () => void {
  const root = document.documentElement;
  let said = 0;
  let frame = 0;
  const say = (room: number) => {
    if (room === said) return;
    said = room;
    for (const name of ["--foot-bar-room", "--leafen-early-access-offset"]) {
      if (room) root.style.setProperty(name, `${room}px`);
      else root.style.removeProperty(name);
    }
  };
  const measure = () => {
    frame = 0;
    const box = bar.getBoundingClientRect();
    const cards = Number.parseFloat(/[\d.]+(?=px)/u.exec(root.style.getPropertyValue("--leafen-early-access-room"))?.[0] ?? "0");
    const under = window.innerHeight - box.bottom;
    say(box.height > 0 && under < cards + ONE_MORE ? Math.ceil(window.innerHeight - box.top) : 0);
  };
  const soon = () => { frame ||= window.requestAnimationFrame(measure); };
  measure();
  const sizes = new ResizeObserver(soon);
  sizes.observe(bar);
  sizes.observe(scroller);
  // A card that comes, grows or goes says so in the root's style.
  const styled = new MutationObserver(soon);
  styled.observe(root, { attributes: true, attributeFilter: ["style"] });
  scroller.addEventListener("scroll", soon, { passive: true });
  window.addEventListener("resize", soon);
  return () => {
    window.cancelAnimationFrame(frame);
    sizes.disconnect();
    styled.disconnect();
    scroller.removeEventListener("scroll", soon);
    window.removeEventListener("resize", soon);
    say(0);
  };
}

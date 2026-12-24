// A menu hung under its button by the styles alone is kept whole on the
// screen: moved up by as much as it would pass the window's foot, aside by as
// much as it would pass its left or right (a wide one on a phone), and one
// taller than the window held to its height, scrolled. One that places itself
// (Under.tsx, a submenu) does this on its own.
const EDGE = 8;

/** Called as a menu opens; it is watched while it is open, as its rows may come in later. */
export function keepOnScreen(menu: Element | null) {
  if (!(menu instanceof HTMLElement) || !menu.matches(".m-menu") || menu.getAttribute("style")) return;
  const set = () => {
    if (!menu.isConnected) return sized.disconnect();
    const how = getComputedStyle(menu);
    if (how.position !== "absolute" && how.position !== "fixed") return;
    const box = menu.getBoundingClientRect(), room = window.innerHeight - 2 * EDGE;
    if (box.height > room) Object.assign(menu.style, { boxSizing: "border-box", maxHeight: `${room}px`, overflowY: "auto" });
    const past = Math.min(box.height, room) + box.top - (window.innerHeight - EDGE);
    if (past > 0) Object.assign(menu.style, { top: `${(parseFloat(how.top) || 0) - past}px`, bottom: "auto" });
    const aside = box.right > window.innerWidth - EDGE ? Math.min(box.right - window.innerWidth + EDGE, box.left - EDGE) : Math.min(0, box.left - EDGE);
    if (aside !== 0) Object.assign(menu.style, { left: `${(parseFloat(how.left) || 0) - aside}px`, right: "auto" });
  };
  const sized = new ResizeObserver(set);
  set();
  sized.observe(menu);
}

// How far a list was scrolled, kept as the tab it is in rests and gone back to
// as it opens again (tabRest.ts): the list's rows come from the server after
// the page, some as it is scrolled, so it is held to its place until it is
// there, the person scrolls, or it has had its time.
import { onTabRests, takeTabSeen } from "./tabRest";

const SETTLES_MS = 8_000;

/** Keeps how far the page's scroller was scrolled, under a name of the app's own. */
export function keepTabScroll(name: string, selector: string): void {
  const kept = takeTabSeen<{ at: string; top: number }>(name);
  const here = () => window.location.pathname + window.location.search;
  onTabRests(() => {
    const top = document.querySelector(selector)?.scrollTop ?? 0;
    return top > 0 ? { [name]: JSON.stringify({ at: here(), top }) } : null;
  });
  if (!kept || typeof kept.top !== "number" || kept.at !== here()) return;
  const used = ["wheel", "pointerdown", "keydown", "touchstart"];
  const place = () => {
    const scroller = document.querySelector(selector);
    if (here() !== kept.at) return end();
    if (!scroller) return;
    if (Math.abs(scroller.scrollTop - kept.top) > 1) scroller.scrollTop = kept.top;
    if (Math.abs(scroller.scrollTop - kept.top) <= 1) end();
  };
  const drawn = new MutationObserver(() => window.requestAnimationFrame(place));
  const end = () => {
    drawn.disconnect();
    window.clearTimeout(timer);
    for (const type of used) window.removeEventListener(type, end, { capture: true });
  };
  const timer = window.setTimeout(end, SETTLES_MS);
  drawn.observe(document.documentElement, { childList: true, subtree: true });
  for (const type of used) window.addEventListener(type, end, { capture: true, passive: true });
}

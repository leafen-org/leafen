// The colours a phone app's system bars take around the page, as Notion's
// Android app's bars follow each of its screens (seen 2026-12-06 on a Galaxy
// A90, light and dark, two cold starts each: a page's bars white, #191919 in
// dark; over it the "작업" sheet's shade dims the status bar — #cccccc light,
// #050505 dark — while the navigation bar stays the page's, under a sheet of
// #f9f8f7 or #202020; its home seen once: #f9f8f7 above, #ffffff below, and
// #202020 and #191919 in dark). So the status bar takes the colour seen at
// the window's top, a shade over it included, and the navigation bar the
// screen's own colour at its foot, under any sheet or menu laid over part of
// it — a layer laid over the whole window is a screen of its own.

import { ROUTE_CHANGE_EVENT } from "./router";

type Paint = { red: number; green: number; blue: number; alpha: number };

/** How long after a change the edges are looked at: past a sheet's or the drawer's opening. */
const LOOK_AFTER_MS = 250;

/** An element's own background as it shows, its and its ancestors' opacity taken in; none when it shows none. */
function paintOf(element: Element): Paint | null {
  const found = /rgba?\(([^)]+)\)/.exec(getComputedStyle(element).backgroundColor);
  if (!found) return null;
  const [red = 0, green = 0, blue = 0, own = 1] = found[1].split(/[\s,/]+/).filter(Boolean).map(Number);
  let alpha = own;
  for (let at: Element | null = element; at && alpha > 0; at = at.parentElement) alpha *= Number(getComputedStyle(at).opacity);
  return alpha > 0 ? { red, green, blue, alpha } : null;
}

/** Whether an element belongs to the screen: the app's own, or a layer laid over the whole window. */
function onScreen(element: Element): boolean {
  let layer = element;
  while (layer.parentElement && layer.parentElement !== document.body) layer = layer.parentElement;
  if (layer === document.documentElement || layer === document.body || layer.id === "root") return true;
  const box = layer.getBoundingClientRect();
  return box.top <= 0 && box.left <= 0 && box.bottom >= window.innerHeight && box.right >= window.innerWidth;
}

/** The colour seen at a point: its first solid paint, with what lies over it when `throughShades`; on the screen alone when not. */
function colourAt(x: number, y: number, throughShades: boolean): string | null {
  const over: Paint[] = [];
  for (const element of document.elementsFromPoint(x, y)) {
    if (!throughShades && !onScreen(element)) continue;
    const paint = paintOf(element);
    if (!paint) continue;
    if (paint.alpha < 1) {
      if (throughShades) over.push(paint);
      continue;
    }
    let { red, green, blue } = paint;
    for (const shade of over.reverse()) {
      red = shade.red * shade.alpha + red * (1 - shade.alpha);
      green = shade.green * shade.alpha + green * (1 - shade.alpha);
      blue = shade.blue * shade.alpha + blue * (1 - shade.alpha);
    }
    return `rgb(${Math.round(red)}, ${Math.round(green)}, ${Math.round(blue)})`;
  }
  return null;
}

/**
 * Tells the colours at the page's top and bottom edges, at its start side, and
 * whether it is dark, as they change: as its screens, sheets and drawer open
 * and close, a screen is drawn in place of another, its theme changes or the
 * window turns. While the keyboard shortens the window, the bottom keeps the
 * colour it had, the keyboard standing over the bar.
 */
export function followScreenEdges(tell: (top: string, bottom: string, dark: boolean) => void): () => void {
  let waiting = 0, told = "", bottom = "", tallest = 0, wide = 0;
  const look = () => {
    waiting = 0;
    const width = window.innerWidth, height = window.innerHeight;
    if (width !== wide) [wide, tallest] = [width, 0];
    tallest = Math.max(tallest, height);
    const x = getComputedStyle(document.documentElement).direction === "rtl" ? width - 2 : 1;
    const top = colourAt(x, 1, true);
    if (height > tallest * 0.85) bottom = colourAt(x, height - 1, false) ?? bottom;
    const dark = document.documentElement.dataset.theme === "dark";
    if (!top || !bottom || `${top}|${bottom}|${dark}` === told) return;
    told = `${top}|${bottom}|${dark}`;
    tell(top, bottom, dark);
  };
  const soon = () => { if (!waiting) waiting = window.setTimeout(look, LOOK_AFTER_MS); };
  const windowEvents = ["pointerup", "keyup", "resize", "popstate", "pageshow", ROUTE_CHANGE_EVENT];
  for (const type of windowEvents) window.addEventListener(type, soon, { passive: true });
  document.addEventListener("transitionend", soon, true);
  document.addEventListener("animationend", soon, true);
  document.addEventListener("visibilitychange", soon);
  // Sheets and menus come and go at the body's foot, and screens are drawn in
  // the app's root with nothing pressed — the first run's language step once
  // the app's own server answers, on a slow start after every look above
  // (2026-12-06, Android 15 emulator: the bars kept the loading ground until
  // the first press) — so anything drawn or taken away is looked at again;
  // the theme on the root.
  const layers = new MutationObserver(soon);
  layers.observe(document.body, { childList: true, subtree: true });
  layers.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
  look();
  return () => {
    window.clearTimeout(waiting);
    for (const type of windowEvents) window.removeEventListener(type, soon);
    document.removeEventListener("transitionend", soon, true);
    document.removeEventListener("animationend", soon, true);
    document.removeEventListener("visibilitychange", soon);
    layers.disconnect();
  };
}

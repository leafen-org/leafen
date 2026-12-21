// The tab shown goes on into the page under it, so its ground is the one that page has along its top, which its web view
// says (desktop/window_tab_hears.go): each app's is its own, light and dark alike. Home is the tab of the window's own
// page, which says its own the same way (pageTopGround, windowTab.ts tellHomeGround): the start screen's, or a first
// setup's or a sign-in's where one of those is there. The row's keeps apart from it, whatever it is, so which tab is shown
// is seen at a glance.

/** A color as the web view says it: its red, green and blue, "25,25,25". */
export type Ground = string;

// The row's own ground, light and dark (TabStrip.module.css has the same, and so do the window's own buttons on Windows
// and Linux, which their system draws): far enough from the start screen's ground under home, from a white page and from
// a dark one that it stays as it is for each of them.
const ROW: Record<"light" | "dark", Ground> = { light: "205,204,195", dark: "66,65,62" };
// How far the two are apart at least, in lightness as the eye takes it: under 5 or so they read as one.
const APART = 13;

const linear = (channel: number) => (channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4);

/** How light a color is to the eye, from 0 to 100 (CIE L*); null where it isn't one. */
export function lightness(ground: Ground): number | null {
  const channels = /^(\d{1,3}),(\d{1,3}),(\d{1,3})$/u.exec(ground)?.slice(1).map(Number);
  if (!channels || channels.some((one) => one > 255)) return null;
  const [red, green, blue] = channels.map((one) => linear(one / 255));
  const light = 0.2126 * red + 0.7152 * green + 0.0722 * blue;
  return light > 0.008856 ? 116 * Math.cbrt(light) - 16 : 903.3 * light;
}

/** The gray of a lightness. */
function grayOf(light: number): Ground {
  const value = light > 8 ? ((light + 16) / 116) ** 3 : light / 903.3;
  const channel = Math.round(255 * (value <= 0.0031308 ? 12.92 * value : 1.055 * value ** (1 / 2.4) - 0.055));
  return [channel, channel, channel].join(",");
}

/**
 * The grounds of the row and of the tab shown for the page under it: the
 * row's own where the two are far enough apart, else one moved away from the
 * page's. `tab` is null where the page hasn't said its ground, which is the
 * app's own then. Each has light words or dark ones, as it needs.
 */
export function stripGrounds(page: Ground, dark: boolean): { row: Ground; rowDark: boolean; tab: Ground | null; tabDark: boolean } {
  const own = ROW[dark ? "dark" : "light"], said = lightness(page), tab = said ?? (dark ? 8 : 100), there = lightness(own)!;
  const apart = Math.abs(there - tab) >= APART;
  const light = apart ? there : Math.max(0, Math.min(100, tab + (dark ? APART : -APART)));
  return { row: apart ? own : grayOf(light), rowDark: light < 55, tab: said === null ? null : page, tabDark: tab < 55 };
}

// What a page tells as its ground along its top, read the way each tab's page has it read by the app
// (desktop/window_tab_hears.go tabWatchScript, pageCanvas): the window's own page, under home, tells its own so.
const groundOf = (element: Element): Ground => {
  const m = /(rgba?|color)\((?:srgb )?([\d.]+)[, ]+([\d.]+)[, ]+([\d.]+)(?:[, /]+([\d.]+))?/u.exec(getComputedStyle(element).backgroundColor);
  if (!m || (m[5] !== undefined && Number(m[5]) < 0.5)) return "";
  const channels = [m[2], m[3], m[4]].map((channel) => Math.min(255, Math.round(Number(channel) * (m[1] === "color" ? 255 : 1))));
  const band = element !== document.body && element !== document.documentElement && Math.max(...channels) - Math.min(...channels) > 48;
  return band ? "" : channels.join(",");
};

// The canvas a page stands on where it paints none, once it is whole: the canvas of its colors, read as two like frames
// of an animation of its ground that is gone before anything is drawn.
function canvasOf(): Ground {
  const root = document.documentElement;
  const parts = document.body ? [root, document.body] : [root];
  if (document.readyState !== "complete" || parts.some((part) => getComputedStyle(part).backgroundImage !== "none")) return "";
  const canvas = root.animate([{ backgroundColor: "Canvas" }, { backgroundColor: "Canvas" }], { duration: 1000 });
  const said = groundOf(root);
  canvas.cancel();
  return said || "255,255,255";
}

/** The ground this page has along its top: of the first thing drawn there with one of its own, a colored band passed over; else the page's; else its canvas. "" where none is known yet. */
export function pageTopGround(): Ground {
  let said = "";
  for (let element = document.elementFromPoint(innerWidth / 2, 1); element && !said; element = element.parentElement) said = groundOf(element);
  return said || groundOf(document.body) || groundOf(document.documentElement) || canvasOf();
}

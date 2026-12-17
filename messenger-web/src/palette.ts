import { loadSession } from "@leafen/shared-web/authSessionStore";

// The theme the screens draw with (themes-dark.css, themes-light.css):
// purple, Slack's own colors; Slack's other single colors under the
// messenger's own names; navy, the messenger's own; and Slack's two
// vision-assist themes, for blue-yellow and red-green color blindness. Gray is drawn where no
// one chose (DEFAULT_THEME), in both modes: beside the documents', the
// drive's and the office's white and gray grounds the messenger reads as the
// same product. Which one is the account's and its workspace's (Themes.tsx);
// this browser keeps the last one drawn for each account, to draw it at once
// as the messenger opens before they are read. Kept under a name of its own:
// what a browser kept under the old one ("leafen-messenger-palette") was
// chosen when navy was the default, so it holds no one on navy.
export const THEMES = ["purple", "orange", "yellow", "green", "teal", "pink", "gray", "indigo", "navy", "blue-yellow", "red-green"] as const;
export type Theme = (typeof THEMES)[number];
/** The theme drawn while neither the reader nor the workspace chose one. */
export const DEFAULT_THEME: Theme = "gray";
let chosen: Theme = DEFAULT_THEME;

export function themeOf(name: string | null | undefined): Theme | null {
  return THEMES.find((one) => one === name) ?? null;
}

function themeKey(): string {
  return `leafen-messenger-theme:${loadSession()?.user.id ?? ""}`;
}

export function choosePalette(): void {
  chosen = themeOf(kept(themeKey())) ?? DEFAULT_THEME;
  document.documentElement.dataset.palette = chosen;
}

/** Draws a theme, and keeps it as the account's here unless it is only
 * looked at. */
export function drawTheme(theme: Theme, lookedAt = false) {
  if (!lookedAt) keep(themeKey(), theme);
  if (theme === chosen) return;
  chosen = theme;
  draw();
}

// The color mode, as Slack's: light, dark, or the computer's (the default);
// kept in this browser. Focus mode may draw dark whichever it is.
export type ColorMode = "light" | "dark" | "system";
const MODE_KEY = "leafen-messenger-color-mode";
const FOCUS_DARK_KEY = "leafen-messenger-focus-dark";
const computer = window.matchMedia("(prefers-color-scheme: light)");
let focusing = false;

function kept(name: string): string | null {
  try {
    return localStorage.getItem(name);
  } catch {
    return null;
  }
}
function keep(name: string, value: string) {
  try {
    localStorage.setItem(name, value);
  } catch {
    // Drawn now, and as by default next time.
  }
}

export function colorMode(): ColorMode {
  const mode = kept(MODE_KEY);
  return mode === "light" || mode === "dark" ? mode : "system";
}

/** Whether focus mode draws dark in the light mode too (on by default). */
export function focusDark(): boolean {
  return kept(FOCUS_DARK_KEY) !== "no";
}

function draw() {
  const mode = colorMode();
  const light = (mode === "light" || (mode === "system" && computer.matches)) && !(focusing && focusDark());
  const root = document.documentElement.dataset;
  root.mode = light ? "light" : "dark";
  root.palette = chosen;
  root.focus = focusing ? "on" : "off";
}

export function setColorMode(mode: ColorMode) {
  keep(MODE_KEY, mode);
  draw();
}

export function setFocusDark(dark: boolean) {
  keep(FOCUS_DARK_KEY, dark ? "yes" : "no");
  draw();
}

/** Draws the screens gray (and dark, if asked) while the reader focuses. */
export function drawFocus(on: boolean) {
  focusing = on;
  draw();
}

/** Draws in the kept mode, and follows the computer's. */
export function chooseColorMode() {
  computer.addEventListener("change", draw);
  draw();
}

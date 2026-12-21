import { loadSession } from "@leafen/shared-web/authSessionStore";
import { keepFirst, keptFirst } from "@leafen/shared-web/keptFirst";

import { customTokens, fromKept, keptText, type Custom } from "./ownColors";

// The theme the screens draw with (themes-dark.css, themes-light.css):
// purple, Slack's own colors; Slack's other single colors under the
// messenger's own names; navy, the messenger's own; Slack's two
// vision-assist themes, for blue-yellow and red-green color blindness; and
// Slack's two-color themes under names of the messenger's own. Gray is drawn where no
// one chose (DEFAULT_THEME), in both modes: beside the documents', the
// drive's and the office's white and gray grounds the messenger reads as the
// same product. Which one is the account's and its workspace's (Themes.tsx);
// this browser keeps the last one drawn for each account, to draw it at once
// as the messenger opens before they are read. Kept under a name of its own:
// what a browser kept under the old one ("leafen-messenger-palette") was
// chosen when navy was the default, so it holds no one on navy.
// Slack's single colors and the messenger's navy, its two vision-assist themes, and its two-color ones
// — "fun and new" and "updated classics" — as its 환경설정 › 모양 groups them (themes-paired-dark.css, themes-paired-light.css).
export const SINGLE = ["purple", "orange", "yellow", "green", "teal", "pink", "gray", "indigo", "navy"] as const;
export const ASSIST = ["blue-yellow", "red-green"] as const;
export const FRESH = ["plum", "suit", "wine", "pine", "jam", "kelp", "moss", "cherry", "celadon", "citron", "maple", "dusk"] as const;
export const CLASSIC = ["cocoa", "inkwell", "tweed", "glacier", "deep-sea", "strawberry"] as const;
export const THEMES = [...SINGLE, ...ASSIST, ...FRESH, ...CLASSIC] as const;
export type Theme = (typeof THEMES)[number];
/** A theme of the reader's own colors (ownColors.ts), theirs alone: no workspace's. */
export const CUSTOM = "custom";
export type Drawn = Theme | typeof CUSTOM;
/** The theme drawn while neither the reader nor the workspace chose one. */
export const DEFAULT_THEME: Theme = "gray";
let chosen: Drawn = DEFAULT_THEME;
// The reader's own colors, as last kept here, drawn while their theme is.
let custom: Custom | null = null;

export function themeOf(name: string | null | undefined): Theme | null {
  return THEMES.find((one) => one === name) ?? null;
}

const reader = () => loadSession()?.user.id ?? "";

export function choosePalette(): void {
  const root = document.documentElement;
  const choose = () => {
    const kept = keptFirst("messengerTheme", reader());
    custom = fromKept(keptFirst("messengerCustomTheme", reader()));
    chosen = kept === CUSTOM && custom ? CUSTOM : (themeOf(kept) ?? DEFAULT_THEME);
    draw();
  };
  choose();
  // This browser's first page of the messenger asks for it and shows nothing till it is told (shared-web/classic/first-look.js).
  if (!root.dataset.look) return;
  const told = new MutationObserver(() => {
    if (root.dataset.look) return;
    told.disconnect();
    choose();
  });
  told.observe(root, { attributes: true, attributeFilter: ["data-look"] });
}

/** Draws a theme, and keeps it as the account's here unless it is only
 * looked at. */
export function drawTheme(theme: Drawn, lookedAt = false) {
  if (!lookedAt) keepFirst("messengerTheme", reader(), theme);
  if (theme === chosen) return;
  chosen = theme;
  draw();
}

/** Draws the reader's own colors, kept here to be drawn at once next time; drawn now if their theme is. */
export function drawCustom(own: Custom | null) {
  if (own && custom && keptText(own) === keptText(custom)) return;
  custom = own;
  if (own) keepFirst("messengerCustomTheme", reader(), keptText(own));
  if (chosen === CUSTOM) draw();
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
  root.palette = chosen === CUSTOM && !custom ? DEFAULT_THEME : chosen;
  root.focus = focusing ? "on" : "off";
  // The reader's own colors, on the root over the stylesheets' themes; none for any other.
  const style = document.documentElement.style;
  for (const name of drawnTokens) style.removeProperty(name);
  drawnTokens = [];
  delete root.customSide;
  delete root.customTop;
  if (chosen !== CUSTOM || !custom) return;
  const made = customTokens(custom, light);
  for (const [name, value] of Object.entries(made.tokens)) style.setProperty(name, value);
  drawnTokens = Object.keys(made.tokens);
  if (made.side) root.customSide = "light";
  if (made.top) root.customTop = "light";
}
let drawnTokens: string[] = [];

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

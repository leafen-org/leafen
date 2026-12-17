// The messenger's themes (palette.ts, themes-dark.css, themes-light.css):
// purple, Slack's own colors, Slack's other single colors under the
// messenger's own names, navy, and Slack's two vision-assist themes under
// names of the messenger's own. The cards to pick one by, as Slack's
// 환경설정 › 모양 shows its themes: a swatch of the theme's own ground and its
// name. The theme drawn: the one the reader chose, kept on their account so
// every device of theirs draws it, else the one an administrator chose for
// the workspace, else gray (DEFAULT_THEME). No window asks for one: the
// first visit draws the default at once, and anyone picks theirs in
// 환경설정 › 모양 — an administrator the workspace's in admin › settings, the
// server letting no one else make it; those who chose none see it, anyone
// else's is their own.
import { useEffect, type KeyboardEvent } from "react";
import { EarlyAccess } from "@leafen/shared-web/earlyAccess";

import * as I from "./icons";
import { setMyPref, useMyPref, useMyPrefsRead } from "./myPrefs";
import { DEFAULT_THEME, drawTheme, themeOf, THEMES, type ColorMode, type Theme } from "./palette";
import { useNameRules } from "./quick";
import type { Word, Words } from "./words";

const NAMES: Record<Theme, Word> = {
  purple: "themePurple",
  orange: "themeOrange",
  yellow: "themeYellow",
  green: "themeGreen",
  teal: "themeTeal",
  pink: "themePink",
  gray: "themeGray",
  indigo: "themeIndigo",
  navy: "themeNavy",
  "blue-yellow": "themeBlueYellow",
  "red-green": "themeRedGreen",
};

/** A theme's name as the screens say it, the default's for none. */
export const themeWord = (theme: string | null | undefined): Word => NAMES[themeOf(theme) ?? DEFAULT_THEME];

/** A group of radios' keys, as the browser's own radios have them: an arrow
 * picks the theme before or after (wrapping round, by the writing's
 * direction) and takes the focus to it. */
function radioKeys(theme: Theme, pick: (theme: Theme) => void) {
  return (event: KeyboardEvent<HTMLDivElement>) => {
    const rtl = getComputedStyle(event.currentTarget).direction === "rtl";
    const ahead = event.key === "ArrowDown" || event.key === (rtl ? "ArrowLeft" : "ArrowRight");
    const back = event.key === "ArrowUp" || event.key === (rtl ? "ArrowRight" : "ArrowLeft");
    if (!ahead && !back) return;
    event.preventDefault();
    const next = THEMES[(THEMES.indexOf(theme) + (ahead ? 1 : -1) + THEMES.length) % THEMES.length];
    pick(next);
    event.currentTarget.querySelectorAll<HTMLElement>('[role="radio"]')[THEMES.indexOf(next)]?.focus();
  };
}

/** The themes to pick from as Slack's 환경설정 › 모양 has them, the one drawn
 * marked. */
export function ThemeCards({ t, theme, pick }: { t: Words; theme: Theme; pick: (theme: Theme) => void }) {
  return (
    <div className="m-themes" role="radiogroup" aria-label={t("theme")} onKeyDown={radioKeys(theme, pick)}>
      {THEMES.map((one) => (
        <button key={one} type="button" role="radio" aria-checked={one === theme} tabIndex={one === theme ? 0 : -1} className="m-theme"
          onClick={() => pick(one)}>
          <span className="m-theme-swatch" data-theme={one} />
          <span>{t(themeWord(one))}</span>
        </button>
      ))}
    </div>
  );
}

/** The color mode, as Slack's 모양 has it: light, dark or the computer's,
 * each with its mark (a sun, a moon, a computer). */
export function ColorModes({ t, mode, choose }: { t: Words; mode: ColorMode; choose: (mode: ColorMode) => void }) {
  return (
    <div className="m-color-modes" role="radiogroup" aria-label={t("colorMode")}>
      {(["light", "dark", "system"] as const).map((one) => (
        <button key={one} type="button" role="radio" aria-checked={mode === one} onClick={() => choose(one)}>
          {one === "light" ? <I.Sun size={18} /> : one === "dark" ? <I.Moon size={18} /> : <I.Computer size={18} />}
          {t(one === "light" ? "modeLight" : one === "dark" ? "modeDark" : "modeSystem")}
        </button>
      ))}
    </div>
  );
}

/** The reader's theme: their own choice ("" none), the workspace's (null
 * until read), the one drawn, and whether both were read. */
export function useTheme() {
  const read = useMyPrefsRead();
  const mine = useMyPref("theme");
  const theirs = useNameRules().theme;
  const theme = themeOf(mine) ?? themeOf(theirs) ?? DEFAULT_THEME;
  return { mine, theirs, theme, read: read && theirs !== null };
}

/** Picks the reader's own theme: drawn at once, kept on their account. */
export function pickTheme(theme: Theme) {
  drawTheme(theme);
  void setMyPref("theme", theme);
}

/** In the top bar, where the early access card is offered: draws the
 * reader's theme once it is known, and offers the card then. */
export function ThemeDrawn() {
  const { theme, read } = useTheme();
  useEffect(() => {
    if (read) drawTheme(theme);
  }, [read, theme]);
  // Until the theme is known, the card waits, not to be drawn in another.
  return read ? <EarlyAccess service="messenger" /> : null;
}

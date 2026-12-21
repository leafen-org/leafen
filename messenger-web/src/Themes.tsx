// The messenger's themes (palette.ts, themes-dark.css, themes-light.css,
// themes-paired-*.css): purple, Slack's own colors, Slack's other single
// colors under the messenger's own names, navy, Slack's two vision-assist
// themes and its two-color ones under names of the messenger's own. The cards to pick one by, as Slack's
// 환경설정 › 모양 shows its themes: a swatch of the theme's own ground and its
// name. The theme drawn: the one the reader chose, kept on their account so
// every device of theirs draws it, else the one an administrator chose for
// the workspace, else gray (DEFAULT_THEME). No window asks for one: the
// first visit draws the default at once, and anyone picks theirs in
// 환경설정 › 모양 — an administrator the workspace's in admin › settings, the
// server letting no one else make it; those who chose none see it, anyone
// else's is their own.
import { lazy, Suspense, useEffect, useState, type KeyboardEvent } from "react";
import { EarlyAccess } from "@leafen/shared-web/earlyAccess";

import * as I from "./icons";
import { setMyPref, useMyPref, useMyPrefsRead } from "./myPrefs";
import { parseColors, type Custom } from "./ownColors";
import { ASSIST, CLASSIC, CUSTOM, DEFAULT_THEME, drawCustom, drawTheme, FRESH, SINGLE, themeOf, THEMES, type ColorMode, type Drawn, type Theme } from "./palette";
import { useNameRules } from "./quick";
import { ScreenBoundary } from "./ScreenBoundary";
import { previewTheme, usePendingTheme } from "./themePreview";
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
  plum: "themePlum",
  suit: "themeSuit",
  wine: "themeWine",
  pine: "themePine",
  jam: "themeJam",
  kelp: "themeKelp",
  moss: "themeMoss",
  cherry: "themeCherry",
  celadon: "themeCeladon",
  citron: "themeCitron",
  maple: "themeMaple",
  dusk: "themeDusk",
  cocoa: "themeCocoa",
  inkwell: "themeInkwell",
  tweed: "themeTweed",
  glacier: "themeGlacier",
  "deep-sea": "themeDeepSea",
  strawberry: "themeStrawberry",
};

/** The themes as Slack's 모양 groups them, each under its heading. */
const GROUPS: [Word, readonly Theme[]][] = [
  ["themesSingle", SINGLE],
  ["themesAssist", ASSIST],
  ["themesFresh", FRESH],
  ["themesClassic", CLASSIC],
];

/** A theme's name as the screens say it, the default's for none. */
export const themeWord = (theme: string | null | undefined): Word => NAMES[themeOf(theme) ?? DEFAULT_THEME];

/** A group of radios' keys, as the browser's own radios have them: an arrow
 * picks the theme before or after (wrapping round, by the writing's
 * direction) and takes the focus to it. */
function radioKeys(theme: Theme | null, pick: (theme: Theme) => void) {
  return (event: KeyboardEvent<HTMLDivElement>) => {
    const rtl = getComputedStyle(event.currentTarget).direction === "rtl";
    const ahead = event.key === "ArrowDown" || event.key === (rtl ? "ArrowLeft" : "ArrowRight");
    const back = event.key === "ArrowUp" || event.key === (rtl ? "ArrowRight" : "ArrowLeft");
    if (!ahead && !back) return;
    event.preventDefault();
    const now = theme ? THEMES.indexOf(theme) : ahead ? -1 : 0;
    const next = THEMES[(now + (ahead ? 1 : -1) + THEMES.length) % THEMES.length]!;
    pick(next);
    event.currentTarget.querySelectorAll<HTMLElement>('[role="radio"]')[THEMES.indexOf(next)]?.focus();
  };
}

/** The themes to pick from as Slack's 환경설정 › 모양 has them, in its
 * groups, each under its heading; the one drawn marked. One group of radios:
 * the arrows go from one theme to the next across the headings. */
export function ThemeCards({ t, theme, pick }: { t: Words; theme: Theme | null; pick: (theme: Theme) => void }) {
  return (
    <div className="m-themes-all" role="radiogroup" aria-label={t("theme")} onKeyDown={radioKeys(theme, pick)}>
      {GROUPS.map(([head, list]) => (
        <div key={head} className="m-themes-group" role="group" aria-labelledby={`m-themes-${head}`}>
          <h4 id={`m-themes-${head}`} className="m-themes-head">{t(head)}</h4>
          <div className="m-themes">
            {list.map((one) => (
              <button key={one} type="button" role="radio" aria-checked={one === theme} tabIndex={one === (theme ?? THEMES[0]) ? 0 : -1} className="m-theme"
                onClick={() => pick(one)}>
                <span className="m-theme-swatch" data-theme={one} />
                <span>{t(themeWord(one))}</span>
              </button>
            ))}
          </div>
        </div>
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

const CustomTheme = lazy(() => import("./CustomTheme").then((made) => ({ default: made.CustomTheme })));

/** The reader's theme: their own choice ("" none), the workspace's (null
 * until read), the one drawn — their own colors where they made a theme of
 * them —, those colors, and whether both were read. */
export function useTheme() {
  const read = useMyPrefsRead();
  const mine = useMyPref("theme");
  const colors = parseColors(useMyPref("custom_theme"));
  const gradient = useMyPref("theme_gradient") === "true";
  const darker = useMyPref("theme_darker_sidebar") !== "false";
  const theirs = useNameRules().theme;
  const own: Custom | null = mine === CUSTOM && colors ? { colors, gradient, darker } : null;
  const theme: Drawn = own ? CUSTOM : (themeOf(mine) ?? themeOf(theirs) ?? DEFAULT_THEME);
  return { mine, theirs, theme, own, read: read && theirs !== null };
}

/** 모양's themes, as Slack's: its own themes and the reader's own colors, on two tabs; the one drawn's tab first. */
export function ThemeTabs({ t, light }: { t: Words; light: boolean }) {
  const theme = useTheme();
  // A theme picked is looked at until its change is saved (themePreview.ts).
  const pending = usePendingTheme();
  const [tab, setTab] = useState<"themes" | "custom">(theme.own ? "custom" : "themes");
  if (!theme.read) return <div className="m-older" aria-busy="true" />;
  return (
    <>
      <div className="m-theme-tabs" role="tablist" aria-label={t("theme")}>
        {(["themes", "custom"] as const).map((one) => (
          <button key={one} type="button" role="tab" aria-selected={tab === one} onClick={() => setTab(one)}>{t(one === "themes" ? "themesOwn" : "themesCustom")}</button>
        ))}
      </div>
      <div role="tabpanel" aria-label={t(tab === "themes" ? "themesOwn" : "themesCustom")}>
        {tab === "themes" ? (
          <ThemeCards t={t} theme={pending?.theme ?? (theme.theme === CUSTOM ? null : theme.theme)} pick={(one) => previewTheme(one, theme.theme)} />
        ) : (
          <ScreenBoundary t={t}>
            <Suspense fallback={<div className="m-older" aria-busy="true" />}>
              <CustomTheme t={t} own={theme.own} light={light} />
            </Suspense>
          </ScreenBoundary>
        )}
      </div>
    </>
  );
}

/** Picks the reader's own theme: drawn at once, kept on their account. */
export function pickTheme(theme: Theme) {
  drawTheme(theme);
  void setMyPref("theme", theme);
}

/** In the top bar, where the early access card is offered: draws the
 * reader's theme once it is known, and offers the card then. */
export function ThemeDrawn() {
  const { theme, own, read } = useTheme();
  const colors = own && `${own.colors.join()}${own.gradient}${own.darker}`;
  useEffect(() => {
    if (!read) return;
    drawCustom(own);
    drawTheme(theme);
  }, [read, theme, colors]);
  // Until the theme is known, the card waits, not to be drawn in another.
  return read ? <EarlyAccess service="messenger" /> : null;
}

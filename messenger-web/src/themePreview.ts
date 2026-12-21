// A theme picked in 환경설정 › 모양, as Slack's: drawn at once to be looked
// at, kept on the account only when its change is saved — asked as one
// leaves the part or closes Preferences (ThemeSaveBand.tsx). The color mode
// is not of it: Slack keeps that as it is pressed.
import { useSyncExternalStore } from "react";

import { setMyPref } from "./myPrefs";
import { drawTheme, type Drawn, type Theme } from "./palette";

type Pending = { theme: Theme; before: Drawn } | null;
let pending: Pending = null;
const heard = new Set<() => void>();
const tell = () => heard.forEach((one) => one());

/** The theme being looked at and not saved yet, null for none. */
export function usePendingTheme(): Pending {
  return useSyncExternalStore(
    (changed) => (heard.add(changed), () => heard.delete(changed)),
    () => pending,
  );
}

/** Draws a theme to be looked at; the one drawn before it is kept to go back to. */
export function previewTheme(theme: Theme, drawnNow: Drawn) {
  const before = pending?.before ?? drawnNow;
  drawTheme(theme, true);
  pending = theme === before ? null : { theme, before };
  tell();
}

/** Keeps the theme looked at on the account. */
export function savePendingTheme() {
  if (!pending) return;
  const { theme } = pending;
  pending = null;
  tell();
  drawTheme(theme);
  void setMyPref("theme", theme);
}

/** Draws again the theme that was before it, saving nothing. */
export function dropPendingTheme() {
  if (!pending) return;
  const { before } = pending;
  pending = null;
  tell();
  drawTheme(before);
}

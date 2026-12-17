// The frame looks as Leafen's pages do in this browser: the look the person
// chose there, kept for the browser (web/src/lib/theme.ts, "leafen:theme" —
// light, dark, or the system's), on this same server. It follows a choice
// made in another tab and the system's switch as they happen, and tells the
// app's screen, which is told the theme with where it is.

export type Theme = "light" | "dark";

const KEY = "leafen:theme";
const system = window.matchMedia("(prefers-color-scheme: dark)");

/** The look now: the person's choice, or the system's where they left it to it. */
export function currentTheme(): Theme {
  let chosen: string | null = null;
  try {
    chosen = window.localStorage.getItem(KEY);
  } catch {
    chosen = null;
  }
  if (chosen === "light" || chosen === "dark") return chosen;
  return system.matches ? "dark" : "light";
}

/** Draws the frame in the look and redraws it, calling changed, as it changes. */
export function followTheme(changed: (theme: Theme) => void = () => undefined): void {
  let drawn = "";
  const draw = () => {
    const theme = currentTheme();
    if (theme === drawn) return;
    drawn = theme;
    document.documentElement.dataset.theme = theme;
    changed(theme);
  };
  draw();
  system.addEventListener("change", draw);
  window.addEventListener("storage", (event) => { if (event.key === KEY || event.key === null) draw(); });
}

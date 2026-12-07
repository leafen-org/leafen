// The packaged app's window shows its own color around the page — on iOS
// behind the status bar and the home indicator — so it takes the page's
// background, and the status bar's text stays readable on it, now and
// whenever the theme changes. Android's status and navigation bars take the
// colors at the screen's edges instead, as its screens change
// (screenEdgeColours.ts). The shell's appearance is reached through Wails'
// bindings; a page a server serves never asks for it. A page drawn light for
// printing leaves the window as it is (lib/theme.ts).

import { followScreenEdges } from "./screenEdgeColours";
import { printingInLight } from "./theme";

function callShell(method: string, ...args: unknown[]) {
  void import("@wailsio/runtime")
    .then(({ Call }) => Call.ByName(`main.Appearance.${method}`, ...args))
    .catch(() => undefined);
}

export function followThemeOnDevice(): void {
  let told = "";
  const tell = () => {
    if (printingInLight()) return;
    const dark = document.documentElement.dataset.theme === "dark";
    const background = getComputedStyle(document.body).backgroundColor;
    const key = `${background}|${dark}`;
    if (!background || key === told) return;
    told = key;
    callShell("Set", background, dark);
  };
  tell();
  new MutationObserver(tell).observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
  if (/Android/i.test(navigator.userAgent)) {
    followScreenEdges((top, bottom, dark) => { if (!printingInLight()) callShell("Bars", top, bottom, dark); });
  }
}

import { hasDesktopMenuBar, packagedWithoutMenuBar } from "./desktopMenuCommands";

// In the Mac, Windows or Linux app's window a right press no screen takes opens a
// short menu — the page's own (desktopTextMenu.ts), or on a Mac the app's
// where the page draws none (desktop/text_menu_darwin.m) — and the press
// chooses the word under it, as a Mac's does (on Windows and Linux a misspelt word,
// for its corrections). The words chosen at that press draw no text toolbar under
// that menu, nor after it while they stay chosen: the next press or key is
// the person's again. A browser keeps its own menu's ways.

let chosen = false;
const watchers = new Set<() => void>();

function set(next: boolean) {
  if (chosen === next) return;
  chosen = next;
  for (const watch of watchers) watch();
}

/** Whether the words chosen now are the ones a right press chose for the app's menu. */
export function chosenByRightPress(): boolean {
  return chosen;
}

/** A right press the page's own text menu took (desktopTextMenu.ts), which no screen's listener here hears untaken. */
export function rightPressChose(): void {
  if (watchers.size) set(true);
}

/** Calls `watch` as a right press chooses words for the app's menu, or the person goes on; returns the way to stop. */
export function watchRightPressChoice(watch: () => void): () => void {
  if (!hasDesktopMenuBar() && !packagedWithoutMenuBar()) return () => undefined;
  if (!watchers.size) {
    window.addEventListener("contextmenu", rightPressed);
    window.addEventListener("pointerdown", goesOn, true);
    window.addEventListener("keydown", goesOn, true);
  }
  watchers.add(watch);
  return () => {
    watchers.delete(watch);
    if (watchers.size) return;
    window.removeEventListener("contextmenu", rightPressed);
    window.removeEventListener("pointerdown", goesOn, true);
    window.removeEventListener("keydown", goesOn, true);
  };
}

// Heard last, past every screen's own right press: one that opened its own menu has prevented it.
const rightPressed = (event: MouseEvent) => { if (!event.defaultPrevented) set(true); };
const goesOn = () => set(false);

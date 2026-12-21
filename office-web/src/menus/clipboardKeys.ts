// The keys that copy and cut in an engine's document, done as the menus' Copy and Cut are (useMenus.tsx): the
// words with their formatting beside them, as the original's keys put there. The engines' own web builds put the
// plain words alone, and the presentations' Cut nothing at all, having cut twice. And the keys that would change a
// presentation with nothing chosen in it: its engine goes on deleting and adding slides by them once the person has
// left the list of slides for the slide itself. And a presentation's Select all, which the engine leaves the browser
// to do as well where its canvas has the keys.
import type { Kind } from "../engine";
import { onMac } from "./keys";
import type { Here } from "./types";

/** What stands on the clipboard for what has no words — a shape, a chart —: the mark the presentations' engine knows its own copy by, and Leafen the word processor's (the Office Editor's pasting.js). */
export const wordless = "\u2060";

/** A range's words, tab and line apart, as a table, where the engine gives none (a range too large for it). */
export function tableOf(text: string): string {
  const shown = (words: string) => words.replace(/&/gu, "&amp;").replace(/</gu, "&lt;").replace(/>/gu, "&gt;");
  return `<table>${text.replace(/\n$/u, "").split("\n").map((row) => `<tr>${row.split("\t").map((cell) => `<td>${shown(cell)}</td>`).join("")}</tr>`).join("")}</table>`;
}

/**
 * Watches the keys; `here` is where the person is now, `copied` the menus' Copy and Cut, `unread` whether a key came
 * since `here` was read (here.ts watchHere). Answers how to stop.
 */
export function watchCopyKeys(kind: Kind, here: () => Here, copied: (cut: boolean) => void, unread: () => boolean = () => false): () => void {
  const isItsOwn = (target: EventTarget | null) => target instanceof Element && target.matches(".office-stage canvas, .office-stage > input");
  /** Ours to do, or nothing to do ("none"): with a caret alone, or nothing chosen on a slide, nothing is copied and the clipboard stays. Else the engine's: in one of its boxes, or the slides chosen down the side. */
  const ours = (): "copy" | "none" | false => {
    const { boxed, nothing, picked } = here();
    if (boxed) return false;
    if (nothing) return "none";
    return kind !== "pptx" || picked ? "copy" : false;
  };
  const key = (event: KeyboardEvent) => {
    const { code, key, shiftKey, altKey, metaKey, ctrlKey } = event;
    if (kind === "pptx" && ["Delete", "Backspace", "Enter"].includes(key) && isItsOwn(event.target)) {
      const { boxed, nothing, picked } = here();
      // Nothing chosen is known only as of a reading after the person's last key: one typed or a shape chosen by Tab
      // faster than that leaves it behind, and the key is the engine's then — its Enter going into the shape Tab chose,
      // or on to a new line.
      if (boxed || picked || !nothing || unread()) return;
      event.preventDefault();
      event.stopImmediatePropagation();
      return;
    }
    if (shiftKey || altKey || !(onMac ? metaKey && !ctrlKey : ctrlKey && !metaKey)) return;
    // Select all with the keys on a presentation's canvas: the engine picks the slide's shapes or the slides, and the
    // browser would pick the page's own words too, the menus' and the buttons', as the original's never does.
    if (kind === "pptx" && code === "KeyA" && event.target instanceof HTMLCanvasElement && isItsOwn(event.target)) return void event.preventDefault();
    if (!(/^[cx]$/iu.test(key) || code === "KeyC" || code === "KeyX") || !isItsOwn(event.target) || !ours()) return;
    // The engine cuts by the key too; the browser's own copy and cut events follow it all the same.
    event.stopImmediatePropagation();
  };
  const taken = (event: ClipboardEvent) => {
    const what = isItsOwn(event.target) && ours();
    if (!what) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    if (what === "copy") copied(event.type === "cut");
  };
  window.addEventListener("keydown", key, true);
  window.addEventListener("copy", taken, true);
  window.addEventListener("cut", taken, true);
  return () => {
    window.removeEventListener("keydown", key, true);
    window.removeEventListener("copy", taken, true);
    window.removeEventListener("cut", taken, true);
  };
}

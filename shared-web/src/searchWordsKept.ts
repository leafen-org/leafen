// A search field (type="search") empties itself at an Escape, by the browser's
// own hand and whoever the key is for: the Escape that lets go of a letter
// still being put together took every word written before it. So each page
// keeps that one from the browser, and the Escape some browsers send after it
// from the same press (endedWord). The input method has had it already, and an
// Escape pressed after it empties the field as before.
import { endedWord, imeComposing } from "./fieldKeyBoundary";

/** Keeps the words of every search field of a window from an input method's Escape, from now on. */
export function keepSearchWords(target: Window): void {
  target.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && (imeComposing(event) || endedWord(event)) && event.target instanceof HTMLInputElement && event.target.type === "search") event.preventDefault();
  }, true);
}

if (typeof window !== "undefined") keepSearchWords(window);

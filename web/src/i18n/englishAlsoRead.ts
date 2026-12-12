import i18next from "i18next";
import { useEffect, useSyncExternalStore } from "react";

// What a screen in another complete language still reads in English: the "/"
// menu finds a block by its English name and group too
// (blockDefinitionSearch.ts), a page's "…" its rows (menuEnglishNames.ts),
// a type search its property types (propertyTypes.ts) and the keyboard
// shortcuts window its rows (KeyboardShortcutsDialog). Each namespace is a small file of its own, so a
// page in Korean loads these alone, not English's whole catalog (i18n/index.ts).
export const englishAlsoRead = import.meta.glob<Record<string, unknown>>([
  "../locales/en/blockHandle.json", "../locales/en/blocks.json", "../locales/en/common.json",
  "../locales/en/keyboardShortcuts.json", "../locales/en/propertyTypes.json", "../locales/en/rowMenu.json", "../locales/en/slashMenu.json", "../locales/en/topBar.json",
], { import: "default" });

/**
 * Where those words stand: "missing" (asked for by nothing yet), "coming",
 * "here" (they, or English's whole catalog, are in i18next) or "failed" (their
 * files didn't come; asked for again by the next search that opens).
 */
export type EnglishAlsoRead = "missing" | "coming" | "here" | "failed";

let state: EnglishAlsoRead = "missing";
let coming: Promise<void> | null = null;
const listeners = new Set<() => void>();

function become(next: EnglishAlsoRead) {
  if (state === next || state === "here") return;
  state = next;
  for (const listener of [...listeners]) listener();
}

/** English's whole catalog is in i18next: a screen in English, or in a language that falls back to it. */
export function englishAllHere() {
  become("here");
}

/**
 * Fetches those words once and adds them to i18next. The page fetches them
 * ahead once its start has settled; a search that reads them asks for them
 * now (useEnglishAlsoRead).
 */
export function loadEnglishAlsoRead(): Promise<void> {
  if (state === "here") return Promise.resolve();
  coming ??= Promise.all(Object.entries(englishAlsoRead).map(async ([path, load]) => {
    const namespace = /\/([^/]+)\.json$/u.exec(path)?.[1] ?? "";
    i18next.addResourceBundle("en", namespace, await load(), true, true);
  })).then(() => become("here"), () => { coming = null; become("failed"); });
  become("coming");
  return coming;
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

const snapshot = () => state;

/**
 * Where English's words stand for a search that reads them, drawing its
 * screen again as they come; asked for once `asks` (a menu's search typed in,
 * or the "/" menu open). Opened before the page's start has settled —
 * "/image" typed right after a new page's title takes Enter, its write
 * keeping the start busy — the search asks for them at once rather than
 * finding nothing by an English word until they come ahead: "image" finds
 * 이미지 at once.
 */
export function useEnglishAlsoRead(asks = true): EnglishAlsoRead {
  const now = useSyncExternalStore(subscribe, snapshot, snapshot);
  useEffect(() => {
    if (asks && (state === "missing" || state === "failed")) void loadEnglishAlsoRead();
  }, [asks]);
  return now;
}

/** Whether a search may still find more by an English word: its words not here, nor given up on. */
export function englishAlsoReadComing(words: EnglishAlsoRead) {
  return words === "missing" || words === "coming";
}

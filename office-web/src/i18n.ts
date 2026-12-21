// The office's words, as the server's documents keep theirs: a bundle a
// service in locales/<language>/<bundle>.json — the office's is "office" —
// so an app that carries the office takes its words and no one else's.
// English comes with the screens, as what any word falls back to; another
// language's words are fetched as the person's page starts, theirs alone.
import { useEffect, useState } from "react";
import en from "./locales/en/office.json";

export type MessageKey = keyof typeof en;
type Words = Partial<Record<MessageKey, string>>;

const bundles = import.meta.glob<{ default: Words }>(["./locales/*/office.json", "!./locales/en/office.json"]);
const pathOf = (language: string) => `./locales/${language}/office.json`;
/** The words here, by the language of their bundle. */
const held: Record<string, Words> = { en };

let current: Words | null = null;
// The bundle `current` is, "" before the first: what a screen's words outside the page, as its tab's title, follow.
let currentBundle = "";

/** The bundle a language is spoken from: its own, its plain language's, or English. */
const bundleOf = (language: string): string => [language, language.toLowerCase().split("-")[0]].find((each) => pathOf(each) in bundles) ?? "en";

/**
 * Takes the language the screens speak, as resolved from the account: false
 * until the first one's words are here. One chosen later takes the place of
 * the one before once its words have come, what is open staying as it is.
 */
export function useLanguage(language: string): boolean {
  const bundle = bundleOf(language);
  const [, setCome] = useState("");
  const drawnIn = held[bundle];
  if (drawnIn) (current = drawnIn), (currentBundle = bundle);
  useEffect(() => {
    // Come since the screen was drawn, as one asked ahead does (wordsAhead): the screen is drawn again in them.
    if (held[bundle]) return void (drawnIn || setCome(bundle));
    let live = true;
    bundles[pathOf(bundle)]()
      // Words that can't be had are said in English, till the page opens again.
      .then((words) => words.default, () => en)
      .then((words) => {
        held[bundle] = words;
        if (live) setCome(bundle);
      });
    return () => {
      live = false;
    };
  }, [bundle]);
  return current !== null;
}

/** Has a language's words come ahead of the screens' first asking for them (begin.ts): one asking, as the screens' own. */
export function wordsAhead(language: string): void {
  const bundle = bundleOf(language);
  if (held[bundle]) return;
  void bundles[pathOf(bundle)]().then((words) => (held[bundle] ??= words.default), () => undefined);
}

/** The language the screens' words are in now, as its bundle's name: it changes once a newly chosen one's words have come. */
export const spokenBundle = (): string => currentBundle;

/** A message in the screens' language, its {names} filled in. */
export function t(key: MessageKey, values: Record<string, string | number> = {}): string {
  const text = current?.[key] ?? en[key];
  return text.replace(/\{(\w+)\}/g, (whole, name: string) => (name in values ? String(values[name]) : whole));
}

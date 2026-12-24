// The office's words, as the server's documents keep theirs: a bundle a
// service in locales/<language>/<bundle>.json — the office's is "office" —
// so an app that carries the office takes its words and no one else's.
// English comes with the screens, as what any word falls back to; another
// language's words are fetched as the person's page starts, theirs alone.
// A line that counts has a form a key (countedWords.ts) and is asked for by
// its line, with `count`.
import { useEffect, useState } from "react";
import { lineWords, numberText, valueInLine, type AskedWith, type LineOf } from "@leafen/shared-web/countedWords";
import { readWriting } from "@leafen/shared-web/languageWriting";
import en from "./locales/en/office.json";

export type MessageKey = LineOf<keyof typeof en>;
type Words = Partial<Record<string, string>>;

const bundles = import.meta.glob<{ default: Words }>(["./locales/*/office.json", "!./locales/en/office.json"]);
const pathOf = (language: string) => `./locales/${language}/office.json`;
/** A language's words, once the browser writes its days and numbers too (languageWriting.ts). */
const wordsOf = (bundle: string) => Promise.all([bundles[pathOf(bundle)](), readWriting(bundle)]).then(([words]) => words.default);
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
    wordsOf(bundle)
      // Words that can't be had are said in English, till the page opens again.
      .catch(() => en)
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
  void wordsOf(bundle).then((words) => (held[bundle] ??= words), () => undefined);
}

/** The language the screens' words are in now, as its bundle's name: it changes once a newly chosen one's words have come. */
export const spokenBundle = (): string => currentBundle;

/** A number as the screens' words write it. */
export const formatNumber = (value: number, options?: Intl.NumberFormatOptions): string => numberText(value, currentBundle || "en", options);

/** A message in the screens' language, its {names} filled in; one kept as a name goes through asName (countedWords.ts). */
export function t<Line extends MessageKey>(line: Line, ...[values = {}]: AskedWith<keyof typeof en, Line>): string {
  const bundle = currentBundle || "en";
  return lineWords(current ?? en, en, bundle, line, values.count)
    .replace(/\{(\w+)\}/g, (whole, name: string) => valueInLine(values, name, bundle) ?? whole);
}

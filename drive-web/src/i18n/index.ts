// The drive's words in the language the person's account asks for, English
// when the drive has none in it: Korean and English are written with the
// screens, the other languages by Leafen's translation work.
// The words live as the server's documents keep theirs, a bundle a service
// in locales/<language>/<bundle>.json — the drive's is "drive" — so an app
// that carries the drive takes the drive's words and no one else's.
// English comes with the screens, as what any word falls back to; another
// language's words are fetched as the person's page starts, theirs alone.
// A line that counts has a form a key (countedWords.ts) and is asked for by
// its line, with `count`.
import { useEffect, useState } from "react";
import { lineWords, numberText, valueInLine, type AskedWith, type LineOf } from "@leafen/shared-web/countedWords";
import { readWriting } from "@leafen/shared-web/languageWriting";
import { toldTogether } from "@leafen/shared-web/sentenceGap";
import en from "../locales/en/drive.json";

export type MessageKey = LineOf<keyof typeof en>;
type Words = Partial<Record<string, string>>;

const bundles = import.meta.glob<{ default: Words }>(["../locales/*/drive.json", "!../locales/en/drive.json"]);
const pathOf = (language: string) => `../locales/${language}/drive.json`;
/** The words here, by the language of their bundle. */
const held: Record<string, Words> = { en };

let current: Words | null = null;
let currentLanguage = "en";
let currentBundle = "en";

/** The bundle a language is spoken from: its own, its plain language's, or English. */
const bundleOf = (language: string): string => [language, language.toLowerCase().split("-")[0]].find((each) => pathOf(each) in bundles) ?? "en";

/**
 * Takes the language the screens speak, as resolved from the account:
 * false until the first one's words are here. One chosen later takes the
 * place of the one before once its words have come.
 */
export function useLanguage(language: string): boolean {
  const bundle = bundleOf(language);
  const [, setCome] = useState("");
  if (held[bundle]) {
    current = held[bundle];
    currentLanguage = language;
    currentBundle = bundle;
  }
  useEffect(() => {
    if (held[bundle]) return;
    let live = true;
    // The browser writes the language's days and numbers by then too (languageWriting.ts).
    Promise.all([bundles[pathOf(bundle)](), readWriting(bundle)])
      // Words that can't be had are said in English, till the page opens again.
      .then(([words]) => words.default, () => en)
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

/** The language the screens speak. */
export function language(): string {
  return currentLanguage;
}

/** What is told one after another, as one line in the screens' language, those left out aside. */
export const sentences = (parts: readonly (string | false | null | undefined)[]): string => toldTogether(parts, (line) => t("app.sentenceEnd", { line }));

/** A number as the screens' language writes it. */
export const formatNumber = (value: number, options?: Intl.NumberFormatOptions): string => numberText(value, currentLanguage, options);

/** A message in the screens' language, its {names} filled in; one kept as a name goes through asName (countedWords.ts). */
export function t<Line extends MessageKey>(line: Line, ...[values = {}]: AskedWith<keyof typeof en, Line>): string {
  return lineWords(current ?? en, en, currentBundle, line, values.count)
    .replace(/\{(\w+)\}/g, (whole, name: string) => valueInLine(values, name, currentLanguage) ?? whole);
}

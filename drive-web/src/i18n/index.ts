// The drive's words in the language the person's account asks for, English
// when the drive has none in it: Korean and English are written with the
// screens, the other languages by Leafen's translation work.
// The words live as the server's documents keep theirs, a bundle a service
// in locales/<language>/<bundle>.json — the drive's is "drive" — so an app
// that carries the drive takes the drive's words and no one else's.
// English comes with the screens, as what any word falls back to; another
// language's words are fetched as the person's page starts, theirs alone.
import { useEffect, useState } from "react";
import en from "../locales/en/drive.json";

export type MessageKey = keyof typeof en;
type Words = Partial<Record<MessageKey, string>>;

const bundles = import.meta.glob<{ default: Words }>(["../locales/*/drive.json", "!../locales/en/drive.json"]);
const pathOf = (language: string) => `../locales/${language}/drive.json`;
/** The words here, by the language of their bundle. */
const held: Record<string, Words> = { en };

let current: Words | null = null;
let currentLanguage = "en";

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
  }
  useEffect(() => {
    if (held[bundle]) return;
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

/** The language the screens speak. */
export function language(): string {
  return currentLanguage;
}

/** A message in the screens' language, its {names} filled in. */
export function t(key: MessageKey, values: Record<string, string | number> = {}): string {
  const text = current?.[key] ?? en[key];
  return text.replace(/\{(\w+)\}/g, (whole, name: string) => (name in values ? String(values[name]) : whole));
}

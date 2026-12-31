// The shared layer's own words (locales/<language>/<part>.json), for the
// parts it draws itself on every app's screens: English the source every
// other language follows, a language without its bundle reading its base's,
// else English.
import { loadSession } from "./authSessionStore";
import { readAsSaid } from "./countedWords";
import { waysIn } from "./waysWhole/ways";
import { currentLanguagePreference, resolvedLanguageForPreference } from "./languages";

/** The language the words are read in: the one given, else the one the page reads in for the person signed in — theirs as this browser last read it, the phone app's its device's (languages.ts). */
export function languageRead(language?: string): string {
  return language || resolvedLanguageForPreference(currentLanguagePreference(loadSession()?.user.id ?? ""));
}

/** A part's words by language, from its bundles (import.meta.glob of its file in every language) and its English ones. */
export function wordsFrom<Words extends Record<string, string>>(
  bundles: Record<string, { default: Partial<Record<keyof Words, string>> }>, en: Words,
): (language: string) => (word: keyof Words) => string {
  const catalogs: Record<string, Partial<Record<keyof Words, string>>> = {};
  for (const [path, bundle] of Object.entries(bundles)) {
    const language = /\/locales\/([^/]+)\/[^/]+\.json$/u.exec(path)?.[1];
    if (language) catalogs[language] = bundle.default;
  }
  return (language) => {
    const catalog = catalogs[language] ?? catalogs[language.split("-")[0]] ?? en;
    waysIn(catalog);
    return (word) => readAsSaid(catalog[word] ?? en[word] ?? "", language);
  };
}

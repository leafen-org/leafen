// The messenger's words, the same as Slack's in each language (the messenger
// reads as Slack does, translations included), one bundle a language:
// locales/<language>/messenger.json, the messenger's own — its screens never
// load another service's words, so an app carrying only the messenger
// carries only these. English is the source every other language follows;
// a language without its bundle reads English. A language is fetched as it is
// spoken (readWords), one at a time: the bundles are most of the words an app
// in many languages has, and a person reads one.
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { currentLanguagePreference, resolvedLanguageForPreference } from "@leafen/shared-web/languages";

import en from "./locales/en/messenger.json";

export type Word = keyof typeof en;
/** Whether a word is one of the messenger's. */
export const isWord = (word: string): word is Word => Object.hasOwn(en, word);
type Catalog = { [K in Word]: string };

const bundles = import.meta.glob<Partial<Catalog>>(["./locales/*/messenger.json", "!./locales/en/messenger.json"], { import: "default" });
const readers: Record<string, () => Promise<Partial<Catalog>>> = {};
for (const [path, read] of Object.entries(bundles)) {
  const language = /\.\/locales\/([^/]+)\/messenger\.json$/.exec(path)?.[1];
  if (language) readers[language] = read;
}
const catalogs: Record<string, Partial<Catalog>> = { en };
const has = (language: string) => language === "en" || language in readers;

/** The messenger's language for one a person reads: its bundle's, else its
 * base's, else English. */
export function messengerLanguageOf(language: string): string {
  if (has(language)) return language;
  const base = language.split("-")[0];
  return has(base) ? base : "en";
}

/** Fetches a language's words, so words() speaks it; whether it does. One
 * that doesn't come is asked for once more, and English is spoken meanwhile. */
export async function readWords(language: string): Promise<boolean> {
  for (let tries = 0; !catalogs[language] && tries < 2; tries++) {
    if (tries) await new Promise((later) => setTimeout(later, 800));
    const read = await readers[language]?.().catch(() => null);
    if (read) catalogs[language] = read;
  }
  return Boolean(catalogs[language]);
}

/** The language the messenger reads in: the one the person chose for Leafen
 * as this browser last read it (useAccountLanguage.ts follows the account),
 * else the device's. */
export function messengerLanguage(userId = loadSession()?.user.id ?? ""): string {
  return messengerLanguageOf(resolvedLanguageForPreference(currentLanguagePreference(userId)));
}

/** A word in the messenger's language, its {names} filled in; a word its
 * bundle lacks reads in English. */
export function words(language = messengerLanguage()) {
  const catalog = catalogs[language] ?? en;
  return (word: Word, fill: Record<string, string | number> = {}) =>
    (catalog[word] ?? en[word]).replace(/\{(\w+)\}(가(?= ))?/g, (whole, name: string, after = "") =>
      name in fill ? `${fill[name]}${after && closed(String(fill[name])) ? "이" : after}` : whole);
}

// Whether a word ends in a Hangul syllable closed by a consonant, after which
// Korean says 이 for 가.
function closed(word: string): boolean {
  const last = word.charCodeAt(word.length - 1) - 0xac00;
  return last >= 0 && last < 11172 && last % 28 !== 0;
}

export type Words = ReturnType<typeof words>;

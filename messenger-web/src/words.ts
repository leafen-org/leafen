// The messenger's words, one bundle a language:
// locales/<language>/messenger.json, the messenger's own — its screens never
// load another service's words, so an app carrying only the messenger carries
// only these. English is the source every other language follows; a language
// without its bundle reads English. A language is fetched as it is spoken
// (readWords), one at a time: the bundles are most of the words an app in many
// languages has, and a person reads one.
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { heldApart, lineWords, numberText, valueText, type AskedWith, type LineOf } from "@leafen/shared-web/countedWords";
import { readWriting } from "@leafen/shared-web/languageWriting";
import { currentLanguagePreference, documentDirectionForLanguage, resolvedLanguageForPreference } from "@leafen/shared-web/languages";
import { toldTogether } from "@leafen/shared-web/sentenceGap";

import en from "./locales/en/messenger.json";

/** The messenger's words as its screens ask for them: one that counts has a
 * form a key (countedWords.ts), and is asked for by its line, with `count`. */
export type Word = LineOf<keyof typeof en>;
/** Whether a word is one of the messenger's. */
export const isWord = (word: string): word is Word => Object.hasOwn(en, word);
type Catalog = Record<string, string>;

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
 * that doesn't come is asked for once more, and English is spoken meanwhile.
 * The browser writes its days and numbers by then too (languageWriting.ts). */
export async function readWords(language: string): Promise<boolean> {
  const writing = readWriting(language);
  for (let tries = 0; !catalogs[language] && tries < 2; tries++) {
    if (tries) await new Promise((later) => setTimeout(later, 800));
    const read = await readers[language]?.().catch(() => null);
    if (read) catalogs[language] = read;
  }
  await writing;
  return Boolean(catalogs[language]);
}

/** The language the messenger reads in: the one the person chose for Leafen
 * as this browser last read it (useAccountLanguage.ts follows the account),
 * else the device's. */
export function messengerLanguage(userId = loadSession()?.user.id ?? ""): string {
  return messengerLanguageOf(resolvedLanguageForPreference(currentLanguagePreference(userId)));
}

/** A word in the messenger's language, its {names} filled in; a word its
 * bundle lacks reads in English. In a language read from the right, a name put
 * into a line reads its own way there, its "#" or "@" with it, and so does a
 * line in English among its own (heldApart). */
export function words(language = messengerLanguage()) {
  const catalog = catalogs[language] ?? en;
  const spoken = catalogs[language] ? language : "en";
  const fromRight = documentDirectionForLanguage(spoken) === "rtl";
  return <Line extends Word>(word: Line, ...[fill = {}]: AskedWith<keyof typeof en, Line>) => {
    const line = lineWords(catalog, en, spoken, word, fill.count).replace(/([#@]?)\{(\w+)\}(가(?= ))?/g, (whole, sign: string, name: string, after = "") => {
      const value = valueText(fill, name, spoken);
      if (value === undefined) return whole;
      return `${fromRight ? heldApart(`${sign}${value}`) : `${sign}${value}`}${after && closed(value) ? "이" : after}`;
    });
    // Words of several lines are a page's or a message's, not a line of the screen's.
    return fromRight && !line.includes("\n") && lineWords(catalog, {}, spoken, word, fill.count) === word ? `\u2068${line}\u2069` : line;
  };
}

/** A name as a line of the messenger's holds it, among others or beside a note (namesSaid.ts). */
export const inLine = (name: string): string => (documentDirectionForLanguage(messengerLanguage()) === "rtl" ? heldApart(name) : name);

export { asName } from "@leafen/shared-web/countedWords";

/** What is told one after another, as one line in the messenger's language, those left out aside. */
export const sentences = (t: Words, parts: readonly (string | false | null | undefined)[]): string => toldTogether(parts, (line) => t("sentenceEnd", { line }));

/** A number as the messenger's words write it. */
export const formatNumber = (value: number, options?: Intl.NumberFormatOptions): string => numberText(value, messengerLanguage(), options);

// Whether a word ends in a Hangul syllable closed by a consonant, after which
// Korean says 이 for 가.
function closed(word: string): boolean {
  const last = word.charCodeAt(word.length - 1) - 0xac00;
  return last >= 0 && last < 11172 && last % 28 !== 0;
}

export type Words = ReturnType<typeof words>;

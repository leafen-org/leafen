// The frame's words, one bundle a language: locales/<language>/platform.json,
// a section a screen (main, allow, asks, seat, uses, admin). English is the
// source every other language follows and comes with the frame; a language
// without its bundle, or a word its bundle lacks, reads English. A person
// reads one language, so theirs alone is fetched, before the first words are
// drawn (readWords). A word names what fills it in braces: {app}, the app's
// name.
import { heldApart, readAsSaid } from "@leafen/shared-web/countedWords";
import { filledLine } from "@leafen/shared-web/koreanParticles";
import { resolveSupportedLanguage } from "@leafen/shared-web/languages";
import { languageWritten, readWriting } from "@leafen/shared-web/languageWriting";
import { readsFromRight } from "@leafen/shared-web/readingSides";
import { waysIn } from "@leafen/shared-web/waysWhole/ways";
import en from "./locales/en/platform.json";
import { currentTheme } from "./theme";

type Catalog = typeof en;
export type Section = keyof Catalog;
type Words = Partial<{ [S in Section]: Partial<Catalog[S]> }>;

const bundles = import.meta.glob<Words>(["./locales/*/platform.json", "!./locales/en/platform.json"], { import: "default" });
const pathOf = (language: string) => `./locales/${language}/platform.json`;
const catalogs: Record<string, Words> = { en };
waysIn(en);

/** The language the frame has words in for one a person reads, or a guest's browser names ("zh-TW" is zh-Hant): Leafen's, else English. */
function spoken(language: string): string {
  const read = resolveSupportedLanguage([language]);
  return pathOf(read) in bundles ? read : "en";
}

/**
 * Fetches a language's words, for wordsIn to answer in it, and has the
 * browser write its days and numbers (languageWriting.ts). Ones that don't
 * come are asked for once more, and English is read without them.
 */
export async function readWords(language: string): Promise<void> {
  const own = spoken(language);
  const writing = readWriting(own);
  for (let tries = 0; !catalogs[own] && tries < 2; tries += 1) {
    if (tries) await new Promise((later) => window.setTimeout(later, 800));
    const read = await bundles[pathOf(own)]?.().catch(() => undefined);
    if (read) catalogs[own] = Object.fromEntries(Object.entries(read).map(([section, words]) => [section,
      Object.fromEntries(Object.entries(words).map(([word, line]) => [word, readAsSaid(line, own)]))])) as Words;
    waysIn(read);
  }
  await writing;
}

/**
 * What an app's screen is told of where it is, whoever is at it: with the look it is drawn in now (theme.ts; a page's
 * own in a place of a page), and with how its language is written where this browser can't (internal/appframe language.go).
 */
export function contextSaid(context: object | undefined): object {
  return { leafen: "context", theme: currentTheme(), ...context, writing: languageWritten((context as { language?: string } | undefined)?.language ?? "en") };
}

/** A screen's words in a language, once they are read (readWords), each lacking one in English. */
export function wordsIn<S extends Section>(language: string, section: S): Catalog[S] {
  return { ...en[section], ...catalogs[spoken(language)]?.[section] } as Catalog[S];
}

/** A word with the app's name in it. */
export function withApp(word: string, app: string): string {
  return withNames(word, { app });
}

/** A word with names in it, each set apart where the screen reads from the right: an app's "Notes (v2)" keeps its brackets there. */
export function withNames(word: string, names: Record<string, string>): string {
  return filledLine(word, (key) => names[key] === undefined ? undefined : readsFromRight() ? heldApart(names[key]) : names[key]);
}

/** The line that says how many people a press asks again whether to allow an app (internal/platform/asks_again.go), in the words of the window it is in; none for no one. */
export const asksAgainSaid = (text: { asksAgain: string; asksAgainOne: string }, people: number | undefined, language: string): string[] =>
  people ? [people === 1 ? text.asksAgainOne : withNames(text.asksAgain, { people: people.toLocaleString(language) })] : [];

/** A refusal's words by its code, where the screen has some. */
export function refusalIn(words: object, code: string): string | undefined {
  return (words as Record<string, string>)[`refusals.${code}`];
}

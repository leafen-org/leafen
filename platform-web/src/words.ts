// The frame's words, one bundle a language: locales/<language>/platform.json,
// a section a screen (main, allow, asks, seat, uses, admin). English is the
// source every other language follows and comes with the frame; a language
// without its bundle, or a word its bundle lacks, reads English. A person
// reads one language, so theirs alone is fetched, before the first words are
// drawn (readWords). A word names what fills it in braces: {app}, the app's
// name.
import en from "./locales/en/platform.json";

type Catalog = typeof en;
export type Section = keyof Catalog;
type Words = Partial<{ [S in Section]: Partial<Catalog[S]> }>;

const bundles = import.meta.glob<Words>(["./locales/*/platform.json", "!./locales/en/platform.json"], { import: "default" });
const pathOf = (language: string) => `./locales/${language}/platform.json`;
const catalogs: Record<string, Words> = { en };

/** The language the frame has words in for one a person reads: its own, else its base language's, else English. */
function spoken(language: string): string {
  const base = language.split("-")[0] ?? "";
  return pathOf(language) in bundles ? language : pathOf(base) in bundles ? base : "en";
}

/**
 * Fetches a language's words, for wordsIn to answer in it. Ones that don't
 * come are asked for once more, and English is read without them.
 */
export async function readWords(language: string): Promise<void> {
  const own = spoken(language);
  for (let tries = 0; !catalogs[own] && tries < 2; tries += 1) {
    if (tries) await new Promise((later) => window.setTimeout(later, 800));
    const read = await bundles[pathOf(own)]?.().catch(() => undefined);
    if (read) catalogs[own] = read;
  }
}

/** A screen's words in a language, once they are read (readWords), each lacking one in English. */
export function wordsIn<S extends Section>(language: string, section: S): Catalog[S] {
  return { ...en[section], ...catalogs[spoken(language)]?.[section] } as Catalog[S];
}

/** A word with the app's name in it. */
export function withApp(word: string, app: string): string {
  return word.replaceAll("{app}", app);
}

/** A refusal's words by its code, where the screen has some. */
export function refusalIn(words: object, code: string): string | undefined {
  return (words as Record<string, string>)[`refusals.${code}`];
}

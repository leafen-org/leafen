// An app's screen reads its words through the page around it: a JSON file a
// language under the app's ui/locales/, named by Leafen's language codes,
// English's (en.json) standing in for a word or a language the app lacks.
// The screen's frame may ask for nothing itself (internal/platform/screens.go),
// so this page reads the files, from the app's own folder at the address its
// person opens it by, and hands the screen both: the SDK's words() picks each
// word from them (sdk/platform/ui/leafen.js).
import { documentDirectionForLanguage, resolveSupportedLanguage } from "@leafen/shared-web/languages";
import { serverPath } from "@leafen/shared-web/serverOrigin";

type Table = Record<string, unknown>;

/** What the screen is told: the language its words are in, its direction, that language's file and English's. */
export type ScreenWords = { ok: true; language: string; dir: "ltr" | "rtl"; words: Table; english: Table };

/**
 * The app's words in a language — a person's, or a browser's such as
 * "ja-JP", read as the language of Leafen's it is. has says which of the
 * app's files there are, where the page knows; a file the app lacks, or one
 * that isn't a JSON object, is none.
 */
export async function readScreenWords(folder: string, language: string, has?: (file: string) => boolean): Promise<ScreenWords> {
  const base = new URL(serverPath(folder), window.location.href);
  const read = async (code: string): Promise<Table | null> => {
    const file = `locales/${code}.json`;
    if (has && !has(file)) return null;
    try {
      // The file's address carries what opens it to this person; it needs no sign-in.
      const response = await fetch(new URL(file, base), { credentials: "omit" });
      if (!response.ok) return null;
      const table = (await response.json()) as unknown;
      return table !== null && typeof table === "object" && !Array.isArray(table) ? (table as Table) : null;
    } catch {
      return null;
    }
  };
  const wanted = resolveSupportedLanguage([language]);
  const [own, english] = await Promise.all([wanted === "en" ? null : read(wanted), read("en")]);
  const shown = own ? wanted : "en";
  return { ok: true, language: shown, dir: documentDirectionForLanguage(shown), words: own ?? english ?? {}, english: english ?? {} };
}

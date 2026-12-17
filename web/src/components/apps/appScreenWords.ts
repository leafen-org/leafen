// A page plugin's screen reads its words through Leafen's window, as an app
// on the app platform does through its page (platform-web/src/screenWords.ts):
// a JSON file a language under the app's ui/locales/, named by Leafen's
// language codes, English's (en.json) standing in for a word or a language
// the app lacks. The window reads both from the app's own files at the
// address its frame opened (/apps-frame/<ticket>/…) and hands them over; the
// SDK's words() picks each word from them (sdk/app/src/index.ts).
import { documentDirectionForLanguage, resolveSupportedLanguage } from "@/i18n/languages";
import { serverPath } from "@/lib/serverOrigin";

type Table = Record<string, unknown>;

/** The app's words in a language, a person's or a browser's ("ja-JP" reads as Leafen's "ja"); a file it lacks is none. */
export async function readAppScreenWords(frameUrl: string, language: string) {
  const root = /^\/apps-frame\/[^/]+\//u.exec(new URL(serverPath(frameUrl), window.location.href).pathname)?.[0];
  const read = async (code: string): Promise<Table | null> => {
    if (!root) return null;
    try {
      // The address carries what opens the app's files; it needs no sign-in.
      const response = await fetch(serverPath(`${root}ui/locales/${code}.json`), { credentials: "omit" });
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
  return { language: shown, dir: documentDirectionForLanguage(shown), words: own ?? english ?? {}, english: english ?? {} };
}

// An app's screen reads its words through the page around it: a JSON file a
// language under the app's ui/locales/, named by Leafen's language codes,
// English's (en.json) standing in for a word or a language the app lacks.
// The screen's frame has no origin and may ask for nothing itself, so the
// page around it reads the files, from the app's own folder at the address
// its person opens it by, and hands the screen both: the app's words() picks
// each word from them (sdk/platform/ui/leafen.js; a page plugin's,
// sdk/app/src/index.ts).
//
// A file the app has and that doesn't come isn't one it lacks: the screen
// would keep to English, or to the names of its words, for as long as it is
// open. It is asked for again till it comes (serverBack.ts), and only then is
// the screen answered.
import { documentDirectionForLanguage, resolveSupportedLanguage } from "./languages";
import { answerInTime, askAgain, standingBy } from "./serverBack";
import { serverPath } from "./serverOrigin";

type Table = Record<string, unknown>;

/** What a screen is told: the language its words are in, its direction, that language's file and English's. */
export type AppWords = { language: string; dir: "ltr" | "rtl"; words: Table; english: Table };

export type Reading = {
  /** Which of the app's files there are, where the page knows. */
  has?: (file: string) => boolean;
  /** Told each time a file didn't come, the one at `file`, and how often it was tried by then: `now` asks at once. */
  late?: (tries: number, now: () => void, file: string) => void;
  /** The screen is gone. */
  signal?: AbortSignal;
};

/** A file of words as the server has it: null for one it hasn't, or that isn't a JSON object; undefined for one that didn't come. */
async function read(address: URL): Promise<Table | null | undefined> {
  // The file's address carries what opens it to this person; it needs no sign-in.
  const answer = await fetch(address, { credentials: "omit", signal: answerInTime() }).catch(() => undefined);
  if (!answer) return undefined;
  if (!answer.ok) return standingBy(answer.status) === "away" ? undefined : null;
  const text = await answer.text().catch(() => undefined);
  if (text === undefined) return undefined;
  try {
    const table = JSON.parse(text) as unknown;
    return table !== null && typeof table === "object" && !Array.isArray(table) ? (table as Table) : null;
  } catch {
    return null;
  }
}

/** The files as they come, however long that is. */
async function come(files: (URL | null)[], { late, signal }: Reading): Promise<(Table | null)[]> {
  const tables = await Promise.all(files.map((file) => file && read(file)));
  if (!tables.includes(undefined)) return tables as (Table | null)[];
  return new Promise((done) => {
    let tries = 1;
    const says = () => late?.(tries, asking.now, String(files[tables.indexOf(undefined)]));
    const asking = askAgain(async () => {
      await Promise.all(files.map(async (file, index) => { if (file && tables[index] === undefined) tables[index] = await read(file); }));
      if (tables.includes(undefined)) {
        tries += 1;
        says();
        return false;
      }
      done(tables as (Table | null)[]);
      return true;
    });
    signal?.addEventListener("abort", asking.stop, { once: true });
    says();
  });
}

/**
 * The app's words in a language — a person's, or a browser's such as "ja-JP",
 * read as the language of Leafen's it is — from its folder ui/. Answered once
 * the files the app has of them have come, never while `signal` is over.
 */
export async function readAppWords(folder: string, language: string, reading: Reading = {}): Promise<AppWords> {
  const base = new URL(serverPath(folder), window.location.href);
  const file = (code: string) => {
    const name = `locales/${code}.json`;
    return reading.has && !reading.has(name) ? null : new URL(name, base);
  };
  const wanted = resolveSupportedLanguage([language]);
  const [own, english] = await come([wanted === "en" ? null : file(wanted), file("en")], reading);
  const shown = own ? wanted : "en";
  return { language: shown, dir: documentDirectionForLanguage(shown), words: own ?? english ?? {}, english: english ?? {} };
}

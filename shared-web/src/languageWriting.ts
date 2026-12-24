// How a date, a time, how long ago, a list and a number are written in the languages some browsers hold nothing of.
// The screens ask the browser's Intl for all of it, in the language they speak. Chrome has none of five of theirs and
// answered in its own language — "12월 23일" on a Khmer screen in a Korean Chrome —, and of four only the shell, which
// names a month "M12". For such a language Intl answers from a table of it instead (languageAnswers.js): the table is
// in languageWriting/, written by scripts/generate-language-writing.mjs from the Unicode CLDR, as a browser that holds
// the language has it. A browser that holds the language is left alone, and so is any other language in it.
//
// Every service's screens and the pages' have it by one call, as they take in a language's words (readWriting): what
// they ask Intl for, wherever they do, needs nothing said of it. An app's frame is handed the table with its context
// (languageWritten).
import { lacksLanguage, languageWritten, writeLanguage, type Writing } from "./languageAnswers.js";

export { languageWritten };

const tables = import.meta.glob<Writing>(["./languageWriting/*.json", "!./languageWriting/manifest.json"], { import: "default" });

/** Has Intl write a language the browser doesn't hold, from now on: waited for before the first words in it are shown. */
export async function readWriting(language: string): Promise<void> {
  const own = language.toLowerCase().split(/[-_]/u)[0]!;
  const read = tables[`./languageWriting/${own}.json`];
  if (!read || languageWritten(own) || !lacksLanguage(own)) return;
  writeLanguage(own, await read().catch(() => null));
}

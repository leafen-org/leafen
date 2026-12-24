// The picture a Word file keeps a date in ("dd/MM/yyyy", its w:dateFormat):
// a date put in at the caret, a date's chip and a table's column of dates. It
// is read by Word and by the editor's engine and never shown to anyone, so it
// isn't among the screens' words, where a translation that writes the year's
// letter in its own language ("dd/MM/aaaa") puts that letter in the document:
// it is made of the browser's own data on how the language writes a day.
import { spokenBundle } from "../i18n";
import { dayParts } from "./localesUnheld";
import { directions } from "./sheetLocale";

/** The picture where it isn't known how a language writes a day: read the same everywhere. */
const plain = "yyyy-MM-dd";
const made = new Map<string, string>();

/** What stands between a date's numbers: marks as they are, words in the quotes a picture keeps them in. */
const between = (words: string) => {
  const said = words.replace(directions, "").replace(/\s/gu, " ").replace(/["\\]/gu, "");
  return said.replace(/[^ .,/:-](?:.*[^ ])?/u, (word) => `'${word.replaceAll("'", "''")}'`);
};

function pictureOf(language: string): string {
  const said = (dayParts(language) ?? []).map(({ type, value }) => {
    const two = value.length > 1;
    if (type === "year") return "yyyy";
    if (type === "month" && /^\d+$/u.test(value)) return two ? "MM" : "M";
    if (type === "day") return two ? "dd" : "d";
    return type === "literal" ? between(value) : null;
  });
  return !said.length || said.includes(null) ? plain : said.join("");
}

/** The picture of a day in numbers, its year in four digits, as the screens' language writes it. */
export function dateFormat(language = spokenBundle() || "en"): string {
  const kept = made.get(language) ?? pictureOf(language);
  made.set(language, kept);
  return kept;
}

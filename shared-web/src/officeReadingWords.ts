// The words the office's light view shows with a workbook or a presentation it draws to read — the line that a sheet's
// cell is read in, its tabs' arrows, why one can't be shown — in the language of the screen it is drawn on: the office's, the
// drive's preview or the messenger's, which all draw with the office's one reading module (office-web read.ts). They are
// the pages' preview's own words. A language's come as it is first read in; English is here.
// So are the words on what whoever made a Hangul file holds back of it.
import type { HangulHeld } from "./hangulShut";
import en from "./locales/en/officeReading.json";

type Words = typeof en;
const bundles = import.meta.glob<{ default: Partial<Words> }>(["./locales/*/officeReading.json", "!./locales/en/officeReading.json"]);

/** The light view's words in a language, else its plain language's, English for each it hasn't. */
export async function officeReadingWords(language: string): Promise<Words> {
  const bundle = [language, language.split("-")[0]].map((each) => bundles[`./locales/${each}/officeReading.json`]).find(Boolean);
  return { ...en, ...(await bundle?.().then((words) => words.default, () => ({}))) };
}

/**
 * What a Hangul file's reader is told of what whoever made it holds back, saving it for distribution (hangulShut.js):
 * that it isn't edited, and what else; "" where it is only that, to one who doesn't open it to edit (`edits`).
 */
export async function heldSaid(language: string, held: HangulHeld | null, edits = false): Promise<string> {
  if (!held || !(edits || held.copying || held.printing)) return "";
  const words = await officeReadingWords(language);
  return held.copying ? (held.printing ? words.heldBoth : words.heldCopying) : held.printing ? words.heldPrinting : words.heldChanging;
}

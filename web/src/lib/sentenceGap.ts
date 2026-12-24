import { i18next } from "@/i18n";
import { labelled as labelledIn, lengthOf as lengthIn, listed as listedIn, noted as notedIn } from "../../../shared-web/src/sentenceGap";
import type { Told } from "../../../shared-web/src/sentenceGap";
import { heldAsSaid, readFromStart } from "../../../shared-web/src/countedWords";
import { languageIntlLocale } from "./i18n";
import { appReadsFromRight } from "./textDirection";

// How sentences set one after another meet, and the marks set between words
// and a value beside them, the one way every service's screens have it.
export { joinSentences, sentenceGap } from "../../../shared-web/src/sentenceGap";

const language = () => i18next.resolvedLanguage ?? i18next.language;

/** A label and what it says ("Sort by: Name"), by the colon the screen's language writes. */
export const labelled = (label: string, value: string) => labelledIn(label, value, language());
/** Words and a note on them in brackets, as the screen's language sets them. */
export const noted = (words: string, note: string) => notedIn(words, note, language());
/** A name or a value in quotes, as the screen's language writes them. */
export const quoted = (text: string) => String(i18next.t("common:labels.quoted", { text }));
/** Things told one after another ("A, B, C"), by the comma the screen's language parts them with. */
export const listed = (things: Told) => listedIn(things, languageIntlLocale(language()));
/** Names or values in a sentence ("A, B and C"), or one of them told ("A, B or C"). */
export const together = (things: readonly string[], type: "conjunction" | "disjunction" = "conjunction") => {
  const joined = new Intl.ListFormat(languageIntlLocale(language()), { type });
  return appReadsFromRight() ? readFromStart(joined.format(things.map(heldAsSaid))) : joined.format(things);
};
/** What the screen's language sets between the things of such a sentence, before each but the first: [", ", " or "]. */
export const jointsBetween = (count: number, type: "conjunction" | "disjunction") =>
  new Intl.ListFormat(languageIntlLocale(language()), { type }).formatToParts(Array.from({ length: count }, () => "x"))
    .filter((part) => part.type === "literal").map((part) => part.value);
/** The parts of one length of time ("2 hours 5 minutes"). */
export const lengthOf = (parts: readonly string[]) => lengthIn(parts, languageIntlLocale(language()));

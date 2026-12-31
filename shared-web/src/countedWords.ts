// The services' words that count. A line whose words go with a number is
// kept as the documents' screens keep theirs, a form a key: `line_one` and
// `line_other` in English, `line_other` alone in Korean, `line_few`,
// `line_many`, `line_zero` or `line_two` beside them where a language has
// those, so what a number does to a sentence is each language's own words'
// to say. A screen asks for the line itself with `count`, the number its form
// goes by, which the line may also show under another name; a line counting
// two things sets a line of its own for one of them into the other. A number
// given to any line is written as its language groups one ("1,234", German's
// "1.234"), in Western digits, as the documents' screens write a count.

import { documentDirectionForLanguage } from "./languages";
import { hasArrow, waysIn } from "./waysWhole/ways";

type Form = Intl.LDMLPluralRule;

/** The counted lines among a bundle's keys: those it holds a form of for one. */
export type CountedLine<Key extends string> = Key extends `${infer Line}_one` ? Line : never;

/** A bundle's lines as a screen asks for them: a counted one by its line, any other by its key. */
export type LineOf<Key extends string> = Exclude<Key, `${CountedLine<Key>}_${Form}`> | CountedLine<Key>;

export type LineValues = Record<string, string | number>;

/** What a line is asked for with: its values, and for a counted one the count. */
export type AskedWith<Key extends string, Line extends LineOf<Key>> =
  Line extends CountedLine<Key> ? [values: LineValues & { count: number }] : [values?: LineValues];

const rules = new Map<string, Intl.PluralRules>();

// A language the browser holds no rules for goes by English's, not by those of
// the browser's own language, which Intl would take without a word.
function formOf(count: number, language: string): Form {
  let held = rules.get(language);
  if (!held) {
    const known = Intl.PluralRules.supportedLocalesOf([language]).length > 0;
    rules.set(language, held = new Intl.PluralRules(known ? language : "en"));
  }
  return held.select(count);
}

type Bundle = Partial<Record<string, string>>;

function formIn(words: Bundle, line: string, count: unknown, language: string): string | undefined {
  if (typeof count !== "number") return words[line];
  return words[`${line}_${formOf(count, language)}`] ?? words[`${line}_other`] ?? words[line];
}

const RIGHT = /[\p{Script=Arabic}\p{Script=Hebrew}]/u;
const begun = new Map<string, string>();

/**
 * A line of a language read from the right that begins with a Latin word — "PDF" and then Arabic —, or with a name put there
 * ({name}), marked (U+200F) as read from the right all the same: what finds its way from its first letter (dir="auto",
 * unicode-bidi: plaintext) would turn it over.
 */
export function readAsSaid(line: string, language: string): string {
  const known = begun.get(line);
  if (known !== undefined) return known;
  if (!RIGHT.test(line) || documentDirectionForLanguage(language) !== "rtl") return line;
  const first = /\{\w+\}|\p{L}/u.exec(line.replace(/<[^>]*>/g, ""))?.[0];
  const said = first && !RIGHT.test(first) && !line.includes("\n") ? `\u200f${line}` : line;
  begun.set(line, said);
  return said;
}

/**
 * A line's words in `words`, the bundle of `language`, else in English: of a
 * counted line, the form its count takes. A bundle that still has a line in one
 * form, from before it counted, says it so until it is translated again.
 */
export function lineWords(words: Bundle, english: Bundle, language: string, line: string, count?: unknown): string {
  const said = formIn(words, line, count, language) ?? formIn(english, line, count, "en") ?? line;
  // A way through the screens in it is drawn whole (waysWhole).
  if (hasArrow(said)) for (const bundle of [words, english]) waysIn(bundle);
  return readAsSaid(said, language);
}

const formats = new Map<string, Intl.NumberFormat>();

/** A number as a line of the language says it, in Western digits. */
export function numberText(value: number, language: string, options?: Intl.NumberFormatOptions): string {
  const named = options ? `${language} ${JSON.stringify(options)}` : language;
  let format = formats.get(named);
  if (!format) formats.set(named, format = new Intl.NumberFormat(language, { numberingSystem: "latn", ...options }));
  return format.format(value);
}

/**
 * What a line shows for one of its {names}, or undefined for one it wasn't
 * given. `countAs` is how the count is written where that isn't its number
 * alone ("12/340", "1,000+"); the number still says the line's form.
 */
export function valueText(values: LineValues, name: string, language: string): string | undefined {
  const value = name === "count" ? values.countAs ?? values.count : values[name];
  return typeof value === "number" ? numberText(value, language) : value;
}

/**
 * A name set apart in a line read from the right (U+2068 … U+2069, as <bdi> sets one apart), or its marks go to the wrong
 * side of it: "v2 (beta)" read "(v2 (beta". A place kept for what is drawn there (sentencePlaces: \0) is set apart by what
 * draws it, and what has no letter reads as the line does.
 */
export const heldApart = (value: string): string => (/[\u0000\u2066-\u2069]/.test(value) || !/\p{L}/u.test(value) ? value : `\u2068${value}\u2069`);

/**
 * heldApart where a value may be words of the screen's own that begin with a Latin one and carry no mark for it (readAsSaid):
 * what holds a letter read from the right is read from the right whole (U+2067), as the line it stands in is.
 */
export const heldAsSaid = (value: string): string => (RIGHT.test(value) ? heldApart(value).replace(/^\u2068/, "\u2067") : heldApart(value));

/** A line read from the right that begins with a name set apart, marked as readAsSaid marks one: the name says nothing of the line's way. */
export const readFromStart = (line: string): string => (/^[^\p{L}\u200f]*[\u2066-\u2068]/u.test(line) ? `\u200f${line}` : line);

/** valueText, a name in it set apart where the language is read from the right. */
export function valueInLine(values: LineValues, name: string, language: string): string | undefined {
  const value = valueText(values, name, language);
  return value !== undefined && documentDirectionForLanguage(language) === "rtl" ? heldApart(value) : value;
}

/** A line kept as a name — a copy's — or taken out in a file, without the marks that say which way the screen reads it. */
export const asName = (line: string): string => line.replace(/^\u200f|\u200f?[\u2066-\u2068]\u200f?|\u2069/g, "");

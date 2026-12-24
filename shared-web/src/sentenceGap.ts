// Sentences the screen sets one after another — a translated line and the
// next, a line and the button that ends it — meet with the gap the first one's
// end calls for: a space in most languages, none after a full-width stop,
// comma, colon or closing bracket (。、！？：」), as Japanese and Chinese write
// them ("…からの招待です。名前を決めれば…", not "…です。 名前…").
import { heldAsSaid, readFromStart } from "./countedWords";
import { documentDirectionForLanguage } from "./languages";

const FULL_WIDTH_END = /[、。〉》」』】〕〗〙〛！），．：；？］｝｠｣]$/u;

/** The gap after `before` when another sentence or control follows it: " ", or "" after a full-width mark. */
export function sentenceGap(before: string): "" | " " {
  return FULL_WIDTH_END.test(before.trimEnd()) ? "" : " ";
}

/** Sentences joined as one line, the empty ones left out, each gap the one its sentence's end calls for. */
export function joinSentences(parts: readonly (string | false | null | undefined)[]): string {
  let line = "";
  for (const part of parts) {
    if (!part) continue;
    line = line ? `${line.trimEnd()}${sentenceGap(line)}${part}` : part;
  }
  return line;
}

const SENTENCE_END = /[.!?…。！？．؟۔।။។៕][\p{Pe}\p{Pf}"']*$/u;

/** Whether a line ends as a sentence does, with a mark of its own. */
export const endsSentence = (line: string): boolean => SENTENCE_END.test(line.trimEnd());

/** A line without the full stop its language ends it with, as a heading stands ("There was a call", "通話がありました"). */
export const withoutStop = (line: string): string => line.replace(/[.。．｡۔።।။។៕]\s*$/u, "");

/**
 * What is told one after another, as one line: a part with no mark at its end,
 * as a notice alone has none, gets its language's before the next (`ended`).
 */
export function toldTogether(parts: readonly (string | false | null | undefined)[], ended: (line: string) => string): string {
  const said = parts.filter((part): part is string => Boolean(part));
  return joinSentences(said.map((line, at) => (at === said.length - 1 || endsSentence(line) ? line : ended(line))));
}

// Japanese and Chinese set their marks full-width, and French a space before
// its colon; everywhere else they are written as in English.
const FULL_WIDTH = /^(?:ja|zh)(?:-|$)/u;

/** A name set beside other words, apart from them where the language is read from the right: their order is the line's, its own marks stay with it. */
const beside = (value: string, language: string): string => (documentDirectionForLanguage(language) === "rtl" ? heldAsSaid(value) : value);
/** The words so set together as one line: from the right in such a language, whichever way the first of them reads. */
const lineOf = (line: string, language: string): string => (documentDirectionForLanguage(language) === "rtl" ? readFromStart(line) : line);

/** A label and what it says, by the colon its language writes ("Sort by: Name", "並べ替え：名前", "Trier par : Nom"). */
export function labelled(label: string, value: string, language: string): string {
  if (FULL_WIDTH.test(language)) return `${label}：${value}`;
  return language.startsWith("fr") ? `${label}\u00a0: ${value}` : lineOf(`${beside(label, language)}: ${beside(value, language)}`, language);
}

/** Words and a note on them in brackets, as their language sets them ("Kim (you)", "金（あなた）"). */
export function noted(words: string, note: string, language: string): string {
  return FULL_WIDTH.test(language) ? `${words}（${note}）` : lineOf(`${beside(words, language)} (${beside(note, language)})`, language);
}

const commas = new Map<string, string>();

/** What a list tells: the ones there are, as `[a && "x", b]` leaves some out. */
export type Told = readonly (string | number | false | null | undefined)[];

/**
 * Things told one after another, none of them called the last ("A, B, C"), by
 * the comma their language parts them with ("A、B、C", "A، B، C"). A sentence
 * that names them all takes Intl.ListFormat's words ("A, B and C").
 */
export function listed(things: Told, language: string): string {
  let comma = commas.get(language);
  if (comma === undefined) {
    comma = new Intl.ListFormat(language, { type: "conjunction" }).formatToParts(["a", "b", "c"])[1]?.value ?? ", ";
    commas.set(language, comma);
  }
  return lineOf(things.filter((thing) => thing || thing === 0).map((thing) => beside(String(thing), language)).join(comma), language);
}

/** The parts of one length of time ("2 hours 5 minutes", "2時間5分"). */
export function lengthOf(parts: readonly string[], language: string): string {
  return new Intl.ListFormat(language, { type: "unit", style: "narrow" }).format(parts.filter(Boolean));
}

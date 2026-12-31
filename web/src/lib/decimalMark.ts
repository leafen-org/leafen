/**
 * Which of a number's marks is its decimal mark. A point and a comma are each
 * the decimal mark for some and part the thousands for others, so "1.234" is
 * 1.234 or 1234 by who wrote it. Most numbers say it themselves: a mark that
 * can't part thousands ("0.125", "3.14159", "1234,5") is the decimal mark,
 * one that stands more than once in groups of three ("1.234.567") parts them.
 * Only the rest are read the way the reader writes numbers. A number typed or
 * pasted into a cell (numberFormat.ts) and a CSV's (csvNumbers.ts, and the
 * server's decimal_mark.go) all ask here: read the reader's way whatever they
 * said, "0.125" came in as 125 for whoever writes a decimal comma, saying
 * nothing.
 */
export type DecimalMark = "." | ",";

/** How a person writes numbers: with a decimal comma, and with points between the thousands ("1.234,5") rather than spaces ("1 234,5"). */
export type NumberMarks = { decimalComma: boolean; pointGroups: boolean };

/** As in English: a decimal point. */
export const POINT_MARKS: NumberMarks = { decimalComma: false, pointGroups: false };

/** A point right after a letter, which ends a shortened word ("kr.500") and is no mark of the number after it. */
export const WORD_POINT = /(?<=\p{L})\./gu;
const OF_NUMBER = /[^\d.,eE-]/gu;
const NUMBER_START = /^-?([\d.,]*)(e-?\d)?/iu;
const TWO_WAYS = /^[1-9]\d{0,2}[.,]\d{3}$/u;
/** Thousands before their decimal mark, and whole numbers of a million up: only those parted more than once can be nothing else. */
const POINT_GROUPS = /^\d{1,3}(?:\.\d{3})+$/u;
/** The two digits between an Indian lakh's commas too ("12,34,567"). */
const COMMA_GROUPS = /^\d{1,3}(?:(?:,\d{3})*|(?:,\d{2})+),\d{3}$/u;

/**
 * The decimal mark a number's text shows by itself, its unit and its signs in
 * it or not: null where it has none ("1234"), where its marks fit either
 * reading ("1.234") and where they fit neither ("1.2.3").
 */
export function decimalMarkIn(number: string): DecimalMark | null {
  const [, body = "", exponent] = NUMBER_START.exec(number.replace(WORD_POINT, "").replace(OF_NUMBER, "")) ?? [];
  // One after the digits ends a sentence.
  const digits = body.replace(/[.,]+$/u, "");
  const last = Math.max(digits.lastIndexOf("."), digits.lastIndexOf(","));
  if (last < 0) return null;
  const mark = digits[last] as DecimalMark, other = mark === "." ? "," : ".";
  const grouped = (text: string, by: DecimalMark) => (by === "." ? POINT_GROUPS : COMMA_GROUPS).test(text);
  const before = digits.slice(0, last);
  if (before.includes(other)) return grouped(before, other) ? mark : null;
  if (before.includes(mark)) return grouped(digits, mark) && digits[0] !== "0" ? other : null;
  return exponent || !TWO_WAYS.test(digits) ? mark : null;
}

/** Whether a comma is the number's decimal mark: as its own text shows, else as those beside it do (`settled`), else as the person writes. */
export function commaIsDecimal(number: string, marks: NumberMarks, settled: DecimalMark | null = null) {
  const shown = decimalMarkIn(number) ?? settled;
  if (shown) return shown === ",";
  // Where the thousands are parted by spaces a point is never theirs, so it is a decimal mark from another program.
  return marks.decimalComma && (marks.pointGroups || !number.includes("."));
}

/** The decimal mark numbers written together share: the one those that show it agree on, null where none does or they don't agree. */
export function sharedDecimalMark(numbers: Iterable<string>): DecimalMark | null {
  let shared: DecimalMark | null = null;
  for (const number of numbers) {
    const mark = decimalMarkIn(number);
    if (!mark) continue;
    if (shared && shared !== mark) return null;
    shared = mark;
  }
  return shared;
}

/**
 * The number a person's words hold, read alike wherever they come from: typed
 * or pasted into a cell (numberFormat.ts), in a CSV (csvNumbers.ts), and on
 * the server a text property made a number or an automation's words
 * (written_number.go).
 */
import { asciiDigitsText } from "./typedDigits";

/** The texts of the numbers in a person's words: one, or two with a slash between them, a slash otherwise left out; none without a digit. */
export function writtenNumberTexts(text: string): string[] {
  const typed = asciiDigitsText(text).replace(/[−–]/gu, "-");
  if (!/\d/u.test(typed)) return [];
  const sides = typed.split("/");
  return sides.length === 2 ? sides : [typed.replaceAll("/", "")];
}

/**
 * The number in a person's words: one number (readOneNumber), or two with a
 * slash between them read as the first over the second ("1/2" 0.5, "1,000/4"
 * 250, "1/0" no number), a slash otherwise left out ("1/2/4" 124, "/2" 2).
 * Where `commaIsDecimal` says so of a number's text its point and its comma
 * swap roles first ("1.234,5" 1234.5, "1,234" 1.234). Null for nothing
 * written, undefined for no number ("abc", "--5", "12,3456,78").
 */
export function readWrittenNumber(text: string, commaIsDecimal: (number: string) => boolean): number | null | undefined {
  if (!text.trim()) return null;
  const read = (one: string) => {
    const kept = one.replace(/[^\d.,eE-]/gu, "");
    return readOneNumber(commaIsDecimal(one) ? kept.replace(/[.,]/gu, (mark) => (mark === "." ? "," : ".")) : kept);
  };
  const texts = writtenNumberTexts(text);
  if (texts.length === 2) {
    const top = read(texts[0]), bottom = read(texts[1]);
    if (top !== undefined && bottom !== undefined) return finiteNumber(top / bottom);
  }
  return texts.length ? read(texts.join("")) : undefined;
}

/**
 * One number's text, everything but digits, points, commas, minus signs and
 * the letter e left out ("₩1,234원" 1234, "5+3" 53, "(5)" 5, "0x10" 10,
 * "abc12def34" 12e34, "see 5" no number). A comma is the decimal mark before
 * its last one or two digits, the whole number before it grouped in threes
 * by points or by commas ("1,234,56" 1234.56, "1.234.567,89" 1234567.89,
 * "₩2,00" 2, "12,3456,78", "1,2,3" and "1.234,567,8" no number), or before
 * more digits after a whole number grouped by points ("1.234,567" 1234.567).
 * Otherwise every comma is left out and the rest read from its start as far
 * as it makes a number, its sign first ("1.234.567" 1.234, "1,234.567.8"
 * 1234.567, "1.2,345" 1.2345, "1,2345" 12345, "1-2" 1, "5-" 5, "1e3" 1000,
 * "--5" no number).
 */
function readOneNumber(kept: string): number | undefined {
  const comma = kept.lastIndexOf(",");
  if (comma >= 0) {
    const sign = kept.startsWith("-") ? "-" : "";
    const whole = kept.slice(sign.length, comma), fraction = kept.slice(comma + 1);
    const decimal = () => Number(`${sign}${whole.replace(/[.,]/gu, "") || "0"}.${fraction}`);
    if (/^\d{1,2}$/u.test(fraction)) return groupedInThrees(whole) ? decimal() : undefined;
    if (/^\d+$/u.test(fraction) && whole.includes(".") && groupedInThrees(whole)) return decimal();
  }
  return finiteNumber(Number.parseFloat(kept.replaceAll(",", "")));
}

// Digits alone, or one to three digits then groups of three, all parted by points or all by commas.
function groupedInThrees(whole: string) {
  if (!/[.,]/u.test(whole)) return /^\d*$/u.test(whole);
  return /^\d{1,3}(?:\.\d{3})+$/u.test(whole) || /^\d{1,3}(?:,\d{3})+$/u.test(whole);
}

function finiteNumber(number: number) {
  return Number.isFinite(number) ? number : undefined;
}

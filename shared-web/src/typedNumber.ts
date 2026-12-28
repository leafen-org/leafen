// A number typed into a box, read the way the person who types it writes one,
// the same in every service: digits of any script, and the decimals after a
// point or a comma. "0,05" is 0.05 in every language, and never 5: a browser's
// own number box drops a comma its own language doesn't write decimals with,
// and says nothing of it. A mark before three digits parts thousands, but where it
// is the language's own decimal mark ("1,024" is 1024 in English, 1.024 in
// German). What isn't a number yet ("", "0.", "1e", "-") reads as none.
import { asciiDigitsText } from "./typedDigits";

/** Thousands parted by one mark all through, then the decimals after another: 1,234,567.8 · 1.234,5 · 1 000 · 1’000. */
const PARTED = /^(-?)([1-9]\d{0,2}(?:([ .,'’\u00a0\u202f])\d{3})(?:\3\d{3})*)(?:([.,])(\d+))?$/u;
const PLAIN = /^(-?)(\d*)(?:[.,](\d+))?$/u;

const marks = new Map<string, string>();
/** The mark a language writes before a number's decimals. */
function decimalMark(language: string): string {
  let mark = marks.get(language);
  if (mark === undefined) {
    try {
      mark = new Intl.NumberFormat(language, { numberingSystem: "latn" }).formatToParts(1.5).find((part) => part.type === "decimal")?.value ?? ".";
    } catch {
      mark = "."; // a language this browser knows nothing of
    }
    marks.set(language, mark);
  }
  return mark;
}

/**
 * The number a text says, null where it says none; `whole`, only a whole one, in
 * which every mark before three digits parts thousands.
 */
export function readNumber(text: string, language: string, whole = false): number | null {
  const typed = asciiDigitsText(text).trim().replace(/^[−–]/u, "-");
  const parted = PARTED.exec(typed);
  if (parted) {
    const [, sign, thousands, mark, decimal, after] = parted;
    // One mark before three digits, and it is the language's decimal mark: decimals.
    const alone = thousands.split(mark).length === 2 && decimal === undefined;
    if (mark !== decimal && (whole || !alone || mark !== decimalMark(language))) return kept(`${sign}${thousands.split(mark).join("")}.${after ?? "0"}`, whole);
  }
  const plain = PLAIN.exec(typed);
  if (!plain || !(plain[2] || plain[3])) return null;
  return kept(`${plain[1]}${plain[2] || "0"}.${plain[3] ?? "0"}`, whole);
}

function kept(digits: string, whole: boolean): number | null {
  const number = Number(digits);
  return Number.isFinite(number) && (!whole || Number.isSafeInteger(number)) ? number : null;
}

/** A number as its box writes it, with the language's decimal mark and no thousands parted, so that it reads back the same. */
export function writeNumber(number: number, language: string): string {
  return number.toLocaleString("en-US", { useGrouping: false, maximumFractionDigits: 20 }).replace(".", decimalMark(language));
}

/** A whole amount said in units of `size`, with no more decimals than say all of it: 0.05 GB kept as bytes is 0.05 again. */
export function inUnits(amount: number, size: number): number {
  const exact = amount / size;
  for (let places = 0; places < 10; places += 1) {
    const short = Number(exact.toFixed(places));
    if (Math.round(short * size) === amount) return short;
  }
  return exact;
}

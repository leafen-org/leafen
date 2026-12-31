// The words a number shows in its cell's format — on the light view's sheet (light-sheet.js, light-sheet-formulas.js)
// and in a published workbook's values between commas or tabs (the office's publishedBook.ts) —, where the formatter
// SheetJS has can't say them and leaves the cell without words, drawn and written then as a bare number: a sign no
// format has a meaning for (₩, 원, 年) stands for itself, quoted or not, and so does a full stop between a date's parts
// ("yyyy. m. d", "dd.mm.yyyy"), as spreadsheets read them; SheetJS reads either once it is quoted.
// In a workbook's region (`region`: its locale, as "de-DE", and the short date it writes a day in, as "dd.mm.yyyy")
// a number is written as the editor's engine draws the cell there, which SheetJS, writing every one as the United
// States do, doesn't: its digits grouped and its fraction parted with the region's marks (1.000,12), the half of the
// day and the names of months and days in its words (오후, Freitag), and the built-in short date and short date and
// time (formats 14 and 22) as the region writes a day. What a format says as it is stays as it is. A locale the browser
// holds nothing of it would answer in its own language: the page says what such a region writes with (`region.marks`,
// the office's localesUnheld.ts), and what it doesn't say stays as the United States write it.
// What a format fills a cell's width with ("* " between an accounting format's sign and its amount) is said once, the
// words having no width to fill: "₩ (1,000.12)". SheetJS leaves it out.

import { askable, isNumbered, numberedFormat, shortDateOf } from "./light-numbered-formats.js";

export { askable };

const quoted = /"[^"]*"|\\.|\[[^\]]*\]/gu;

// SheetJS's own of the numbers whose format the file doesn't say.
const SHEETJS_56 = '"上午/下午 "hh"時"mm"分"ss"秒 "';
/** Whether a cell's format is one the file names by its number alone and each region shows as its own (light-numbered-formats.js). */
export function isNumberedIn(book, cell) {
  const id = book.Styles?.CellXf?.[cell.xf ?? 0]?.numFmtId ?? 0;
  if (!isNumbered(id)) return false;
  const said = book.Styles.NumberFmt?.[id];
  return said === undefined || (id === 56 && said === SHEETJS_56);
}

/** What such a format goes by where the page says no region: the language it speaks, a plain day being as SheetJS says it. */
export const pageRegion = () => ({ locale: globalThis.document?.documentElement?.lang || "en", date: "m/d/yy" });

/**
 * A cell's number format as the file says it, "" for a plain one; formats 14 and 22 as `region` writes a day, and those
 * every region has its own of as it has them, or as the page's language does without a region.
 */
export function formatOf(XLSX, book, cell, region) {
  const id = book.Styles?.CellXf?.[cell.xf ?? 0]?.numFmtId ?? 0;
  if (isNumberedIn(book, cell)) {
    const said = numberedFormat(id, region?.locale ? region : pageRegion());
    return /^general$/iu.test(said) ? "" : said;
  }
  if (region?.locale && (id === 14 || id === 22)) {
    const date = region.date || shortDateOf(region.locale);
    return id === 14 ? date : `${date} h:mm`;
  }
  const format = id ? book.SSF?.[id] ?? XLSX.SSF.get_table()[id] ?? "" : "";
  return /^general$/iu.test(format) ? "" : format;
}

/** A format SheetJS reads, of one it may not: its signs and a date's full stops quoted. */
function readable(format) {
  const bare = format.replace(quoted, "");
  // A date or a time: its parts, and no digit's place but the tenths of a second.
  const day = /[ymdhs]/iu.test(bare) && !/[0#?]/u.test(bare.replace(/[s]\.0+/giu, ""));
  return format.replace(/"[^"]*"|\\.|\[[^\]]*\]|[^\x00-\x7f]+|\.(?!0)/gu, (part) => {
    if (/^["\\[]/u.test(part)) return part;
    if (part === ".") return day ? '"."' : part;
    return `"${part}"`;
  });
}

/** A format with what it fills the cell's width with, a letter after an asterisk, standing for itself once. */
const filled = (format) => format.replace(/"[^"]*"|\\.|_.|\[[^\]]*\]|\*(.)/gsu, (part, letter) => (letter === undefined ? part : `\\${letter}`));

/** A number in a number format as SheetJS says it, as the United States write it; the number as it is where even so it can't be said. */
function plainWords(XLSX, format, number, date1904) {
  const options = { date1904: Boolean(date1904) };
  try {
    return XLSX.SSF.format(format || "General", number, options);
  } catch {
    try {
      return XLSX.SSF.format(readable(format), number, options);
    } catch {
      return String(number);
    }
  }
}

// Where dates are always written in figures the browser's data says no month's short name: the spreadsheet's own have
// them (the Office Editor's craft-regions.mjs), from the same data.
const SHORT_MONTHS = {
  "bg-BG": ["яну", "фев", "март", "апр", "май", "юни", "юли", "авг", "сеп", "окт", "ное", "дек"],
  "lt-LT": ["saus.", "vas.", "kov.", "bal.", "geg.", "birž.", "liep.", "rugp.", "rugs.", "spal.", "lapkr.", "gruod."],
};

/** A part of a day as a locale writes it, by the browser's own data; undefined where it has none. */
function partIn(locale, options, at, type) {
  try {
    const parts = new Intl.DateTimeFormat(locale, { ...options, timeZone: "UTC", calendar: "gregory", numberingSystem: "latn" }).formatToParts(at);
    return parts.find((part) => part.type === type)?.value;
  } catch {
    return undefined;
  }
}

// What a region writes a number's parts with, by the browser's own data, for each region asked once.
const regions = new Map();
export function wordsOf(region) {
  if (region.marks) return { ...region.marks, long: new Map(), short: new Map() };
  if (regions.has(region.locale)) return regions.get(region.locale);
  const locale = askable(region.locale);
  let number = [];
  try {
    number = new Intl.NumberFormat(locale, { numberingSystem: "latn" }).formatToParts(1000000.5);
  } catch {
    // The marks of the United States.
  }
  // A narrow space between thousands is the space that doesn't break, as the engine draws it.
  const mark = (type, otherwise) => (number.find((part) => part.type === type)?.value ?? otherwise).replace(/\u202f/gu, "\u00a0");
  const half = (hour) => partIn(locale, { hour: "numeric", hourCycle: "h12" }, new Date(Date.UTC(2008, 8, 26, hour)), "dayPeriod");
  // The English names SheetJS writes, and the region's for each, as it writes one alone: September and Sep, 9月.
  const long = new Map(), short = new Map();
  const name = (options, at, into) => {
    const said = (tag) => {
      try {
        return new Intl.DateTimeFormat(tag, { ...options, timeZone: "UTC", calendar: "gregory", numberingSystem: "latn" }).format(at);
      } catch {
        return "";
      }
    };
    const [own, theirs] = [said("en-US"), said(locale)];
    if (own && theirs) into.set(own, theirs);
  };
  for (let month = 0; month < 12; month++) {
    const at = new Date(Date.UTC(2004, month, 15));
    name({ month: "long" }, at, long);
    name({ month: "short" }, at, short);
    const own = SHORT_MONTHS[locale]?.[month];
    if (own) short.set([...short.keys()][month], own);
  }
  // 4 January 2004 was a Sunday.
  for (let day = 0; day < 7; day++) {
    const at = new Date(Date.UTC(2004, 0, 4 + day));
    name({ weekday: "long" }, at, long);
    name({ weekday: "short" }, at, short);
  }
  const words = { group: mark("group", ","), decimal: mark("decimal", "."), am: half(3) ?? "AM", pm: half(15) ?? "PM", long, short };
  regions.set(region.locale, words);
  return words;
}

/** A number as a region writes it (`words`), of its words as SheetJS says them in the format: `day` for a date or a time. */
function inRegion(said, bare, day, words) {
  if (!day) return said.replace(/[,.]/gu, (mark) => (mark === "," ? words.group : words.decimal));
  let put = said;
  if (/AM\/PM/iu.test(bare)) put = put.replace(/AM(?![A-Za-z])|PM(?![A-Za-z])/gu, (part) => (part === "AM" ? words.am : words.pm));
  if (/mmm|ddd/iu.test(bare)) {
    // "May" is a month's whole name and its short one: whole where the format writes whole names.
    const whole = /m{4}(?!m)/iu.test(bare);
    put = put.replace(/[A-Z][a-z]+/gu, (part) => (part === "May" && !whole ? words.short.get(part) : words.long.get(part) ?? words.short.get(part)) ?? part);
  }
  return put;
}

// The letters a format's own words are set apart with while the number is said: a private one for each.
const PRIVATE = 0xe000;

/** A number in a number format, as a spreadsheet shows it (in `region` where one is given); the number as it is where even so it can't be said. */
export function numberWords(XLSX, format, number, date1904, region) {
  const said = filled(format || "General");
  if (!region?.locale) return plainWords(XLSX, said, number, date1904);
  // What the format says as it is — quoted, after a backslash, a currency's sign — set apart.
  const kept = [];
  const guarded = said.replace(/"([^"]*)"|\\(.)|\[\$([^\]-]*)(?:-[^\]]*)?\]/gu, (whole, words, letter, sign) => {
    const text = words ?? letter ?? sign;
    if (!text) return whole;
    kept.push(text);
    return `"${String.fromCharCode(PRIVATE + kept.length - 1)}"`;
  });
  const bare = guarded.replace(/"[^"]*"|\[[^\]]*\]/gu, "");
  const day = /[ymdhs]/iu.test(bare) && !/[0#?]/u.test(bare.replace(/[s]\.0+/giu, ""));
  return inRegion(plainWords(XLSX, guarded, number, date1904), bare, day, wordsOf(region)).replace(/[\ue000-\uf8ff]/gu, (letter) => kept[letter.charCodeAt(0) - PRIVATE] ?? letter);
}

/**
 * Gives words to each number of `cells` SheetJS left without them, its format being one SheetJS couldn't say it in, or
 * said without what the format fills the cell with: the format by `formatOf`, the number a cell's own. In a `region`
 * every number of them is given its words as the region writes them, one of no format its fraction parted with the
 * region's mark.
 */
export function sayNumbers(XLSX, cells, formatOf, date1904, region) {
  const decimal = region?.locale ? wordsOf(region).decimal : ".";
  for (const cell of cells) {
    if (cell?.t !== "n" || typeof cell.v !== "number") continue;
    const format = formatOf(cell);
    if (!region?.locale && cell.w !== undefined && (!format || filled(format) === format)) continue;
    if (format) cell.w = numberWords(XLSX, format, cell.v, date1904, region);
    else if (decimal !== "." && typeof cell.w === "string") cell.w = cell.w.replace(".", decimal);
  }
}

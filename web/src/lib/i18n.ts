import type { FormatterModule } from "i18next";
import { appReadsFromRight } from "@/lib/textDirection";
import { heldAsSaid } from "../../../shared-web/src/countedWords";
import { fileNameInLine } from "../../../shared-web/src/fileNames";

// Single home for UI locale resolution. The native generation currently owns
// its translated labels through the document language instead of i18next, so
// formatting follows that same visible UI-language seam.
function activeLanguage(): string {
  if (typeof document !== "undefined" && document.documentElement.lang) {
    return document.documentElement.lang;
  }
  return typeof navigator !== "undefined" ? navigator.language : "en";
}

export function isKoreanLocale(): boolean {
  return activeLanguage().toLowerCase().startsWith("ko");
}

// BCP-47 locale for DISPLAY-ONLY Intl formatting. It follows the active UI
// language rather than the browser/OS locale, so dates, numbers and currencies
// do not switch language underneath otherwise translated UI; a line written
// in a language of its own (a translation's `lng`) passes that language.
function activeIntlLocale(language = activeLanguage()): string {
  const normalized = language.trim().replaceAll("_", "-");
  const base = normalized.split("-", 1)[0]?.toLowerCase();
  if (base === "ko") return "ko-KR";
  if (base === "en") return "en-US";
  try {
    return onGregorianMonths(withIntlData(Intl.getCanonicalLocales(normalized)[0] ?? "en-US"));
  } catch {
    return "en-US";
  }
}

/**
 * The locale Intl writes the language in, `language` as the screen's (a
 * translation's `lng` for a line in a language of its own): what a list, a
 * weekday or a clock written by Intl outside the date helpers takes.
 */
export function languageIntlLocale(language?: string): string {
  return activeIntlLocale(language);
}

// Chrome holds no writing for some of the screen's languages — Intl answered
// those in the browser's own language: a Nepali, Burmese, Khmer, Sinhala or
// Hausa screen in a Korean Chrome dated "2026년 12월 2일", listed "A, B 및 C",
// said "5분 전" — and only a stub of others, which names its months "M12"
// (Kazakh, Azerbaijani, Punjabi and Uzbek). They are written from tables of
// Leafen's own, read with the language's words (i18n/index.ts readWriting,
// shared-web languageWriting.ts), as Firefox and Safari, which hold them all,
// write them. Before that, and for a language no table is of, English, as a
// line the language's catalog lacks reads in English.
const intlDataLocales = new Map<string, string>();

function withIntlData(locale: string): string {
  let found = intlDataLocales.get(locale);
  if (found === undefined) {
    found = locale;
    try {
      const held = Intl.DateTimeFormat.supportedLocalesOf([locale]).length > 0;
      const december = new Intl.DateTimeFormat(locale, { month: "long", timeZone: "UTC" }).format(Date.UTC(2000, 11, 15));
      if (!held || /^M\d+$/u.test(december)) found = "en-US";
    } catch {
      found = "en-US";
    }
    // Asked before the language's table came, it is asked again.
    if (found === locale) intlDataLocales.set(locale, found);
  }
  return found;
}

// Dates are drawn on the Gregorian months in every language — a date picker's
// month, a calendar view's weeks, a timeline's month heads — so a date is
// written in the language's own calendar only where that calendar counts
// those same months: Thai writes the Buddhist era on them ("24 พฤศจิกายน
// 2569", its picker "พ.ย. 2569", its calendar view "ธันวาคม 2569"). Persian's Solar Hijri, Intl's default for
// "fa", counts months of its own — written on Gregorian grids it headed a
// November "آذر ۱۴۰۵" and chose the 24th under a field reading "۱۴۰۵/۹/۳" —
// so such a language writes its dates in the Gregorian calendar, in its own
// words ("24 نوامبر 2026"; its digits as every date's, activeDateLocale).
const GREGORIAN_MONTH_CALENDARS = new Set(["gregory", "iso8601", "buddhist"]);
const gregorianMonthLocales = new Map<string, string>();

function onGregorianMonths(locale: string): string {
  let found = gregorianMonthLocales.get(locale);
  if (found === undefined) {
    found = locale;
    try {
      if (!GREGORIAN_MONTH_CALENDARS.has(new Intl.DateTimeFormat(locale).resolvedOptions().calendar)) {
        found = new Intl.Locale(locale, { calendar: "gregory" }).toString();
      }
    } catch {
      // A locale Intl can't take as one stays as it is.
    }
    gregorianMonthLocales.set(locale, found);
  }
  return found;
}

// Dates and times are written in Western digits in every language, as the
// screen's counts (countText) and "… ago" times are, so a screen's numbers
// read one way (activeOwnDigitsLocale): a language whose Intl writes its
// own digits by default dated "२ डिसेंबर, २०२६" beside "5 मिनिटांपूर्वी" and
// "1,234 शब्द" on one Marathi screen, and which digits even differed by browser
// — Chrome and Firefox wrote Marathi and Bengali dates in their own digits,
// Safari in Western ones. A language's own digits stay in
// the few places that use them (activeOwnDigitsLocale).
const westernDigitLocales = new Map<string, string>();

/** The locale dates and times are written in: the screen's language's, or `language`'s. */
export function activeDateLocale(language?: string): string {
  const locale = activeIntlLocale(language);
  let found = westernDigitLocales.get(locale);
  if (found === undefined) {
    found = locale;
    try {
      if (new Intl.DateTimeFormat(locale).resolvedOptions().numberingSystem !== "latn") {
        found = new Intl.Locale(locale, { numberingSystem: "latn" }).toString();
      }
    } catch {
      // A locale Intl can't take as one stays as it is.
    }
    westernDigitLocales.set(locale, found);
  }
  return found;
}

const shortTimeFieldsByLocale = new Map<string, ShortTimeFields>();
type ShortTimeFields = Readonly<{ hour: "numeric" | "2-digit"; minute: "2-digit" }>;

/**
 * The hour and minute of a time of day as the language writes its short time
 * (Intl's timeStyle "short", the language's usual clock): "5:21 AM",
 * "오전 5:21", "5:21" in Hebrew and Japanese, and "05:21" where the language
 * writes the hour in two digits, as Norwegian, Turkish and German do. A
 * format that names the day as well can't take timeStyle, and its
 * `{ hour: "numeric" }` drops that zero ("I dag kl. 5:21"), so every time of
 * day takes these fields.
 */
export function shortTimeFields(locale: string = activeDateLocale()): ShortTimeFields {
  let found = shortTimeFieldsByLocale.get(locale);
  if (!found) {
    let hour: ShortTimeFields["hour"] = "numeric";
    try {
      const parts = new Intl.DateTimeFormat(locale, { timeStyle: "short" }).formatToParts(new Date(2000, 0, 1, 5, 0));
      if ((parts.find((part) => part.type === "hour")?.value.length ?? 0) > 1) hour = "2-digit";
    } catch {
      // A locale Intl can't take keeps the numeric hour.
    }
    found = Object.freeze({ hour, minute: "2-digit" });
    shortTimeFieldsByLocale.set(locale, found);
  }
  return found;
}

export function activeNumberLocale(): string {
  return activeIntlLocale();
}

/**
 * The locale for the figures written in the language's own digits. Arabic
 * writes a menu foot's last edit and its word and character counts ("اليوم
 * الساعة ٩:٤٥ ص", "١٨ من الكلمات"), a
 * calendar month's first day ("١ نوفمبر"), a percent or currency value
 * ("٢٥٪؜", "‏١٬٢٣٤٫٥٠ US$") and the version history's change count in
 * Arabic-Indic digits, and keeps Western digits everywhere else — dates and
 * times in values, mentions, pickers, the timeline and the history list,
 * "… ago" times, other counts and grid numbers — which activeDateLocale
 * writes. Every other language takes the digits Intl writes it in by default
 * here, Western in the other languages.
 */
export function activeOwnDigitsLocale(): string {
  const locale = activeIntlLocale();
  return locale.split("-", 1)[0] === "ar" ? new Intl.Locale(locale, { numberingSystem: "arab" }).toString() : locale;
}

const ownDigitSets = new Map<string, { digits: readonly string[]; group: string } | null>();

/**
 * `text` with its Western digits written in activeOwnDigitsLocale's digits,
 * a count's thousands comma (countText) with them in that locale's own mark
 * ("1,234" "١٬٢٣٤", as Intl writes it).
 */
export function ownDigits(text: string): string {
  const locale = activeOwnDigitsLocale();
  let own = ownDigitSets.get(locale);
  if (own === undefined) {
    const format = new Intl.NumberFormat(locale);
    const digits = Array.from({ length: 10 }, (_, digit) => format.format(digit));
    const group = format.formatToParts(1000000).find((part) => part.type === "group")?.value ?? ",";
    own = digits.every((digit, index) => digit === String(index)) ? null : { digits, group };
    ownDigitSets.set(locale, own);
  }
  if (!own) return text;
  const { digits, group } = own;
  return text.replace(/(?<=[0-9]),(?=[0-9]{2,3}(?![0-9]))/g, group).replace(/[0-9]/g, (digit) => digits[Number(digit)]);
}

const countFormats = new Map<string, Intl.NumberFormat>();

/**
 * A count as a line says it: in Western digits, grouped as the line's
 * language groups a number ("1,234개의 단어"; German's "1.234", Hindi's
 * "12,345" by Intl). The counts in its lines go by the language alone — a
 * menu foot's word and character counts keep "1,236개의 단어" with the
 * account's "숫자 형식" set to 1.000.000,00, while the same page's number
 * values read "1.234,5" — so that format reaches a number value only
 * (formatNumberValue), never a count, and the browser's own locale neither.
 * Arabic writes its other counts in Western digits
 * too; a menu foot puts its own digits over them (ownDigits).
 */
export function countText(count: number, language?: string): string {
  const locale = activeIntlLocale(language);
  let format = countFormats.get(locale);
  if (!format) {
    format = new Intl.NumberFormat(new Intl.Locale(locale, { numberingSystem: "latn" }).toString());
    countFormats.set(locale, format);
  }
  return format.format(count);
}

/**
 * The values a line names an address by — a server's or a site's, a link, an
 * email. In a screen that reads from the right such a value is set apart as
 * one run read from the left (U+2066 … U+2069), as an address bar shows it:
 * laid out with the line's own words, "127.0.0.1:18984/site/s" read
 * "site/s/127.0.0.1:18984". The words around it still read from the right.
 * A line made to be copied — a prompt for an agent — passes `copied` and
 * keeps the address bare, so what is pasted is the address itself.
 *
 * Any other name or words a line is given are set apart there too, by the
 * rule every service's lines keep (shared-web countedWords.ts): "Plans (v2)."
 * keeps its bracket and its full stop at its end, and of two English names the
 * first stands first. A line kept as a name — a copy's, a new property's — or
 * sent on is `copied` as well: what is kept, copied and looked for holds none
 * of these marks.
 */
const ADDRESS_VALUES = new Set(["address", "host", "origin", "domain", "url", "email"]);

/**
 * The translation catalogs' one way of writing a value: a line's `{{count}}`,
 * the number its plural is chosen by, written as countText writes it in the
 * line's language; an address read from the left (ADDRESS_VALUES); a line's
 * `{{fileName}}`, a file's name, as fileNameInLine has it: as it shows, set
 * apart where its direction could mix with the line's (a file's name under
 * another value name is given so already); and every other value as it was
 * given (a count under another name is given as countText already), set apart
 * where the screen reads from the right. It stands in for i18next's own formatter, which
 * reads only a named format ("{{value, number}}") the catalogs never write,
 * and i18next asks it for each of a line's values (interpolation.alwaysFormat).
 */
export const countFormatter: FormatterModule = {
  type: "formatter",
  init() {},
  add() {},
  addCached() {},
  format: (value, _format, language, options) => {
    const name: unknown = options?.interpolationkey;
    if (name === "count" && typeof value === "number" && Number.isFinite(value)) return countText(value, language);
    if (typeof value === "string" && value && typeof name === "string" && ADDRESS_VALUES.has(name)
      && !options?.copied && appReadsFromRight()) return `\u2066${value}\u2069`;
    if (typeof value === "string" && name === "fileName" && !options?.copied) return fileNameInLine(value);
    return typeof value === "string" && !options?.copied && appReadsFromRight() ? heldAsSaid(value) : value;
  },
};

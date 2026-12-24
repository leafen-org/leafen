// A spreadsheet's locale and the formats its numbers are put in by it (File › Settings › Locale), whatever language the
// screens speak: the currency its toolbar's button shows and puts in, Format › Number's accounting, currency, date,
// time and date time, and the money, date and date-time columns of Insert › Prebuilt tables. An Excel file has no place
// for one, so the drive keeps it beside the file (sheetFileLocale.ts), and one that has none is shown in the person's:
// the language they chose, in the region their browser names it in, else the region it is most spoken in (English the
// United States', Korean Korea's, German Germany's). The editor's engine draws the cells in the same locale (the Office
// Editor's engine-fit.js gives it): its digits grouped and its fraction parted as the locale writes them, and a time's
// half of the day in its words, as the samples say; the light view, which shows the workbook till the engine has it,
// writes them so too (lightRegion). How a locale writes a day, an hour, a number and an amount is asked of the browser,
// and known here of those it holds nothing of (localesUnheld.ts).
import { LOCALE_PROPERTY, localeOf, localeTag, sheetLocale } from "@leafen/shared-web/workbookLocale";
import { amountIn, dayParts, hourParts, numberMarks, unheld } from "./localesUnheld";

/** What a workbook's numbers are put in, by its locale. */
export type SheetFormats = {
  /** The currency's sign, as the toolbar's button shows it: "$", "₩", "€". */
  symbol: string;
  /** Accounting: the sign at the cell's start and the number at its end, one below nought in brackets (or after a minus where the sign follows the number). */
  accounting: string;
  currency: string;
  currencyRounded: string;
  date: string;
  time: string;
  dateTime: string;
  /** A prebuilt table's date-and-time column: its date and the hour and minute. */
  tableDateTime: string;
  /** Each as Format › Number shows it beside its line: 1000.12 (-1000.12 in accounting and financial), 10.12% and 26 September 2008 at 15:59:00. */
  samples: {
    number: string; percent: string; scientific: string; accounting: string; financial: string; currency: string; currencyRounded: string;
    date: string; time: string; dateTime: string;
  };
};

// The regions whose currency isn't the one named after them (a currency's code begins with its region's), and those
// with more than one named after them. Any other region's is the one named after it that the browser knows.
const shared: Record<string, string> = {
  EUR: "AD AT AX BE BG BL CY DE EE ES FI FR GF GP GR HR IE IT LT LU LV MC ME MF MQ MT NL PM PT RE SI SK SM TF VA XK YT",
  USD: "AS BQ EC FM GU IO MH MP PR PW SV TC TL UM VG VI", XOF: "BF BJ CI GW ML NE SN TG", XAF: "CF CG CM GA GQ TD",
  XCD: "AG AI DM GD KN LC MS VC", XPF: "NC PF WF", AUD: "CC CX HM KI NF NR TV", NZD: "CK NU PN TK", GBP: "GG GS IM JE",
  DKK: "FO GL", NOK: "BV SJ", CHF: "LI", ILS: "PS", MAD: "EH", CUP: "CU", SLE: "SL", ZWG: "ZW",
};

// Where a region's amounts and times are written otherwise than the browser's own data does: Taiwan's dollar as NT$,
// Australia's hours on 24 (26/09/2008 15:59:00).
const signs: Record<string, string> = { TW: "NT$" };
const dayOn24 = new Set(["AU"]);
// The day a spreadsheet writes in these otherwise than the browser's own data has it, year, month and day in the order its
// engine reads them typed in too (the Office Editor's craft-regions.mjs makes the engine's regions of the formats here).
const daysWritten: Record<string, string> = {
  "ar-EG": "yyyy/mm/dd", "as-IN": "dd/mm/yyyy", "be-BY": "dd.mm.yyyy", "bg-BG": "dd.mm.yyyy", "bn-IN": "dd/mm/yyyy", "ca-ES": "dd/mm/yyyy", "da-DK": "dd/mm/yyyy",
  "el-GR": "dd/mm/yyyy", "en-AU": "dd/mm/yyyy", "es-CL": "d/m/yyyy", "es-CO": "d/m/yyyy", "es-MX": "d/m/yyyy", "gu-IN": "dd/mm/yyyy", "he-IL": "dd/mm/yyyy",
  "hi-IN": "dd/mm/yyyy", "hr-HR": "d.m.yyyy.", "hu-HU": "yyyy.mm.dd.", "kn-IN": "dd/mm/yyyy", "mk-MK": "dd.mm.yyyy", "ml-IN": "dd/mm/yyyy", "mn-MN": "yyyy-mm-dd",
  "mr-IN": "dd/mm/yyyy", "my-MM": "dd-mm-yyyy", "or-IN": "dd/mm/yyyy", "pa-IN": "dd/mm/yyyy", "pl-PL": "yyyy-mm-dd", "sk-SK": "d.m.yyyy", "sr-RS": "dd.mm.yyyy.",
  "ta-IN": "dd/mm/yyyy", "te-IN": "dd/mm/yyyy", "tr-TR": "dd.mm.yyyy", "vi-VN": "dd/mm/yyyy", "zh-HK": "yyyy\"年\"m\"月\"d\"日\"",
};

/** A region's currency, "" where none is known. */
function currencyOf(region: string | undefined): string {
  if (!region) return "";
  const own = Object.keys(shared).find((code) => shared[code].split(" ").includes(region));
  if (own) return own;
  const known = (Intl as { supportedValuesOf?: (key: string) => string[] }).supportedValuesOf?.("currency") ?? [];
  return known.find((code) => code.startsWith(region)) ?? "";
}

const gaps = /[\s\u00a0\u202f]+/gu;
/** The marks that set a run's direction, which a format has no need of. */
export const directions = /[\u200e\u200f\u061c]/gu;
/** A part between others, as a format writes it: a mark spreadsheets read as itself as it is, any other quoted. */
const literal = (words: string): [string, string] => {
  const plain = words.replace(directions, "").replace(gaps, " ");
  return [/^[ .,/:-]*$/u.test(plain) ? plain : `"${plain}"`, plain];
};

/** A sample written with a comma between thousands and a point before the fraction, as the locale parts them instead. */
function numerals(locale: string): (sample: string) => string {
  const { group, decimal } = numberMarks(locale);
  return (sample) => sample.replace(/[,.]/gu, (mark) => (mark === "," ? group : decimal));
}

/** The currency's sign, where it goes and what parts it from the number, as the locale writes an amount. */
type Money = Pick<SheetFormats, "symbol" | "accounting" | "currency" | "currencyRounded"> & { samples: [string, string, string] };
function money(locale: string, currency: string, local: (sample: string) => string, region = ""): Money {
  const { sign: said, before, between } = amountIn(locale, currency, currency === currencyOf(localeOf(locale)?.maximize().region));
  // Its own sign, without the marks that set its direction; Japan's yen the narrow one.
  const symbol = signs[region] ?? (said.replace(directions, "").replace("￥", "¥").trim() || currency);
  const gap = between.replace(gaps, " ").includes(" ") ? " " : "";
  const put = (number: string, sign: string) => (before ? `${sign}${gap}${number}` : `${number}${gap}${sign}`);
  const sign = `"${symbol}"`;
  // Excel's accounting formats, as its own for a sign before the number and after it.
  const accounting = before ? `_(${sign}* #,##0.00_);_(${sign}* (#,##0.00);_(${sign}* "-"??_);_(@_)`
    : `_-* #,##0.00${gap}${sign}_-;-* #,##0.00${gap}${sign}_-;_-* "-"??${gap}${sign}_-;_-@_-`;
  return {
    symbol, accounting, currency: put("#,##0.00", sign), currencyRounded: put("#,##0", sign),
    samples: [before ? `${symbol} (${local("1,000.12")})` : `- ${local("1,000.12")}${gap}${symbol}`, put(local("1,000.12"), symbol), put(local("1,000"), symbol)],
  };
}

/** Pairs of a format's part and what it says of 26 September 2008 at 15:59:00. */
type Said = [string, string][];
const join = (said: Said): [string, string] => [said.map(([code]) => code).join(""), said.map(([, words]) => words).join("")];

const day2008: Record<string, string> = { yyyy: "2008", mm: "09", m: "9", dd: "26", d: "26" };

/** A day as the locale writes it in numbers, the year in four digits; the full stop a Korean date ends with left out. */
function dayOf(locale: string): Said {
  const written = daysWritten[locale];
  if (written) return written.split(/(y+|m+|d+)/u).filter(Boolean).map((code): Said[number] => [code, day2008[code] ?? code.replaceAll('"', "")]);
  const said: Said = (dayParts(locale) ?? dayParts("en-US")!).flatMap(({ type, value }): Said => {
    if (type === "year") return [["yyyy", "2008"]];
    if (type === "month") return [value.length > 1 ? ["mm", "09"] : ["m", "9"]];
    if (type === "day") return [value.length > 1 ? ["dd", "26"] : ["d", "26"]];
    return type === "literal" ? [literal(value)] : [];
  });
  while (said.length && !/[ymd]/u.test(said[said.length - 1][0])) said.pop();
  return said;
}

/**
 * An hour as the locale writes it: on a clock of twelve hours with the locale's words for the half of the day, before
 * the hour and a space (오후 3:59:00, 下午 3:59:00) or after it (3:59:00 PM). A date and time (`dated`) keeps the
 * words that go before the hour; where they go after it, it is written on 24 hours (9/26/2008 15:59:00), as it is
 * with a `clock` of 24 hours.
 */
function hourOf(locale: string, { seconds = true, dated = false, clock = 12 }: { seconds?: boolean; dated?: boolean; clock?: 12 | 24 } = {}): Said {
  const parts = hourParts(locale);
  const at = parts.findIndex((part) => part.type === "hour");
  const period = parts.findIndex((part) => part.type === "dayPeriod");
  const before = period >= 0 && period < at;
  const twelve = period >= 0 && clock === 12 && (before || !dated);
  const ends = parts.findIndex((part) => part.type === (seconds ? "second" : "minute"));
  const said: Said = parts.slice(at, ends + 1).flatMap(({ type, value }): Said => {
    if (type === "hour") return [value.length > 1 ? ["hh", twelve ? "03" : "15"] : ["h", twelve ? "3" : "15"]];
    if (type === "minute") return [["mm", "59"]];
    if (type === "second") return [["ss", "00"]];
    return type === "literal" ? [literal(value)] : [];
  });
  if (!twelve) return said;
  // The words for the afternoon of the samples.
  const words = (hourParts(locale, true).find((part) => part.type === "dayPeriod")?.value ?? "PM")
    .replace(directions, "").trim();
  return before ? [["AM/PM ", `${words} `], ...said] : [...said, [" AM/PM", ` ${words}`]];
}

const made = new Map<string, SheetFormats>();

// The locale the drive keeps with the workbook open, "" where it keeps none, and who hears it change.
let kept = "";
const hearing = new Set<() => void>();
const screens = () => (typeof document === "undefined" ? "" : document.documentElement.lang) || "en";

/** The locale the drive keeps with a file, of its properties as the drive answers them; "" where it keeps none to be read. */
export function keptLocale(properties: Record<string, string> | null | undefined): string {
  const locale = localeOf(properties?.[LOCALE_PROPERTY] ?? "");
  return locale?.region ? localeTag(locale) : "";
}

/** The locale of the workbook open that is its own, the one the drive keeps with it: "" for one never given any. */
export const ownLocale = (): string => kept;

/** The locale the workbook is shown in: `tag`, else its own, else the person's, by the language the screens speak. */
export function workbookLocale(tag = kept): Intl.Locale {
  const own = localeOf(tag);
  return own?.region ? own : sheetLocale(screens());
}

/** Takes the locale the drive keeps with the workbook open as its own ("" for none), and answers the one before; what follows it hears of a change. */
export function setWorkbookLocale(tag: string): string {
  const [was, before] = [kept, localeTag(workbookLocale())];
  kept = tag;
  if (localeTag(workbookLocale()) !== before) for (const hear of [...hearing]) hear();
  return was;
}

/**
 * Has `hear` told whenever the workbook's locale changes, or the language the screens speak (the account's, read once
 * the page has started), which an engine opened meanwhile takes as it runs; answers what stops it.
 */
export function followWorkbook(hear: () => void): () => void {
  hearing.add(hear);
  const watched = typeof MutationObserver === "undefined" ? null : new MutationObserver(hear);
  watched?.observe(document.documentElement, { attributes: true, attributeFilter: ["lang"] });
  return () => {
    hearing.delete(hear);
    watched?.disconnect();
  };
}

/**
 * A workbook's region as the light view writes its numbers in, and whether it is the workbook's `own`, which its formulas
 * are worked out in; `marks`, what it writes them with, where the browser isn't to be asked.
 */
export type LightRegion = { locale: string; date: string; time: string; own: boolean; marks?: { group: string; decimal: string; am: string; pm: string } };
/** The workbook's region (of `tag` where it is given), for light-number-words.js: its locale, its short date and its time. */
export function lightRegion(tag = kept): LightRegion {
  const locale = workbookLocale(tag);
  const key = locale.toString();
  const half = (afternoon: boolean) => hourParts(key, afternoon).find((part) => part.type === "dayPeriod")?.value ?? (afternoon ? "PM" : "AM");
  const { date, time } = formatsOf(locale);
  return { locale: localeTag(locale), date, time, own: Boolean(tag), ...(unheld(key) ? { marks: { ...numberMarks(key), am: half(false), pm: half(true) } } : {}) };
}

/** The formats of the workbook open, by its locale; of a workbook for one who speaks `language`, where it is named. */
export function sheetFormats(language?: string): SheetFormats {
  return formatsOf(language === undefined ? workbookLocale() : sheetLocale(language));
}

function formatsOf(locale: Intl.Locale): SheetFormats {
  const key = locale.toString();
  const kept = made.get(key);
  if (kept) return kept;
  const currency = currencyOf(locale.region) || currencyOf(localeOf(locale.language)?.maximize().region) || "USD";
  const local = numerals(key);
  const region = locale.region ?? "";
  const { symbol, accounting, currency: amount, currencyRounded, samples: [accountingSample, sample, roundedSample] } = money(key, currency, local, region);
  const day = dayOf(localeTag(locale));
  const clock = dayOn24.has(region) ? 24 : 12;
  const [date, dateSample] = join(day);
  const [time, timeSample] = join(hourOf(key, { clock }));
  const [dateTime, dateTimeSample] = join([...day, [" ", " "], ...hourOf(key, { dated: true, clock })]);
  const [tableDateTime] = join([...day, [" ", " "], ...hourOf(key, { clock: 24, seconds: false })]);
  const formats: SheetFormats = {
    symbol, accounting, currency: amount, currencyRounded, date, time, dateTime, tableDateTime,
    samples: {
      number: local("1,000.12"), percent: local("10.12%"), scientific: local("1.01E+03"), accounting: accountingSample,
      financial: local("(1,000.12)"), currency: sample, currencyRounded: roundedSample, date: dateSample, time: timeSample, dateTime: dateTimeSample,
    },
  };
  made.set(key, formats);
  return formats;
}

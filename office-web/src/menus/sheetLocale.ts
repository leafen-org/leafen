// A spreadsheet's locale and the formats its numbers are put in by it, as Google Sheets' (File › Settings › Locale)
// whatever language the screens speak: the currency its toolbar's button shows and puts in, Format › Number's
// accounting, currency, date, time and date time, and the money, date and date-time columns of Insert › Prebuilt tables. The
// original keeps a locale with each file, at first the region of the language of the account that made it; an Excel
// file keeps none, so a workbook here takes the person's: the language they chose, in the region their browser names
// it in, else the region it is most spoken in (English the United States', Korean Korea's, German Germany's).
// The editor's engine draws the cells in the same locale (the Office Editor's engine-fit.js gives it): its digits grouped
// and its fraction parted as the locale writes them, and a time's half of the day in its words, as the samples say.

type Part = { type: string; value: string };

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
  /** A prebuilt table's date-and-time column: its date and the hour and minute, as the original's tables have it. */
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

const localeOf = (tag: string): Intl.Locale | null => {
  try {
    return new Intl.Locale(tag);
  } catch {
    return null;
  }
};

/**
 * The locale a workbook takes for a person who speaks `language`: in the region their browser names it in, else its own.
 * With no script it wasn't named with: the browser reads "en-Latn-AU" as English of no region, the United States'.
 */
export function sheetLocale(language: string): Intl.Locale {
  const spoken = localeOf(language) ?? new Intl.Locale("en");
  const named = (typeof navigator === "undefined" ? [] : navigator.languages ?? []).map(localeOf)
    .find((one) => one?.language === spoken.language && one.region);
  return new Intl.Locale(spoken.baseName, { region: named?.region ?? spoken.region ?? spoken.maximize().region });
}

// Where the original writes a region's amounts and times otherwise than the browser's own data does: Taiwan's dollar as
// NT$, Australia's day and month in two digits each and its hours on 24 (26/09/2008 15:59:00).
const signs: Record<string, string> = { TW: "NT$" };
const twoDigits = new Set(["AU"]);
const dayOn24 = new Set(["AU"]);

/** A region's currency, "" where none is known. */
function currencyOf(region: string | undefined): string {
  if (!region) return "";
  const own = Object.keys(shared).find((code) => shared[code].split(" ").includes(region));
  if (own) return own;
  const known = (Intl as { supportedValuesOf?: (key: string) => string[] }).supportedValuesOf?.("currency") ?? [];
  return known.find((code) => code.startsWith(region)) ?? "";
}

const gaps = /[\s\u00a0\u202f]+/gu;
// The marks that set a run's direction, which a format has no need of.
const directions = /[\u200e\u200f\u061c]/gu;
/** A part between others, as a format writes it: a mark spreadsheets read as itself as it is, any other quoted. */
const literal = (words: string): [string, string] => {
  const plain = words.replace(directions, "").replace(gaps, " ");
  return [/^[ .,/:-]*$/u.test(plain) ? plain : `"${plain}"`, plain];
};

/** A sample written with a comma between thousands and a point before the fraction, as the locale parts them instead. */
function numerals(locale: string): (sample: string) => string {
  let parts: Part[] = [];
  try {
    parts = new Intl.NumberFormat(locale, { numberingSystem: "latn" }).formatToParts(1000000.5);
  } catch {
    // The marks of English.
  }
  const group = parts.find((part) => part.type === "group")?.value ?? ",";
  const decimal = parts.find((part) => part.type === "decimal")?.value ?? ".";
  return (sample) => sample.replace(/[,.]/gu, (mark) => (mark === "," ? group : decimal));
}

/** The currency's sign, where it goes and what parts it from the number, as the locale writes an amount. */
type Money = Pick<SheetFormats, "symbol" | "accounting" | "currency" | "currencyRounded"> & { samples: [string, string, string] };
function money(locale: string, currency: string, local: (sample: string) => string, region = ""): Money {
  let parts: Part[];
  try {
    parts = new Intl.NumberFormat(locale, { style: "currency", currency, numberingSystem: "latn", minimumFractionDigits: 2, maximumFractionDigits: 2 }).formatToParts(1000.12);
  } catch {
    parts = [{ type: "currency", value: "$" }, { type: "integer", value: "1" }];
  }
  const at = parts.findIndex((part) => part.type === "currency");
  // Its own sign, without the marks that set its direction; Japan's yen as the original's, the narrow one.
  const symbol = signs[region] ?? ((parts[at]?.value ?? currency).replace(directions, "").replace("￥", "¥").trim() || currency);
  const before = at < parts.findIndex((part) => part.type === "integer");
  const beside = parts[before ? at + 1 : at - 1];
  const gap = beside?.type === "literal" && beside.value.replace(gaps, " ").includes(" ") ? " " : "";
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

// A day and an hour of one digit each show whether the locale writes them with two.
const probe = new Date(2008, 0, 5, 3, 4, 5);
const partsOf = (locale: string, options: Intl.DateTimeFormatOptions, at = probe): Part[] => {
  try {
    return new Intl.DateTimeFormat(locale, { ...options, calendar: "gregory", numberingSystem: "latn" }).formatToParts(at);
  } catch {
    return new Intl.DateTimeFormat("en-US", options).formatToParts(at);
  }
};
/** Pairs of a format's part and what it says of 26 September 2008 at 15:59:00. */
type Said = [string, string][];
const join = (said: Said): [string, string] => [said.map(([code]) => code).join(""), said.map(([, words]) => words).join("")];

/** A day as the locale writes it in numbers, the year in four digits; the full stop a Korean date ends with left out, as the original leaves it. */
function dayOf(locale: string, two = false): Said {
  const said: Said = partsOf(locale, { dateStyle: "short" }).flatMap(({ type, value }): Said => {
    if (type === "year") return [["yyyy", "2008"]];
    if (type === "month") return [two || value.length > 1 ? ["mm", "09"] : ["m", "9"]];
    if (type === "day") return [two || value.length > 1 ? ["dd", "26"] : ["d", "26"]];
    return type === "literal" ? [literal(value)] : [];
  });
  while (said.length && !/[ymd]/u.test(said[said.length - 1][0])) said.pop();
  return said;
}

/**
 * An hour as the locale writes it: on a clock of twelve hours with the locale's words for the half of the day, before
 * the hour and a space (오후 3:59:00, 下午 3:59:00) or after it (3:59:00 PM), as the original puts them. A date and
 * time (`dated`) keeps the words that go before the hour; where they go after it, it is written on 24 hours
 * (9/26/2008 15:59:00), as it is with a `clock` of 24 hours.
 */
function hourOf(locale: string, { seconds = true, dated = false, clock = 12 }: { seconds?: boolean; dated?: boolean; clock?: 12 | 24 } = {}): Said {
  const parts = partsOf(locale, { timeStyle: "medium" });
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
  const words = (partsOf(locale, { timeStyle: "medium" }, new Date(2008, 8, 26, 15, 59)).find((part) => part.type === "dayPeriod")?.value ?? "PM")
    .replace(directions, "").trim();
  return before ? [["AM/PM ", `${words} `], ...said] : [...said, [" AM/PM", ` ${words}`]];
}

const made = new Map<string, SheetFormats>();

/** The formats of a workbook for the person, by the language the screens speak. */
export function sheetFormats(language: string = (typeof document === "undefined" ? "" : document.documentElement.lang) || "en"): SheetFormats {
  const locale = sheetLocale(language);
  const key = locale.toString();
  const kept = made.get(key);
  if (kept) return kept;
  const currency = currencyOf(locale.region) || currencyOf(localeOf(locale.language)?.maximize().region) || "USD";
  const local = numerals(key);
  const region = locale.region ?? "";
  const { symbol, accounting, currency: amount, currencyRounded, samples: [accountingSample, sample, roundedSample] } = money(key, currency, local, region);
  const day = dayOf(key, twoDigits.has(region));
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

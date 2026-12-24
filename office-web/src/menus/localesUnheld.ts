// How the languages Chrome holds nothing of, or only a name for, write a day, an hour, a number and an amount (Unicode
// CLDR): asked of the browser, each was answered in the browser's own language, so one workbook's times and amounts were
// Korean in one browser and German in the next, or in no language's way at all. A browser that holds them says the same.
export type Part = { type: string; value: string };

/**
 * Of each language: 5 January 2008; 03:04:05, with the words for the half of the day before and after noon where its
 * clock is of twelve hours; a million and a half; and 1000.12 of its region's own currency.
 */
const WRITTEN: Record<string, [day: string, hour: string, number: string, amount: string]> = {
  as: ["5-1-2008", "{পূৰ্বাহ্ন|অপৰাহ্ন} 3.04.05", "10,00,000.5", "₹\u00a01,000.12"],
  az: ["05.01.2008", "03:04:05", "1.000.000,5", "1.000,12\u00a0₼"],
  be: ["5.01.2008", "03:04:05", "1\u00a0000\u00a0000,5", "1\u00a0000,12\u00a0Br"],
  cy: ["05/01/2008", "03:04:05", "1,000,000.5", "£1,000.12"],
  ha: ["5/1/2008", "03:04:05", "1,000,000.5", "₦\u00a01,000.12"],
  hy: ["05.01.2008", "03:04:05", "1\u00a0000\u00a0000,5", "1\u00a0000,12\u00a0֏"],
  ka: ["05.01.2008", "03:04:05", "1\u00a0000\u00a0000,5", "1\u00a0000,12\u00a0₾"],
  kk: ["05.01.2008", "03:04:05", "1\u00a0000\u00a0000,5", "1\u00a0000,12\u00a0₸"],
  km: ["5/1/2008", "3:04:05 {AM|PM}", "1,000,000.5", "1,000.12៛"],
  mk: ["5.1.2008 г.", "03:04:05", "1.000.000,5", "1.000,12\u00a0ден."],
  mn: ["2008.01.05", "03:04:05", "1,000,000.5", "₮\u00a01,000.12"],
  my: ["5/1/2008", "3:04:05", "1,000,000.5", "1,000.12\u00a0K"],
  ne: ["2008/1/5", "03:04:05", "10,00,000.5", "नेरू\u00a01,000.12"],
  nn: ["05.01.2008", "03:04:05", "1\u00a0000\u00a0000,5", "1\u00a0000,12\u00a0kr"],
  or: ["1/5/2008", "3:04:05 {AM|PM}", "10,00,000.5", "₹1,000.12"],
  pa: ["5/1/2008", "3:04:05 {AM|PM}", "10,00,000.5", "₹1,000.12"],
  si: ["2008-01-05", "03.04.05", "1,000,000.5", "රු.\u00a01,000.12"],
  sq: ["5.1.2008", "3:04:05 {p.d.|m.d.}", "1\u00a0000\u00a0000,5", "1\u00a0000,12\u00a0Lekë"],
  uz: ["05/01/2008", "03:04:05", "1\u00a0000\u00a0000,5", "1\u00a0000,12\u00a0soʻm"],
};
const written = (locale: string) => WRITTEN[locale.toLowerCase().split("-")[0]];
/** Whether the browser is not to be asked about a locale. */
export const unheld = (locale: string): boolean => written(locale) !== undefined;

const held = (locale: string): boolean => {
  try {
    return Intl.DateTimeFormat.supportedLocalesOf(locale).length > 0;
  } catch {
    return false;
  }
};
/** The locale to ask the browser about: the United States' for one it doesn't hold, which it would answer in its own language. */
const askable = (locale: string): string => (held(locale) ? locale : "en-US");

const numbered: Record<number, string> = { 2008: "year", 1: "month", 5: "day" };
const clocked: Record<number, string> = { 3: "hour", 4: "minute", 5: "second" };
/** A sample's parts: its numbers by what they are, the half of the day in braces, and what stands between. */
const partsIn = (sample: string, named: Record<number, string>, half = 0): Part[] =>
  sample.split(/(\d+|\{[^}]*\})/u).filter(Boolean).map((value) => (value.startsWith("{")
    ? { type: "dayPeriod", value: value.slice(1, -1).split("|")[half]! } : { type: named[Number(value)] ?? "literal", value }));

const asked = (locale: string, options: Intl.DateTimeFormatOptions, at: Date): Part[] =>
  new Intl.DateTimeFormat(askable(locale), { ...options, calendar: "gregory", numberingSystem: "latn" }).formatToParts(at);

/** 5 January 2008 in numbers as the locale writes it, in its parts; null where that isn't known. */
export function dayParts(locale: string): Part[] | null {
  const own = written(locale);
  if (own) return partsIn(own[0], numbered);
  return held(locale) ? asked(locale, { dateStyle: "short" }, new Date(2008, 0, 5)) : null;
}

/** 03:04:05 as the locale writes it, in its parts; with `afternoon` 15:04:05's word for the half of the day. */
export function hourParts(locale: string, afternoon = false): Part[] {
  const own = written(locale);
  return own ? partsIn(own[1], clocked, afternoon ? 1 : 0) : asked(locale, { timeStyle: "medium" }, new Date(2008, 0, 5, afternoon ? 15 : 3, 4, 5));
}

/** The marks the locale parts thousands and the fraction by. */
export function numberMarks(locale: string): { group: string; decimal: string } {
  const own = written(locale);
  if (own) return { group: /\D/u.exec(own[2])![0], decimal: own[2].at(-2)! };
  const parts = new Intl.NumberFormat(askable(locale), { numberingSystem: "latn" }).formatToParts(1000000.5);
  const mark = (type: string, otherwise: string) => parts.find((part) => part.type === type)?.value ?? otherwise;
  return { group: mark("group", ","), decimal: mark("decimal", ".") };
}

/** An amount as the locale writes it: the currency's sign, whether it goes before the number, and what stands between; `own` says that the currency is its region's. */
export function amountIn(locale: string, currency: string, own: boolean): { sign: string; before: boolean; between: string } {
  const sample = written(locale)?.[3];
  if (sample) {
    const [, first, gap, , after, last] = /^(\D*?)(\u00a0?)(\d.*\d)(\u00a0?)(\D*)$/u.exec(sample)!;
    const before = first !== "";
    return { sign: own ? (before ? first : last) : amountIn("en-US", currency, false).sign, before, between: before ? gap : after };
  }
  const parts = new Intl.NumberFormat(askable(locale), { style: "currency", currency, numberingSystem: "latn", minimumFractionDigits: 2, maximumFractionDigits: 2 }).formatToParts(1000.12);
  const at = parts.findIndex((part) => part.type === "currency");
  const before = at < parts.findIndex((part) => part.type === "integer");
  const beside = parts[before ? at + 1 : at - 1];
  return { sign: parts[at]?.value ?? currency, before, between: beside?.type === "literal" ? beside.value : "" };
}

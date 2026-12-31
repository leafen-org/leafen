import { i18next } from "@/i18n";
import type { GraphProperty } from "../../contentGraph";
import { personValue } from "@/lib/browserStorage";
import { activeNumberLocale, activeOwnDigitsLocale } from "@/lib/i18n";
import { commaIsDecimal, type NumberMarks } from "@/lib/decimalMark";
import { numberSeparators } from "@/lib/numberSeparators";
import { cutNumberText, joinNumberText, SHOWN_DECIMALS, smallNumberText } from "@/lib/numberText";
import { asciiDigitsText } from "@/lib/typedDigits";
import { readWrittenNumber } from "@/lib/writtenNumber";

/** The separators a number is written with: the account's "숫자 형식" choice, or null for the language's own. */
type ChosenSeparators = ReturnType<typeof numberSeparators>;

// The locale a percent and a currency write their digits in: the language's
// own (Arabic-Indic in Arabic), but where the account chose its "숫자 형식"
// separators, Western digits with them — a number's digits and separators
// one set, as Intl writes one ("200,000.00 د.إ.", never the mixed
// "٢٠٠,٠٠٠.٠٠").
function ownDigitsNumberLocale(chosen: ChosenSeparators = numberSeparators()) {
  return chosen ? activeNumberLocale() : activeOwnDigitsLocale();
}

function intlNumberText(formatter: Intl.NumberFormat, n: number, separators: ChosenSeparators = numberSeparators()) {
  if (!separators) return formatter.format(n);
  return formatter.formatToParts(n)
    .map((part) => part.type === "group" ? separators.group : part.type === "decimal" ? separators.decimal : part.value)
    .join("");
}

/**
 * The currencies of the "숫자 형식" menu in its order, each by its
 * API name with the code the menu shows after it.
 */
const CURRENCIES = {
  dollar: "USD", australian_dollar: "AUD", canadian_dollar: "CAD", singapore_dollar: "SGD", euro: "EUR",
  pound: "GBP", yen: "JPY", ruble: "RUB", rupee: "INR", won: "KRW", yuan: "CNY", real: "BRL", lira: "TRY",
  rupiah: "IDR", franc: "CHF", hong_kong_dollar: "HKD", new_zealand_dollar: "NZD", krona: "SEK",
  norwegian_krone: "NOK", mexican_peso: "MXN", rand: "ZAR", new_taiwan_dollar: "TWD", danish_krone: "DKK",
  zloty: "PLN", baht: "THB", forint: "HUF", koruna: "CZK", shekel: "ILS", chilean_peso: "CLP",
  philippine_peso: "PHP", dirham: "AED", colombian_peso: "COP", riyal: "SAR", ringgit: "MYR", leu: "RON",
  argentine_peso: "ARS", uruguayan_peso: "UYU", peruvian_sol: "PEN", vietnamese_dong: "VND",
  pakistani_rupee: "PKR", nigerian_naira: "NGN", bitcoin: "BTC",
} as const;
type Currency = keyof typeof CURRENCIES;

/** A number format by its API name, but "comma" for the API's "number_with_commas". */
export type NumberFormat = "number" | "comma" | "percent" | Currency;

/** Every number format, in the menu's order. */
export const NUMBER_FORMATS: NumberFormat[] = ["number", "comma", "percent", ...Object.keys(CURRENCIES) as Currency[]];
const KNOWN_NUMBER_FORMATS = new Set<string>(NUMBER_FORMATS);

/** Where the currency picked last is kept for the person, which the format menus list first. */
export const LAST_CURRENCY_KEY = "leafen:number-last-currency";

/**
 * Every number format in the order the format menus list them: the
 * currency this person last chose for a number property on this browser
 * leads the currencies, after the number, comma and percent formats, kept
 * on the device per person. A formula's or rollup's list follows
 * it without setting it; a number chart's "형식 › 숫자 형식" lists it so too.
 */
export function numberFormatsLastCurrencyFirst(): NumberFormat[] {
  const lead = normalizeNumberFormat(personValue(LAST_CURRENCY_KEY));
  if (!lead || !numberFormatCode(lead)) return NUMBER_FORMATS;
  const rest = NUMBER_FORMATS.filter((format) => format !== lead);
  const at = rest.findIndex((format) => numberFormatCode(format));
  return [...rest.slice(0, at), lead, ...rest.slice(at)];
}

/** The code the menu shows after a currency's name, as "원 (KRW)". */
export function numberFormatCode(format: NumberFormat): string | undefined {
  return format in CURRENCIES ? CURRENCIES[format as Currency] : undefined;
}

/**
 * Whether a search matches a format: by its letters in order, in any case,
 * within the format's API name — "usd" finds australian_dollar — and by
 * what the person sees too (`numberFormatShownMatch`).
 */
export function numberFormatMatches(format: NumberFormat, query: string) {
  const name = format === "comma" ? "number_with_commas" : format;
  let at = 0;
  for (const letter of query.toLowerCase()) {
    at = name.indexOf(letter, at) + 1;
    if (!at) return numberFormatShownMatch(format, query);
  }
  return true;
}

// Folded for a search: lower case, accents dropped.
const searchFolded = (text: string) => text.normalize("NFD").replace(/\p{M}/gu, "").normalize("NFC").toLowerCase();

/**
 * Whether a search stands anywhere in what a format shows the person: its
 * name in their language as the menus list it, a currency's code ("KRW")
 * and the sign its cells write it with ("₩", "US$", "₿"). Two people
 * trying a CRM could not find 원 (KRW) by "원", "KRW" or "달러".
 */
function numberFormatShownMatch(format: NumberFormat, query: string) {
  const search = searchFolded(query.trim());
  if (!search) return false;
  const shown = [i18next.t(`propertyTypeConfig:numberFormats.${format}`), numberFormatCode(format), currencySign(format)];
  return shown.some((words) => Boolean(words) && searchFolded(String(words)).includes(search));
}

/**
 * Where a format a search matches stands, as a number chart's "숫자 형식
 * 필터링..." lists them: 0 where the words stand together in its API
 * name, 1 where only its letters do in order, each kept in the menu's
 * order ("in": 싱가포르 달러 · 포린트 · … · 비트코인, then 호주 달러 · 캐나다 달러 · …; "rup":
 * 루피 · 루피아 · 파키스탄 루피, then 우루과이 페소); none where it doesn't match.
 */
export function numberFormatMatchRank(format: NumberFormat, query: string): 0 | 1 | undefined {
  if (!numberFormatMatches(format, query)) return undefined;
  return (format === "comma" ? "number_with_commas" : format).includes(query.toLowerCase()) || numberFormatShownMatch(format, query) ? 0 : 1;
}

export function normalizeNumberFormat(value: unknown): NumberFormat | undefined {
  if (typeof value !== "string") return undefined;
  const format = value.trim();
  if (!format) return undefined;
  if (format === "number_with_commas") return "comma";
  if (KNOWN_NUMBER_FORMATS.has(format)) return format as NumberFormat;
  return undefined;
}

type NativeNumberConfig = {
  format?: unknown;
  numberFormat?: unknown;
  notion?: { number?: { format?: unknown } };
  decimalPlaces?: unknown;
  numberDisplay?: unknown;
  numberDisplayColor?: unknown;
  numberDivideBy?: unknown;
  numberShowValue?: unknown;
};

/** The decimal places a number property offers. */
export const NUMBER_DECIMAL_PLACES = [0, 1, 2, 3, 4, 5] as const;
export const NUMBER_DISPLAY_COLORS = [
  "default", "gray", "brown", "orange", "yellow", "green", "blue", "purple", "pink", "red",
] as const;
export type NumberDisplayKind = "number" | "bar" | "ring";

/**
 * How a number property shows its values: its format and decimal places, and
 * a number, a bar or a ring filled up to "divide by" (100) in a color
 * (green), with the number beside it unless turned off.
 */
export function numberDisplayForProperty(prop: Pick<GraphProperty, "config">) {
  const config = prop.config as NativeNumberConfig;
  const decimals = typeof config.decimalPlaces === "number"
    && (NUMBER_DECIMAL_PLACES as readonly number[]).includes(config.decimalPlaces) ? config.decimalPlaces : undefined;
  const kind: NumberDisplayKind = config.numberDisplay === "bar" || config.numberDisplay === "ring" ? config.numberDisplay : "number";
  const color = typeof config.numberDisplayColor === "string"
    && (NUMBER_DISPLAY_COLORS as readonly string[]).includes(config.numberDisplayColor) ? config.numberDisplayColor : "green";
  const format = numberFormatForProperty(prop);
  // A percent bar/ring measures the fraction out of 1, with no "divide by".
  const divideBy = format === "percent" ? 1 : typeof config.numberDivideBy === "number" && Number.isFinite(config.numberDivideBy)
    && config.numberDivideBy > 0 ? config.numberDivideBy : 100;
  return {
    format, decimals, kind, color, divideBy,
    showValue: config.numberShowValue !== false,
  };
}

/** How full a value's bar or ring is: its share of "divide by", 0 to 1. */
export function numberDisplayFraction(value: unknown, divideBy: number) {
  const n = typeof value === "number" ? value : Number(value);
  if (value == null || value === "" || !Number.isFinite(n) || !(divideBy > 0)) return 0;
  return Math.min(1, Math.max(0, n / divideBy));
}

/** A number property's value as its format and decimal places show it. */
export function formatNumberForProperty(value: unknown, prop: Pick<GraphProperty, "config">) {
  const { format, decimals } = numberDisplayForProperty(prop);
  return formatNumberValue(value, format, decimals);
}

// A number property's format is its numberFormat, the key the property menus
// and the server write; an older "format" key counts only without one, so a
// format chosen later wins.
export function numberFormatForProperty(prop: Pick<GraphProperty, "config">): NumberFormat {
  const config = prop.config as NativeNumberConfig;
  return (
    normalizeNumberFormat(config.numberFormat) ??
    normalizeNumberFormat(config.format) ??
    normalizeNumberFormat(config.notion?.number?.format) ??
    "number"
  );
}

// The separators a language writes a number with, unless the account
// chooses others (numberSeparators.ts): its own locale's (Arabic "1٬234٫5"
// in Western digits), taken from a number of five whole digits: Spanish,
// Italian, Polish and others group none of four ("1000,5"), and the comma a
// group mark would fall back to is their decimal mark ("1,234,5" for 1234.5
// with commas).
const languageSeparators = new Map<string, { group: string; decimal: string }>();
function writtenSeparators(chosen: ChosenSeparators) {
  if (chosen) return chosen;
  const locale = activeOwnDigitsLocale();
  let separators = languageSeparators.get(locale);
  if (!separators) {
    const parts = new Intl.NumberFormat(locale).formatToParts(10000.5);
    separators = {
      group: parts.find((part) => part.type === "group")?.value ?? ",",
      decimal: parts.find((part) => part.type === "decimal")?.value ?? ".",
    };
    languageSeparators.set(locale, separators);
  }
  return separators;
}

/** A written number without the marks between its groups: "151,050" as "151050". */
export function ungroupedNumberText(text: string) {
  return text.replaceAll(writtenSeparators(numberSeparators()).group, "");
}

// A percent and a currency in the language's own digits (Arabic "٢٥٪؜",
// "‏١٬٢٣٤٫٥٠ US$").
const percentFormatters = new Map<string, Intl.NumberFormat>();
function percentFormatter(decimals: number | undefined, chosen: ChosenSeparators) {
  const locale = ownDigitsNumberLocale(chosen), key = `${locale} ${decimals ?? ""}`;
  let formatter = percentFormatters.get(key);
  if (!formatter) {
    formatter = new Intl.NumberFormat(locale, {
      style: "percent", useGrouping: false,
      maximumFractionDigits: decimals ?? SHOWN_DECIMALS, minimumFractionDigits: decimals ?? 0,
    });
    percentFormatters.set(key, formatter);
  }
  return formatter;
}

// A number shows: with the decimal places chosen, or else up to 12, cut from its own text
// (numberText.ts) — a number and a "number_with_commas" alike, the commas between its
// whole digits and its decimal mark in the reader's language (German "1234,5", Arabic
// "1234٫5"); a number its text writes with an exponent keeps it, cut before it
// ("1.234567891e+25", German "1,797693134862e+308"), save a small one, a plain number or
// bitcoin, shown by its exponent whatever is chosen (1e-7 shows 0.0000001), at that decimal mark. A percent is
// the reader's language's, its fraction times 100 exactly, without thousands separators
// ("1234.5%", 1/3 "33.333333333333%"); a currency its usual decimals in the reader's
// language ("US$1,234.50", "₩1,235" in Korean), and bitcoin "₿"
// before the number with commas, its minus after it ("₿-1,234.567").
// Chosen places pad with zeros ("3" with 2 places shows "3.00"). The
// separators are the account's "숫자 형식" choice where it made one.
export function formatNumberValue(value: unknown, format: NumberFormat = "number", decimals?: number) {
  const chosen = numberSeparators();
  if (value == null) return "";
  if (typeof value === "string" && value.trim() === "") return "";
  const n = typeof value === "number" ? value : Number(value);
  if (!Number.isFinite(n)) return "";
  const cut = () => cutNumberText(n, decimals ?? SHOWN_DECIMALS, decimals ?? 0);
  // A small number's digits by its exponent at the decimal mark its others take ("0,0000001" in German).
  const small = (decimal: string) => smallNumberText(n)?.replace(".", decimal);
  if (format === "number") {
    const { decimal } = writtenSeparators(chosen);
    return small(decimal) ?? joinNumberText(cut(), decimal);
  }
  if (format === "percent") return intlNumberText(percentFormatter(decimals, chosen), n, chosen);
  if (format === "comma" || format === "bitcoin") {
    const { group, decimal } = writtenSeparators(chosen);
    if (format === "comma") return joinNumberText(cut(), decimal, group);
    return `₿${small(decimal) ?? joinNumberText(cut(), decimal, group)}`;
  }
  const fixed = decimals === undefined ? {} : { minimumFractionDigits: decimals, maximumFractionDigits: decimals };
  return intlNumberText(new Intl.NumberFormat(ownDigitsNumberLocale(chosen), { style: "currency", currency: CURRENCIES[format], ...fixed }), n, chosen);
}

/**
 * Digits already worked out ("66.733", "1234.5"), a rollup's plain sum or a
 * share's before its "%", at the decimal mark every number on the screen
 * takes (writtenSeparators): one column never reads "1.234,5" in its cells
 * and "66.733%" under them, where a point groups thousands.
 */
export function plainDigitsText(digits: string) {
  return digits.replace(".", writtenSeparators(numberSeparators()).decimal);
}

/**
 * A number chart's value: a currency in the reader's short words whatever its
 * size, its sign kept ("US$13" for 12.5 dollars, "US$999", "US$556만" for
 * 5,555,555 dollars in Korean, "€0.12"); a number, one with commas, a percent
 * and bitcoin as the property's cell writes them ("5555555", "5,555,555",
 * "5555%"), as do chosen decimals.
 */
export function compactNumberValue(value: number, format: NumberFormat = "number", decimals?: number) {
  if (decimals !== undefined || format === "bitcoin" || !numberFormatCode(format) || !Number.isFinite(value)) {
    return formatNumberValue(value, format, decimals);
  }
  return compactCurrencyText(value, format);
}

/**
 * A currency in the reader's short words at any size, its sign kept and in the
 * language's own digits as its cell's (formatNumberValue): "US$1.2" for 1.23
 * dollars, "US$0.12", "US$1.2천", "₩123만" in Korean.
 */
export function compactCurrencyText(value: number, format: NumberFormat) {
  const currency = CURRENCIES[format as Currency];
  return intlNumberText(new Intl.NumberFormat(ownDigitsNumberLocale(), { notation: "compact", style: "currency", currency }), value);
}

// Move the decimal point in the numeric text rather than multiplying a
// float: "29%" typed must keep 0.29, not 0.29000000000000004.
function shiftedNumberText(value: number, places: number) {
  const [coefficient, exponent = "0"] = String(value).split("e");
  const negative = coefficient.startsWith("-");
  const [whole, fraction = ""] = coefficient.replace(/^-/, "").split(".");
  const digits = whole + fraction;
  const point = whole.length + Number(exponent) + places;
  const text = point <= 0 ? `0.${"0".repeat(-point)}${digits}`
    : point >= digits.length ? digits + "0".repeat(point - digits.length)
      : `${digits.slice(0, point)}.${digits.slice(point)}`;
  return `${negative ? "-" : ""}${text.replace(/^0+(?=\d)/, "")}`;
}

/**
 * The text a number's editor opens with, in a table's cell, a
 * page's property line and its pinned line alike: the value as its format
 * writes it, at the format's own decimals — the places chosen for the
 * property left out ("1,234.5" where the cell shows "1,234.50", "€0.12" where
 * 0.123 euros show "€0.123") — "1,234,567.891" with commas, "25.6%",
 * "₩1,234,568" for 1234567.891 won, "₿-1,234.5", "0.0000001", in the
 * separators the cell writes. It reads back (parseNumberInput) as the number
 * it shows; the editor writes nothing until something is typed, so a value
 * the text rounds keeps its own.
 */
export function numberInputText(value: unknown, prop: Pick<GraphProperty, "config">) {
  return formatNumberValue(value, numberFormatForProperty(prop));
}

/**
 * A property value typed by a person; undefined rejects invalid input. API
 * values stay raw. `grouped` is whether the points in it are those between
 * the thousands its editor opened with (numberDraft.ts).
 */
export function parseNumberInput(text: string, prop: Pick<GraphProperty, "config">, grouped = false): number | null | undefined {
  const format = numberFormatForProperty(prop);
  const number = readTypedNumber(withoutCurrencySign(text, format), grouped);
  return number != null && format === "percent" ? Number(shiftedNumberText(number, -2)) : number;
}

/**
 * The number pasted text gives a cell, read as one typed into it is
 * (readTypedNumber), its unit and its signs left out: "2시간" 2, "₩1,200"
 * 1200, "12%" 12, null for text with no number. A percent's cell takes its
 * fraction where the text has a percent sign ("12%" 0.12), and the number as
 * it stands where it has none, as a copy of such a cell writes it ("0.12").
 */
export function parsePastedNumber(text: string, prop: Pick<GraphProperty, "config">): number | null {
  const format = numberFormatForProperty(prop);
  const number = readTypedNumber(withoutCurrencySign(text, format)) ?? null;
  return number !== null && format === "percent" && asciiDigitsText(text).includes("%") ? Number(shiftedNumberText(number, -2)) : number;
}

// A currency's own sign as its cells write it ("SEK", "AED", "PEN" in
// Korean and English, "kr." in Danish), left out of what is typed into its
// cell, so the text its editor opens with reads back with a digit added.
// A reader taking the "E" of "SEK 1,234.50" for an exponent would empty
// the cell once a digit was typed at the end of the krona, dirham or sol
// its editor opened with.
const currencySigns = new Map<string, string | undefined>();
function withoutCurrencySign(text: string, format: NumberFormat) {
  const sign = format === "bitcoin" ? undefined : currencySign(format);
  return sign ? text.split(sign).join("") : text;
}

/** The sign a currency's cells write it with in the reader's language ("₩", "US$", bitcoin's "₿"); none for the others. */
function currencySign(format: NumberFormat) {
  if (format === "bitcoin") return "₿";
  const code = numberFormatCode(format);
  if (!code) return undefined;
  const locale = ownDigitsNumberLocale(), key = `${locale} ${code}`;
  if (!currencySigns.has(key)) {
    const parts = new Intl.NumberFormat(locale, { style: "currency", currency: code }).formatToParts(1);
    currencySigns.set(key, parts.find((part) => part.type === "currency")?.value);
  }
  return currencySigns.get(key);
}

// The decimal mark a person's numbers are written with (writtenSeparators):
// the account's "숫자 형식" choice's, else the language's — Arabic's "٫" the
// point asciiDigitsText reads it as.
function ownDecimalMark() {
  return asciiDigitsText(writtenSeparators(numberSeparators()).decimal);
}

/** How the person writes numbers, as one that can be read two ways is read, typed, pasted or in a CSV they bring (decimalMark.ts). */
export function writtenNumberMarks(): NumberMarks {
  return { decimalComma: ownDecimalMark() === ",", pointGroups: writtenSeparators(numberSeparators()).group === "." };
}

/**
 * A number as a person types it, read as a number cell's text is
 * (writtenNumber.ts). Where they write a decimal comma — their language's
 * (German "1.234,5") or the account's "1.000.000,00" — the point and the
 * comma swap roles first, so the text the editor opens with (numberInputText)
 * reads back as the number it shows ("123,456" 123.456, "1.234" 1234), not as
 * in English, where the 123.456 its editor opened with would be a thousand
 * times over once a digit was typed and taken back; but not in a number whose
 * point can only be its decimal mark ("0.125", "3.14159"; decimalMark.ts),
 * which would be a thousand times over that way, unless the point is one the
 * editor opened with between the thousands (`grouped`, numberDraft.ts): a
 * digit put into "1.234" makes "1.2345" 12345. In English every comma but one
 * before one or two last digits parts thousands, whatever the text shows
 * ("1,2345" 12345). Its digits in any script and full-width ("９５００００" 950000,
 * "٧٥٠" 750, "－１．５" -1.5; asciiDigitsText). Null for nothing typed, undefined
 * for no number ("abc", "--5", "12,3456,78"). Read as JavaScript reads a
 * number, "19,500" reverted the cell to what it held, saying nothing (0.2.1
 * trial).
 */
export function readTypedNumber(text: string, grouped = false): number | null | undefined {
  const marks = writtenNumberMarks();
  return readWrittenNumber(text, (number) => marks.decimalComma && (grouped && !/,|(?<!\d)0+\./u.test(number) || commaIsDecimal(number, marks)));
}

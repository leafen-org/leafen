import { i18next } from "@/i18n";
import type { GraphProperty } from "../../contentGraph";
import { personValue } from "@/lib/browserStorage";
import { activeNumberLocale, activeOwnDigitsLocale } from "@/lib/i18n";
import { numberSeparators } from "@/lib/numberSeparators";
import { cutNumberText, joinNumberText, SHOWN_DECIMALS, smallNumberText } from "@/lib/numberText";
import { asciiDigitsText } from "@/lib/typedDigits";

/** The separators a number is written with: the account's "숫자 형식" choice, or null for the language's own. */
type ChosenSeparators = ReturnType<typeof numberSeparators>;

// The locale a percent and a currency write their digits in: the language's
// own (Arabic-Indic in Arabic, as Notion's), but where the account chose its
// "숫자 형식" separators, Western digits with them — a number's digits and
// separators one set, as Intl writes one ("200,000.00 د.إ.", never the mixed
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
 * The currencies of Notion's "숫자 형식" menu in its order (seen 2026-10-01),
 * each by its Notion name with the code the menu shows after it.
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

/** A number format by its Notion name, but "comma" for Notion's "number_with_commas". */
export type NumberFormat = "number" | "comma" | "percent" | Currency;

/** Every number format, in the order of Notion's menu. */
export const NUMBER_FORMATS: NumberFormat[] = ["number", "comma", "percent", ...Object.keys(CURRENCIES) as Currency[]];
const KNOWN_NUMBER_FORMATS = new Set<string>(NUMBER_FORMATS);

/** Where the currency picked last is kept for the person, which Notion's format menus list first. */
export const LAST_CURRENCY_KEY = "leafen:number-last-currency";

/**
 * Every number format in the order Notion's format menus list them: the
 * currency this person last chose for a number property on this browser
 * leads the currencies, after the number, comma and percent formats. Notion
 * keeps it on the device per person ("LastUsedCurrency", read from its web
 * client 2026-11-16 and seen there: 유로 fourth in Korean with the property
 * back on 숫자; a browser with none — a phone's — keeps the menu's own order,
 * 미국 달러 fourth). A formula's or rollup's list follows it without setting
 * it, as Notion's; a number chart's "형식 › 숫자 형식" lists it so too (seen
 * 2026-11-18: 원 (KRW) fourth).
 */
export function numberFormatsLastCurrencyFirst(): NumberFormat[] {
  const lead = normalizeNumberFormat(personValue(LAST_CURRENCY_KEY));
  if (!lead || !numberFormatCode(lead)) return NUMBER_FORMATS;
  const rest = NUMBER_FORMATS.filter((format) => format !== lead);
  const at = rest.findIndex((format) => numberFormatCode(format));
  return [...rest.slice(0, at), lead, ...rest.slice(at)];
}

/** The code Notion's menu shows after a currency's name, as "원 (KRW)". */
export function numberFormatCode(format: NumberFormat): string | undefined {
  return format in CURRENCIES ? CURRENCIES[format as Currency] : undefined;
}

/**
 * Whether a search matches a format. Notion's menu search finds one by its
 * letters in order, in any case, within the format's Notion name — "usd"
 * finds australian_dollar — and by nothing the person sees: "원", "KRW",
 * "달러" and "₩" find nothing in its Korean menu (seen 2026-10-01, and again
 * 2026-12-07 in Chrome, "won" finding 원 (KRW) and 노르웨이 크로네 (NOK)).
 * Leafen keeps that and finds a format by what the person sees too
 * (`numberFormatShownMatch`).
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
 * 필터링..." lists them (seen 2026-11-18 in Chrome at 1440): 0 where the
 * words stand together in its Notion name, 1 where only its letters do in
 * order, each kept in the menu's order ("in": 싱가포르 달러 · 포린트 · …
 * · 비트코인, then 호주 달러 · 캐나다 달러 · …; "rup": 루피 · 루피아 ·
 * 파키스탄 루피, then 우루과이 페소); none where it doesn't match.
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

/** The decimal places a number property offers, as Notion's (seen 2026-09-30). */
export const NUMBER_DECIMAL_PLACES = [0, 1, 2, 3, 4, 5] as const;
export const NUMBER_DISPLAY_COLORS = [
  "default", "gray", "brown", "orange", "yellow", "green", "blue", "purple", "pink", "red",
] as const;
export type NumberDisplayKind = "number" | "bar" | "ring";

/**
 * How a number property shows its values, as Notion's "속성 편집" sets it
 * (seen 2026-09-30): its format and decimal places, and a number, a bar or a
 * ring filled up to "divide by" (100) in a color (green), with the number
 * beside it unless turned off.
 */
export function numberDisplayForProperty(prop: Pick<GraphProperty, "config">) {
  const config = prop.config as NativeNumberConfig;
  const decimals = typeof config.decimalPlaces === "number"
    && (NUMBER_DECIMAL_PLACES as readonly number[]).includes(config.decimalPlaces) ? config.decimalPlaces : undefined;
  const kind: NumberDisplayKind = config.numberDisplay === "bar" || config.numberDisplay === "ring" ? config.numberDisplay : "number";
  const color = typeof config.numberDisplayColor === "string"
    && (NUMBER_DISPLAY_COLORS as readonly string[]).includes(config.numberDisplayColor) ? config.numberDisplayColor : "green";
  const format = numberFormatForProperty(prop);
  // A percent bar/ring measures the fraction out of 1; Notion omits "divide by".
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
// chooses others (numberSeparators.ts): its own locale's, as Notion's cells
// write them (Arabic "1٬234٫5" in Western digits, seen 2026-11-19), taken
// from a number of five whole digits: Spanish, Italian, Polish and others
// group none of four ("1000,5"), and the comma a group mark would fall back
// to is their decimal mark ("1,234,5" for 1234.5 with commas).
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

// A percent and a currency in the language's own digits, as Notion's cells
// write them (Arabic "٢٥٪؜", "‏١٬٢٣٤٫٥٠ US$", seen 2026-11-19).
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

// A number shows as Notion's cells show one (seen 2026-11-14): with the
// decimal places chosen, or else up to 12, cut from its own text as Notion
// cuts it (numberText.ts) — a number and a "number_with_commas" alike, the
// commas between its whole digits and its decimal mark in the reader's
// language (German "1234,5", Arabic "1234٫5", seen 2026-11-19); a small number
// written with an exponent, a plain number or bitcoin, by its exponent
// whatever is chosen (1e-7 shows 0.0000001), at that decimal mark. A percent
// is the reader's language's, its fraction times 100 exactly, without thousands separators
// ("1234.5%", 1/3 "33.333333333333%"); a currency its usual decimals in the
// reader's language ("US$1,234.50", "₩1,235" in Korean), and bitcoin "₿"
// before the number with commas, its minus after it ("₿-1,234.567").
// Chosen places pad with zeros ("3" with 2 places shows "3.00", seen
// 2026-09-30). The separators are the account's "숫자 형식" choice where it
// made one.
export function formatNumberValue(value: unknown, format: NumberFormat = "number", decimals?: number) {
  return numberValueText(value, format, decimals, numberSeparators());
}

/**
 * A number a table's calculation works out, as Notion's foot writes it (seen
 * 2026-11-30 in Chrome, 1,001 rows): in its property's format and decimal
 * places as a cell writes one, in the language's separators alone — with the
 * account's "숫자 형식" set to 1.000.000,00 the cells read "1.913,25" and
 * "₩1.500" while the foot kept "합계 2,001.25", "평균 12,345.50" and
 * "합계 ₩12,346".
 */
export function formatCalculatedNumber(value: number, format: NumberFormat, decimals?: number) {
  return numberValueText(value, format, decimals, null);
}

function numberValueText(value: unknown, format: NumberFormat, decimals: number | undefined, chosen: ChosenSeparators) {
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
 * A number chart's value as Notion's draws it: thousands and more in the
 * reader's short words, its currency kept ("US$1천" for 1,000 dollars in
 * Korean, seen 2026-11-06); a percent, or chosen decimals, as the property shows it.
 */
export function compactNumberValue(value: number, format: NumberFormat = "number", decimals?: number) {
  if (decimals !== undefined || format === "percent" || format === "bitcoin" || !Number.isFinite(value) || Math.abs(value) < 1000) {
    return formatNumberValue(value, format, decimals);
  }
  const plain = format === "number" || format === "comma";
  const currency = plain ? {} : { style: "currency" as const, currency: CURRENCIES[format as Currency] };
  // A currency in the language's own digits, as its cell (formatNumberValue).
  return intlNumberText(new Intl.NumberFormat(plain ? activeNumberLocale() : ownDigitsNumberLocale(), { notation: "compact", ...currency }), value);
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
 * The text a number's editor opens with, as Notion's in a table's cell, a
 * page's property line and its pinned line alike (measured 2026-11-30 in two
 * tabs): the value as its format writes it, at the format's own decimals —
 * the places chosen for the property left out ("1,234.5" where the cell shows
 * "1,234.50", "€0.12" where 0.123 euros show "€0.123") — "1,234,567.891" with
 * commas, "25.6%", "₩1,234,568" for 1234567.891 won, "₿-1,234.5",
 * "0.0000001", in the separators the cell writes. It reads back
 * (parseNumberInput) as the number it shows; the editor writes nothing until
 * something is typed, so a value the text rounds keeps its own.
 */
export function numberInputText(value: unknown, prop: Pick<GraphProperty, "config">) {
  return formatNumberValue(value, numberFormatForProperty(prop));
}

/** A property value typed by a person; undefined rejects invalid input. API values stay raw. */
export function parseNumberInput(text: string, prop: Pick<GraphProperty, "config">): number | null | undefined {
  const format = numberFormatForProperty(prop);
  const number = readTypedNumber(withoutCurrencySign(text, format));
  return number != null && format === "percent" ? Number(shiftedNumberText(number, -2)) : number;
}

// A currency's own sign as its cells write it ("SEK", "AED", "PEN" in
// Korean and English, "kr." in Danish), left out of what is typed into its
// cell, so the text its editor opens with reads back with a digit added.
// Notion's reader takes the "E" of "SEK 1,234.50" for an exponent: a digit
// typed at the end of the krona, dirham or sol its editor opened with
// emptied the cell (seen 2026-11-30 in two tabs).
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

/** Whether the person writes a decimal comma (ownDecimalMark), as a CSV they bring is read (csvNumbers.ts). */
export function writesDecimalComma() {
  return ownDecimalMark() === ",";
}

/**
 * A number as a person types it, read as Notion reads a number cell's text
 * (seen 2026-11-29 in a won and a plain column; 2026-11-30, a hundred-odd
 * texts each typed in two tabs at different times, all alike): one number
 * (readOneNumber), or two with a slash between them read as the first over
 * the second ("1/2" 0.5, "1,000/4" 250, "1/2,5" 0.4, "1/0" no number), a
 * slash otherwise left out ("1/2/4" 124, "/2" 2). Where the person writes a
 * decimal comma — their language's (German "1.234,5") or the account's
 * "1.000.000,00" — the point and the comma swap roles first, so the text the
 * editor opens with (numberInputText) reads back as the number it shows
 * ("123,456" 123.456, "1.234" 1234, "1.25" 1.25). Notion's reads them as in
 * English there, "123,456" 123456: the 123.456 its editor opened with, a
 * thousand times over once a digit was typed and taken back. Its digits in
 * any script and full-width ("９５００００" 950000 as Notion's, "٧٥٠" 750,
 * "－１．５" -1.5; asciiDigitsText). Null for nothing typed, undefined for
 * no number ("abc", "--5", "12,3456,78": Notion's cleared the cell and said
 * so). Read as JavaScript reads a number, "19,500" reverted the cell to what
 * it held, saying nothing (0.2.1 trial).
 */
export function readTypedNumber(text: string): number | null | undefined {
  if (!text.trim()) return null;
  const typed = asciiDigitsText(text).replace(/[−–]/gu, "-");
  if (!/\d/u.test(typed)) return undefined;
  const own = ownDecimalMark() === "," ? typed.replace(/[.,]/gu, (mark) => (mark === "." ? "," : ".")) : typed;
  const sides = own.split("/");
  if (sides.length === 2) {
    const top = readOneNumber(sides[0]), bottom = readOneNumber(sides[1]);
    if (top !== undefined && bottom !== undefined) return finiteNumber(top / bottom);
  }
  return readOneNumber(own.replaceAll("/", ""));
}

/**
 * One number's text as Notion's reader takes it (seen 2026-11-30, two tabs):
 * everything but digits, points, commas, minus signs and the letter e left
 * out ("₩1,234원" 1234, "5+3" 53, "(5)" 5, "0x10" 10, "abc12def34" 12e34,
 * "see 5" no number). A comma is the decimal mark before its last one or
 * two digits, the whole number before it grouped in threes by points or by
 * commas ("1,234,56" 1234.56, "1.234.567,89" 1234567.89, "₩2,00" 2,
 * "12,3456,78", "1,2,3" and "1.234,567,8" no number), or before more digits
 * after a whole number grouped by points ("1.234,567" 1234.567). Otherwise
 * every comma is left out and the rest read from its start as far as it
 * makes a number, its sign first ("1.234.567" 1.234, "1,234.567.8"
 * 1234.567, "1.2,345" 1.2345, "1,2345" 12345, "1-2" 1, "5-" 5, "1e3" 1000,
 * "--5" no number).
 */
function readOneNumber(text: string): number | undefined {
  const kept = text.replace(/[^\d.,eE-]/gu, "");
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

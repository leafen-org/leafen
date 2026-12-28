/**
 * A CSV as the CSV import reads it: its records, the names its first row
 * gives the columns, the type a new database's column takes at first in the
 * window (inferCSVColumnType — a CSV in a ZIP the server types by a stricter
 * rule, workspace_import_csv_values.go); and a cell's number, checkbox or day, as
 * the server reads it.
 */
import { distinctPropertyName } from "@/contentGraph";
import { bareNameOnTheWeb } from "@/components/editor/autoLinkRule";
import type { DayOrder } from "./dayOrder";
import { asciiDigitsText } from "./typedDigits";
import { csvAmountsColumn, readCSVAmount } from "./csvAmounts";
import { csvNumberText } from "./csvNumbers";
import { csvOptionColumnType, csvOptionSampleText } from "./csvOptionColumns";

import { readCSVExportDateStart } from "./csvExportDates";
import { fullYear } from "./fullYear";

/** The types a new database's column takes, in the order "CSV 열 설정" lists them; "" leaves it out. */
export const CSV_NEW_DATABASE_TYPES = [
  "title", "rich_text", "number", "select", "multi_select", "date", "checkbox", "url", "email", "phone",
] as const;

export type CSVNewDatabaseType = (typeof CSV_NEW_DATABASE_TYPES)[number];

/** The formats "날짜" offers in its submenu, the new date property's. */
export const CSV_DATE_FORMATS = ["full", "short", "month_day_year", "day_month_year", "year_month_day"] as const;

export type CSVDateFormat = (typeof CSV_DATE_FORMATS)[number];

/** A column's choice: a type, a date with the format it names, or "" to leave the column out. */
export type CSVNewDatabaseChoice = "" | CSVNewDatabaseType | `date:${CSVDateFormat}`;

/** A choice's type and, for a date, its format: "full" unless it names one. */
export function csvChoiceType(choice: CSVNewDatabaseChoice): { type: "" | CSVNewDatabaseType; dateFormat?: CSVDateFormat } {
  if (choice.startsWith("date:")) return { type: "date", dateFormat: choice.slice("date:".length) as CSVDateFormat };
  return choice === "date" ? { type: "date", dateFormat: "full" } : { type: choice as "" | CSVNewDatabaseType };
}

const NUMBER = /^[-+]?(?:\d+|\d*\.\d+)$/u;
const PERCENT = /^(?:\d+|\d*\.\d+)%$/u;
const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/u;
const SCHEME_URL = /^[a-z][a-z\d+.-]*:\/\/\S+$/iu;
const BARE_URL = /^(?:[a-z\d](?:[a-z\d-]*[a-z\d])?\.)+[a-z]{2,}(?::\d+)?(?:[/?#]\S*)?$/iu;
const URL_SCHEME = /^[a-z][a-z\d+.-]*:(?!\d)/iu;
const DASH_DATE_TIME = /^(\d{4})-(\d{1,2})-(\d{1,2})(?:[ T](\d{1,2}):(\d{2})(?::(\d{2})(?:\.\d+)?)?(Z|[+-]\d{2}:?\d{2})?)?$/iu;
const SLASH_YEAR_DATE_TIME = /^(\d{4})\/(\d{1,2})\/(\d{1,2})(?: (\d{1,2}):(\d{2})(?::(\d{2}))?)?$/u;
const SLASH_DATE_TIME = /^(\d{1,2})\/(\d{1,2})\/(\d{4})(?: (\d{1,2}):(\d{2})(?::(\d{2}))?)?$/u;
const FULL_MONTHS = ["january", "february", "march", "april", "may", "june", "july", "august", "september", "october", "november", "december"];
const FULL_MONTH_DATE = /^([a-z]+) (\d{1,2}),? (\d{4})$/iu;
const DAY_SHORT_MONTH_DATE = /^(\d{1,2})([ -])([a-z]{3})\2(\d{4})$/iu;
const DIGITS = /^\d+$/u;
const KOREAN_DATE = /^(\d{4})\s*년\s*(\d{1,2})\s*월\s*(\d{1,2})\s*일?$/u;
const YMD_DATE = /^(\d{4})\s*[-/.]\s*(\d{1,2})\s*[-/.]\s*(\d{1,2})\.?$/u;
const SHORT_YEAR_DATE = /^\d{1,2}\/\d{1,2}\/\d{2}$/u;
const YEAR_MONTH = /^(\d{4})-(\d{2})$/u;
/** A year and month that make a column one of dates by themselves (inferCSVColumnType). */
const MONTH_ALONE = /^(?:19|20)\d{2}-(?:0[1-9]|1[0-2])$/u;
const ISO_DAY = /^([12]\d{3})(?:(\d{2})(\d{2})|-W(\d{2}))?$/u;
const US_DATE = /^(\d{1,2})\s*[-/.]\s*(\d{1,2})\s*[-/.]\s*(\d{2,4})$/u;
const MONTH_DATE = /^([a-z]{3,9})\.? (\d{1,2}), (\d{4})$/iu;
const MONTHS = ["jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"];
/** The month an English word names, whole or by its first three letters, "Sept" too; 0 for another word. */
const monthNamed = (word: string) => FULL_MONTHS.findIndex((name) => [name, name.slice(0, 3), name === "september" ? "sept" : name].includes(word.toLowerCase())) + 1;
const TRUE_WORDS = new Set(["true", "yes", "y", "1", "checked", "check", "x", "on"]);
const FALSE_WORDS = new Set(["false", "no", "n", "0", "unchecked", "off"]);
/** The words that make a column a checkbox by themselves, spelled as a checkbox is written out; a column of others ("x", "y", "on", "YES") stays text, whose words a box would lose. */
const CHECKBOX_WORDS = new Set(["true", "True", "yes", "Yes", "checked", "false", "False", "no", "No", "unchecked"]);

const CSV_DELIMITERS = [",", "\t", "|", ";"];
const CSV_DELIMITER_RECORDS = 10;

/**
 * The delimiter a CSV is written with, found as the server finds it (commas,
 * tabs, pipes and semicolons): of those whose first records split into two fields or more,
 * the one whose records differ least and, among those, have the most fields.
 * A comma when none does.
 */
export function csvDelimiter(text: string, candidates: readonly string[] = CSV_DELIMITERS) {
  let best = ",", bestDifference = Number.POSITIVE_INFINITY, bestFields = 0;
  for (const candidate of candidates) {
    const records = readCSVRecords(text, CSV_DELIMITER_RECORDS, candidate);
    const fields = records.reduce((sum, record) => sum + record.length, 0) / Math.max(records.length, 1);
    const difference = records.reduce((sum, record, index) => index === 0 ? 0 : sum + Math.abs(record.length - records[index - 1]!.length), 0);
    if (fields < 2 || difference > bestDifference || fields <= bestFields) continue;
    best = candidate;
    bestDifference = difference;
    bestFields = fields;
  }
  return best;
}

/**
 * A CSV's records with a value, read as the server reads them: quoted fields
 * may hold delimiters, quotes and line breaks. At most `limit` records are read.
 */
export function readCSVRecords(text: string, limit = Number.POSITIVE_INFINITY, delimiter = csvDelimiter(text)): string[][] {
  const records: string[][] = [];
  let record: string[] = [];
  let field = "";
  let quoted = false;
  const finish = () => {
    record.push(field);
    field = "";
    if (record.some((value) => value.trim() !== "")) records.push(record);
    record = [];
  };
  for (let index = text.charCodeAt(0) === 0xfeff ? 1 : 0; index < text.length && records.length < limit; index += 1) {
    const character = text[index];
    if (quoted) {
      if (character === "\"" && text[index + 1] === "\"") {
        field += "\"";
        index += 1;
      } else if (character === "\"") {
        quoted = false;
      } else {
        field += character;
      }
    } else if (character === "\"" && field === "") {
      quoted = true;
    } else if (character === delimiter) {
      record.push(field);
      field = "";
    } else if (character === "\n" || character === "\r") {
      if (character === "\r" && text[index + 1] === "\n") index += 1;
      finish();
    } else {
      field += character;
    }
  }
  if (records.length < limit && (field !== "" || record.length > 0)) finish();
  return records;
}

/**
 * The column names the first record gives, with the server's names for blank and repeated ones: a name an
 * earlier column took takes the first free " 1", " 2", … (distinctPropertyName), as a merge names a
 * CSV's repeated columns ("Dup", "Dup 1", "Dup 2").
 */
export function csvColumnNames(first: readonly string[], width: number, names: { title: string; column: (index: number) => string }) {
  const taken = new Set<string>();
  return Array.from({ length: width }, (_, index) => {
    const name = distinctPropertyName(first[index]?.trim() || (index === 0 ? names.title : names.column(index + 1)), taken);
    taken.add(name);
    return name;
  });
}

const ISO_TIME = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$/u;

function dayKey(year: number, month: number, day: number) {
  const date = new Date(Date.UTC(year, month - 1, day));
  if (date.getUTCFullYear() !== year || date.getUTCMonth() !== month - 1 || date.getUTCDate() !== day) return null;
  return `${String(year).padStart(4, "0")}-${String(month).padStart(2, "0")}-${String(day).padStart(2, "0")}`;
}

/** A cell's number, as the server reads it: an optional sign, digits (of any script or full-width, asciiDigitsText) and a point, its commas left out. */
export function readCSVNumber(value: string): number | null {
  const normalized = asciiDigitsText(value).trim().replaceAll(",", "");
  if (!NUMBER.test(normalized)) return null;
  const parsed = Number(normalized);
  return Number.isFinite(parsed) ? parsed : null;
}

/** A cell's checkbox, as the server reads it; null for a word it doesn't take. */
export function readCSVCheckbox(value: string): boolean | null {
  const word = value.trim().toLowerCase();
  if (TRUE_WORDS.has(word)) return true;
  return FALSE_WORDS.has(word) ? false : null;
}

/**
 * A cell's day ("YYYY-MM-DD"), as the server reads it: a Korean or
 * year-first date ("2021. 3. 5." too); a month-first one, or a day-first one
 * when it can't be month-first ("13/02/2026"); a month's name; an ISO time.
 */
export function readCSVDate(value: string): string | null {
  const raw = value.trim();
  if (!raw || DIGITS.test(raw)) return null;
  for (const [pattern, order] of [[KOREAN_DATE, "ymd"], [YMD_DATE, "ymd"], [US_DATE, "mdy"]] as const) {
    const match = pattern.exec(raw);
    if (!match) continue;
    const [first, second, third] = [Number(match[1]), Number(match[2]), Number(match[3])];
    if (order === "ymd") return dayKey(first, second, third);
    const year = fullYear(match[3]);
    return dayKey(year, first, second) ?? dayKey(year, second, first);
  }
  const named = MONTH_DATE.exec(raw);
  if (named) return dayKey(Number(named[3]), monthNamed(named[1]), Number(named[2]));
  return ISO_TIME.test(raw) && !Number.isNaN(Date.parse(raw)) ? raw.slice(0, 10) : null;
}

/** A currency as an export writes one, its sign or code before it ("₩19,500", "-US$12.50", "SGD 1,234.50", "₿-1,234.567"). */
const CURRENCY_NUMBER = /^([+-]?)(?:[A-Z]{0,3}\p{Sc}|[A-Z]{3}[ \u00a0])\s*([+-]?)(\d.*)$/u;

/**
 * A cell's number as an import keeps it, in its importer's decimal mark
 * (csvNumbers.ts): a currency's number as the server reads it
 * (workspace_import_csv_values.go), a percent its number ("12%" is 12).
 */
export function readCSVImportNumber(value: string, decimalComma = false): number | null {
  // Digits of any script first, so a currency of full-width digits ("₩１９，５００") reads as the server's does.
  let text = asciiDigitsText(value).trim();
  // An amount as a ZIP's currency column writes one, in English; one who writes a decimal comma reads its point as theirs.
  const amount = decimalComma ? null : readCSVAmount(text);
  if (amount) return amount.number;
  const currency = CURRENCY_NUMBER.exec(text);
  if (currency) {
    if (currency[1] && currency[2]) return null;
    text = `${currency[1]}${currency[2]}${currency[3]}`;
  }
  const number = csvNumberText(text.replace(/%$/u, ""), decimalComma);
  if (number === null || !NUMBER.test(number)) return null;
  const parsed = Number(number);
  return Number.isFinite(parsed) ? parsed : null;
}

/** A 24-hour time to the minute ("T09:30"), "" for none, null for one that can't be. */
function csvClock(hour?: string, minute?: string) {
  if (hour === undefined || minute === undefined) return "";
  return Number(hour) < 24 && Number(minute) < 60 ? `T${hour.padStart(2, "0")}:${minute}` : null;
}

/**
 * A cell's day, or its day and time, written as a date column is read from:
 * a year-first day with dashes or
 * slashes, or a month-first one with slashes (day-first when it can't be
 * month-first), each with or without a 24-hour time after a space — or after
 * a "T" — kept to the minute; a time written with its zone keeps it; a day
 * written as Notion's export writes it ("November 1, 2026", or without the
 * comma); a day before an abbreviated month, with spaces or dashes ("5 Jan
 * 2027", "05-Jan-2027"); a day with slashes and a two-digit year ("12/31/99",
 * "13/1/27"); a year and month ("2019-02"), the month's first day. A month
 * spelled out after its day, an abbreviated one before it ("Jan 5, 2027"), a
 * Korean date, dots and a 12-hour time are not among them.
 */
export function readCSVDateTime(value: string): string | null {
  const raw = value.trim();
  const yearMonth = YEAR_MONTH.exec(raw);
  if (yearMonth) return dayKey(Number(yearMonth[1]), Number(yearMonth[2]), 1);
  if (SHORT_YEAR_DATE.test(raw)) {
    const day = numbersOfDay(raw);
    return day && (dayIn(day, "mdy") ?? dayIn(day, "dmy"));
  }
  const named = FULL_MONTH_DATE.exec(raw);
  if (named) {
    const month = FULL_MONTHS.indexOf(named[1].toLowerCase()) + 1;
    return month > 0 ? dayKey(Number(named[3]), month, Number(named[2])) : null;
  }
  const short = DAY_SHORT_MONTH_DATE.exec(raw);
  if (short) {
    const month = MONTHS.indexOf(short[3].toLowerCase()) + 1;
    return month > 0 ? dayKey(Number(short[4]), month, Number(short[1])) : null;
  }
  let match = DASH_DATE_TIME.exec(raw) ?? SLASH_YEAR_DATE_TIME.exec(raw);
  let day: string | null = null;
  if (match) {
    day = dayKey(Number(match[1]), Number(match[2]), Number(match[3]));
  } else if ((match = SLASH_DATE_TIME.exec(raw))) {
    const [first, second, year] = [Number(match[1]), Number(match[2]), Number(match[3])];
    day = dayKey(year, first, second) ?? dayKey(year, second, first);
  }
  const time = match ? csvClock(match[4], match[5]) : null;
  if (!match || !day || time === null) return null;
  const zone = match[7];
  if (!time || !zone) return `${day}${time}`;
  return `${day}${time}:00${zone.toUpperCase() === "Z" ? "Z" : zone.replace(/^([+-]\d{2}):?(\d{2})$/u, "$1:$2")}`;
}

/** A day written as two numbers and a year, one separator between them ("05/03/2026", "5.3.26"): its numbers, and what follows it. */
const NUMBERS_OF_DAY = /^(\d{1,2})([/.-])(\d{1,2})\2(\d{4}|\d{2})(\s.*)?$/u;

type NumbersOfDay = { first: string; second: string; third: string; rest: string };

function numbersOfDay(text: string): NumbersOfDay | null {
  const match = NUMBERS_OF_DAY.exec(text.trim());
  return match && { first: match[1], second: match[3], third: match[4], rest: match[5] ?? "" };
}

/** The day those numbers are in an order, a two-digit year in full (fullYear); year first only for a year of two digits ("99/12/31"), a four-digit last number the year itself. */
function dayIn({ first, second, third }: NumbersOfDay, order: DayOrder): string | null {
  if (order === "mdy") return dayKey(fullYear(third), Number(first), Number(second));
  if (order === "dmy") return dayKey(fullYear(third), Number(second), Number(first));
  return first.length === 2 && third.length === 2 ? dayKey(fullYear(first), Number(second), Number(third)) : null;
}

/** The day of a cell of a year alone, of eight digits or of an ISO week: the year's first, that day and the week's Monday ("2019", "20211102", "2027-W01"). */
function readISODay(value: string): string | null {
  const [, written, month, day, week] = ISO_DAY.exec(value.trim()) ?? [];
  if (!written) return null;
  const year = Number(written);
  if (!week) return month ? dayKey(year, Number(month), Number(day)) : dayKey(year, 1, 1);
  // The year's first week is the one January 4 is in, and each its Thursday's year's.
  const fourth = new Date(Date.UTC(year, 0, 4)), monday = 4 - (fourth.getUTCDay() + 6) % 7 + (Number(week) - 1) * 7;
  if (week === "00" || new Date(Date.UTC(year, 0, monday + 3)).getUTCFullYear() !== year) return null;
  return new Date(Date.UTC(year, 0, monday)).toISOString().slice(0, 10);
}

/**
 * A cell's date as an import keeps it: its day and time (readCSVDateTime),
 * else its day (readISODay, readCSVDate), else the start of a date as an
 * export writes it (csvExportDates.ts). A day of two numbers and a year is
 * read in its column's order (csvColumnDayOrder), else in the others, as the
 * server reads it (workspace_import_csv_dates.go workspaceImportCSVInOrder).
 */
export function readCSVImportDate(value: string, order: CSVColumnDayOrder = { dayFirst: false }): string | null {
  const inOrder = (text: string) => {
    const day = numbersOfDay(text), orders: DayOrder[] = [...(order.yearFirst ? ["ymd" as const] : []), ...(order.dayFirst ? ["dmy" as const] : []), "mdy", "dmy", "ymd"];
    const read = day && orders.reduce<string | null>((found, each) => found ?? dayIn(day, each), null);
    return read ? `${read}${day!.rest}` : text;
  };
  const whole = (text: string) => readCSVDateTime(text) ?? readISODay(text) ?? readCSVDate(text);
  const text = value.split("→").map(inOrder).join("→");
  return whole(text) ?? readCSVExportDateStart(text, readCSVDate, whole);
}

/**
 * How a date column reads its days of two numbers, decided once for the
 * column as the server decides it (workspace_import_csv_day_order.go): a cell
 * only one order makes a day of settles it; when every such cell fits both,
 * the column's date format (day/month/year, month/day/year), else the order
 * the screen writes a day in. `yearFirst` reads a day of a two-digit year so
 * when it can be ("21/11/02"): in a year/month/day column, and in one holding
 * a day no other order makes ("99/12/31") and none it doesn't. `unsettled` is
 * a column the cells left so — "both" for one whose days fit either order and
 * no format chose, "mixed" for one holding days of each order (each read the
 * one way it fits).
 */
export type CSVColumnDayOrder = { dayFirst: boolean; yearFirst?: boolean; unsettled?: "both" | "mixed" };

export function csvColumnDayOrder(cells: readonly string[], format: string | undefined, screenDayFirst: boolean): CSVColumnDayOrder {
  const days = cells.flatMap((cell) => cell.split("→")).map(numbersOfDay).filter((day) => day !== null)
    .map((day) => ({ month: dayIn(day, "mdy") !== null, day: dayIn(day, "dmy") !== null, year: dayIn(day, "ymd") !== null }));
  const yearFirst = format === "year_month_day" || (days.some((fits) => fits.year && !fits.month && !fits.day) && days.every((fits) => fits.year));
  const others = days.filter((fits) => !(yearFirst && fits.year));
  const dayOnly = others.some((fits) => fits.day && !fits.month), monthOnly = others.some((fits) => fits.month && !fits.day);
  if (dayOnly !== monthOnly) return { dayFirst: dayOnly, yearFirst };
  const formatted = format === "day_month_year" || format === "month_day_year";
  const dayFirst = formatted ? format === "day_month_year" : screenDayFirst;
  if (dayOnly) return { dayFirst, yearFirst, unsettled: "mixed" };
  return others.some((fits) => fits.day && fits.month) && !formatted ? { dayFirst, yearFirst, unsettled: "both" } : { dayFirst, yearFirst };
}

/** A URL cell as an import keeps it: one without a scheme gets "https://" ("example.com"), so it opens as a link. */
export function csvURLValue(value: string) {
  const url = value.trim();
  return !url || URL_SCHEME.test(url) ? url : `https://${url}`;
}

/**
 * The type a column's values read as, blank cells aside: a number when every
 * value is one — signed,
 * or a percent without a sign, with no thousands commas — then a checkbox
 * when every value is a word one is written out with (CHECKBOX_WORDS); else
 * an email, a URL (with a scheme or a bare domain) or a date (readCSVDateTime)
 * when at least half the values read as one, in that order; then a select or
 * a multi-select when its first rows hold a few names over and over
 * (csvOptionColumnType, no name of it longer than longestName); else text. A bare
 * name is a domain only where its host ends in a top-level domain the web has
 * (bareNameOnTheWeb): a column of files' names ("notes.txt", "report.pdf") is
 * text, one of "x.dev", "archive.zip" or "2019-memo.md" a URL.
 */
function inferCSVColumnType(values: readonly string[], longestName?: number, sample?: readonly string[]): CSVNewDatabaseType {
  const filled = values.map((value) => value.trim()).filter(Boolean);
  if (filled.length === 0) return "rich_text";
  const every = (reads: (value: string) => boolean) => filled.every(reads);
  const half = (reads: (value: string) => boolean) => filled.filter(reads).length * 2 >= filled.length;
  if (every((value) => NUMBER.test(value) || PERCENT.test(value)) || csvAmountsColumn(filled)) return "number";
  if (every((value) => CHECKBOX_WORDS.has(value))) return "checkbox";
  if (half((value) => EMAIL.test(value))) return "email";
  if (half((value) => SCHEME_URL.test(value) || (BARE_URL.test(value) && bareNameOnTheWeb(value)))) return "url";
  // Years and months ("2019-02") are dates only where every cell written so is a month from 1900 to 2099: among "2024-15" or
  // "1203-04" they are a document's or a room's numbers, which a date column would lose.
  const months = filled.every((value) => !YEAR_MONTH.test(value) || MONTH_ALONE.test(value));
  if (half((value) => readCSVDateTime(value) !== null && (months || !YEAR_MONTH.test(value)))) return "date";
  return csvOptionColumnType(values, longestName, sample) ?? "rich_text";
}

/**
 * The records a select's names are read from (csvOptionColumns.ts): those
 * the file's first bytes hold, read with the file's delimiter, the header
 * among them and the last as far as those bytes reach.
 */
export function csvOptionSampleRecords(text: string): string[][] {
  return readCSVRecords(csvOptionSampleText(text), Number.POSITIVE_INFINITY, csvDelimiter(text));
}

/**
 * The type each column of a new database takes at first: each as its rows
 * read, and the first read as text the title — a number, date, checkbox,
 * email, URL or select column before it keeps its type. With no column read as text none is the title, and one is
 * chosen before the import can start. A merge's new properties read their
 * columns so too, a select's names no longer than longestName. A select's
 * names are counted in sample's records (csvOptionSampleRecords), every
 * other type read from all the rows.
 */
export function defaultCSVNewDatabaseChoices(
  records: readonly string[][], width: number, longestName?: number, sample: readonly string[][] = records,
): CSVNewDatabaseChoice[] {
  const rows = records.slice(1);
  const sampled = sample.slice(1);
  const choices: CSVNewDatabaseChoice[] = Array.from({ length: width }, (_, column) => (
    inferCSVColumnType(rows.map((row) => row[column] ?? ""), longestName, sampled.map((row) => row[column] ?? ""))
  ));
  const title = choices.indexOf("rich_text");
  return title < 0 ? choices : choices.map((choice, index) => index === title ? "title" : choice);
}

/**
 * A column of the table an import makes, as the preview shows it: its
 * property's type, the CSV column that fills it, if any (-1), and for a date
 * its format and how its days of two numbers read (csvPreviewDayOrders).
 */
export type CSVPreviewColumn = {
  key: string; name: string; type: string; source: number; title?: boolean;
  dateFormat?: string; dayOrder?: CSVColumnDayOrder;
};

/** The columns of a new database as the preview shows them: its title first, the rest in the CSV's order. */
export function csvNewPreviewColumns(headers: readonly string[], choices: readonly CSVNewDatabaseChoice[]): CSVPreviewColumn[] {
  const columns = choices.flatMap((choice, index): CSVPreviewColumn[] => choice ? [{
    key: `column-${index}`, name: headers[index] ?? "", type: csvChoiceType(choice).type, source: index,
    title: choice === "title", dateFormat: csvChoiceType(choice).dateFormat,
  }] : []);
  return [...columns.filter((column) => column.title), ...columns.filter((column) => !column.title)];
}

/** The preview's columns with each date column's day order, read from the rows the import takes. */
export function csvPreviewDayOrders(columns: readonly CSVPreviewColumn[], rows: readonly (readonly string[])[], screenDayFirst: boolean): CSVPreviewColumn[] {
  return columns.map((column) => column.type !== "date" || column.source < 0 ? column : {
    ...column, dayOrder: csvColumnDayOrder(rows.map((row) => row[column.source] ?? ""), column.dateFormat, screenDayFirst),
  });
}

/** A file's name without its extension, as the preview names the table. */
export function csvFileTitle(name: string) {
  return name.replace(/\.csv$/iu, "");
}

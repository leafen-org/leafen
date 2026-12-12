import { compareNaturalText } from "./natural-order.mjs";
import { dateSortKey } from "./queryDatePolicy";
import { isDateLike, optionIds, optionIndex } from "./queryFilterPolicy";
import type { QueryAdapters, QueryPage, QueryProperty } from "./queryTypes";

/** Comparable key for sorting: number for numeric/ordinal types, else lowercased text. */
export function sortKey(row: QueryPage, prop: QueryProperty, a: QueryAdapters): number | string {
  const v = a.cellValue(row, prop);
  if (prop.type === "select" || prop.type === "status" || prop.type === "multi_select") {
    const ids = optionIds(v);
    return ids.length ? optionIndex(prop, ids[0]) : Number.MAX_SAFE_INTEGER;
  }
  if (prop.type === "number" || prop.type === "unique_id") {
    // Cleared (null) and never-set (undefined) cells both sort last; without the
    // explicit empty check `Number(null)` would coerce to 0 and interleave
    // cleared cells among real zeros.
    if (v == null || v === "") return "\uffff";
    const n = Number(v);
    return Number.isFinite(n) ? n : "\uffff";
  }
  // A formula or a rollup giving a number sorts as one, not as its text, an
  // infinite one too, past every other (-Infinity, 0, Infinity, then the
  // empty one); one that is no number has no order
  // (UNORDERED_SORT_KEY).
  if ((prop.type === "formula" || prop.type === "rollup") && typeof v === "number") {
    return Number.isNaN(v) ? UNORDERED_SORT_KEY : v;
  }
  if (prop.type === "checkbox") return v ? 1 : 0;
  // A verification sorts by when it runs out, one verified indefinitely after
  // every dated one, an unverified page last (the server's
  // databaseQueryVerificationSortKey).
  if (prop.type === "verification") {
    const record = v && typeof v === "object" ? v as { state?: unknown; date?: { end?: unknown } | null } : null;
    if (record?.state !== "verified" && record?.state !== "expired") return "\uffff";
    const end = record.date?.end;
    return end != null && end !== "" ? dateSortKey(end) || "\uffff" : "9999-12-31T23:59:59.999Z";
  }
  if (isDateLike(prop)) {
    // Time-precise key so same-day rows order by time, a time kept on no clock on the reader's.
    const k = dateSortKey(v, a.timeZone);
    return k === "" ? "￿" : k;
  }
  return a.displayText(row, prop).toLowerCase();
}

/**
 * The key of a formula's number that is no number, which orders with no
 * other: it comes after every number in either direction and before the rows
 * with no value, as the server's sort places it (databaseQueryUnorderedSortKey).
 */
export const UNORDERED_SORT_KEY = "\ufffe";

/** Where a key stands whatever the direction: 0 ordered, 1 unordered, 2 no value. */
export function sortKeyRank(key: number | string): 0 | 1 | 2 {
  return isEmptySortKey(key) ? 2 : key === UNORDERED_SORT_KEY ? 1 : 0;
}

/** Whether a sort key says the row has no value: those rows come last in either direction, so the rows with values lead whichever way it runs. */
export function isEmptySortKey(key: number | string): boolean {
  return key === "" || key === "\uffff" || key === Number.MAX_SAFE_INTEGER;
}

export function compareKeys(a: number | string, b: number | string, collator?: Intl.Collator): number {
  if (typeof a === "number" && typeof b === "number") return a < b ? -1 : a > b ? 1 : 0;
  return collator ? collator.compare(orderedPrefix(String(a)), orderedPrefix(String(b))) : compareNaturalText(a, b);
}

// How much of a text orders it, as compareNaturalText bounds it: a formula's value may be 10,000,000 characters.
const orderedPrefix = (text: string) => text.length > 8192 ? text.slice(0, 8192) : text;

/**
 * How a view orders text on its reader's screen: as the reader's language
 * orders it, numbers within by their value, a letter's case aside and its
 * accent not (on a Korean screen "_x", "-dash", "(paren)", "1.5", "2", "10",
 * "１２", Hangul, 漢字, then "a9", "a10", "Apple", "apple", "Ärger", "éclair",
 * …, "Ω", "Б", kana, the empty name last — Intl.Collator("ko", numeric)). Dates and
 * a verification's end keep their own keys (compareKeys without it).
 */
export function textSortCollator(locale: string | undefined): Intl.Collator {
  return new Intl.Collator(locale, { numeric: true, sensitivity: "accent" });
}

/** Whether a property's sort keys are text the reader's language orders, not a date's. */
export function sortsAsText(prop: QueryProperty): boolean {
  return !isDateLike(prop) && prop.type !== "verification";
}

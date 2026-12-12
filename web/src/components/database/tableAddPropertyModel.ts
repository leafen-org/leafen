import { distinctPropertyName } from "@/contentGraph";
import type { PropertyType } from "@/lib/types";

// The "+" at the end of a table's header adds a property: a name field in a new header cell
// and, under it, the types in two columns by group — the common ones, those that work from other
// values, then the ones filled in for it. Leafen's own location and last visited time, which
// nothing fills in, are not offered.
export const TABLE_ADD_PROPERTY_GROUPS: readonly (readonly PropertyType[])[] = [
  ["rich_text", "number", "select", "multi_select", "status", "date", "person", "files", "checkbox", "url", "phone", "email"],
  ["relation", "rollup", "formula", "button", "unique_id", "place", "verification"],
  ["created_time", "last_edited_time", "created_by", "last_edited_by"],
];

// A database page's "속성 추가" lists the same types in one column, in
// this order there: the common ones, then formula, relation and
// rollup, the ones filled in for it, button, place and ID.
export const ROW_PAGE_ADD_PROPERTY_TYPES: readonly PropertyType[] = [
  "rich_text", "number", "select", "multi_select", "status", "date", "person", "files", "checkbox", "url", "email", "phone",
  "formula", "relation", "rollup", "created_time", "created_by", "last_edited_time", "last_edited_by", "button", "place",
  "unique_id", "verification",
];

/**
 * A data source a new property is added to, and the kinds it takes one of
 * that it shows already: an ID property (`has`), a Verification, and the
 * Owner of a Verification pair out of Deleted properties while the
 * Verification is there (`verificationOwner`).
 */
export type NewPropertySource = { dataSourceId: string; has: boolean; verification: boolean; verificationOwner: boolean };

/** The data source's new-property facts from the properties it shows (none in Deleted properties), its own alone. */
export function newPropertySource(
  dataSourceId: string, properties: readonly { type: string; dataSourceId?: string; verificationPair?: string }[],
): NewPropertySource {
  const own = properties.filter((property) => !property.dataSourceId || property.dataSourceId === dataSourceId);
  return {
    dataSourceId,
    has: own.some((property) => property.type === "unique_id"),
    verification: own.some((property) => property.type === "verification"),
    verificationOwner: own.some((property) => property.type !== "verification" && Boolean(property.verificationPair)),
  };
}

/** What a list drawn from the source shows differently by, for a memo's key. */
export function newPropertySourceKey(source: NewPropertySource | undefined) {
  return source ? `${source.dataSourceId}:${source.has}:${source.verification}:${source.verificationOwner}` : "";
}

// newTablePropertyName is the new property's name: the one typed, else its
// type's, told apart from a name its source has already (taken) with " 1", "
// 2" …, a second "Number" being "Number 1", as the server keeps
// it (distinctPropertyName), so its column and settings show that name
// before the server answers.
export function newTablePropertyName(typed: string, typeLabel: string, taken: Iterable<string> = []) {
  return distinctPropertyName(typed.trim() || typeLabel, new Set([...taken].map((name) => name.trim())));
}

// tableAddPropertyRows lays groups out as the menu shows them: two to a row,
// each group starting a row of its own.
export function tableAddPropertyRows<Item>(groups: readonly (readonly Item[])[]): Item[][][] {
  return groups.map((group) => {
    const rows: Item[][] = [];
    for (let index = 0; index < group.length; index += 2) rows.push(group.slice(index, index + 2));
    return rows;
  });
}

export type TableAddPropertySpot = { row: number; column: number };

// tableAddPropertyMove is where an arrow key takes the chosen type among the
// rows, counted across groups: up and down within its column, a row with one
// type taking the left column; left and right to the type before or after it
// as they read, from a row's left column to the right one of the row above
// and on into the next group. It stays at the list's ends, which
// tableAddPropertyStep goes round.
export function tableAddPropertyMove(
  rows: readonly (readonly unknown[])[],
  at: TableAddPropertySpot,
  key: string,
): TableAddPropertySpot {
  if (key === "ArrowLeft" || key === "ArrowRight") {
    const right = key === "ArrowRight";
    const column = at.column + (right ? 1 : -1);
    if (column >= 0 && column < (rows[at.row]?.length ?? 0)) return { row: at.row, column };
    const row = at.row + (right ? 1 : -1);
    if (row < 0 || row >= rows.length) return at;
    return { row, column: right ? 0 : rows[row].length - 1 };
  }
  if (key !== "ArrowDown" && key !== "ArrowUp") return at;
  const row = at.row + (key === "ArrowDown" ? 1 : -1);
  if (row < 0 || row >= rows.length) return at;
  return { row, column: Math.min(at.column, rows[row].length - 1) };
}

const FORWARD: Readonly<Record<string, boolean | undefined>> = { ArrowDown: true, ArrowRight: true, ArrowUp: false, ArrowLeft: false };

// tableAddPropertyStep is where the keys take the mark: within the rows as
// tableAddPropertyMove, and every arrow around the list's ends — ↑ and ↓ from
// the first or last row, ← and → from the first or last type — through a stop
// that marks no type, the open search's place (`searchStop`), or with the
// search closed straight from the last type to the first and back. From no
// mark, ↓ and → mark the first type, ↑ and ← the last.
export function tableAddPropertyStep(
  rows: readonly (readonly unknown[])[],
  at: TableAddPropertySpot | null,
  key: string,
  searchStop: boolean,
): TableAddPropertySpot | null {
  const forward = FORWARD[key];
  if (forward === undefined) return at;
  if (!rows.length) return null;
  const end = rows.length - 1, lastColumn = rows[end].length - 1;
  const ends = { first: { row: 0, column: 0 }, last: { row: end, column: lastColumn } };
  if (!at) return forward ? ends.first : ends.last;
  const vertical = key === "ArrowDown" || key === "ArrowUp";
  const atEnd = vertical ? at.row === (forward ? end : 0)
    : forward ? at.row === end && at.column === lastColumn : at.row === 0 && at.column === 0;
  if (atEnd) return searchStop ? null : forward ? ends.first : ends.last;
  return tableAddPropertyMove(rows, at, key);
}

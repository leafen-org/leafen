import type { GraphProperty, GraphRow, GraphRowValue } from "@/contentGraph";
import { readCSVCheckbox, type CSVColumnDayOrder } from "@/lib/csvImportModel";
import { directoryInvitees, directoryPeople, personName } from "@/lib/peopleDirectory";
import type { DbProperty, FileAttachment, Page } from "@/lib/types";
import { absolutePageUrl } from "@/lib/navigation";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { evaluateFormula, evaluateRollupShownValues, evaluateRollupWithComputedDisplay, formatFormulaValue, formulaDisplay } from "./formula";
import type { FormulaBounds } from "./formulaBudget";
import { formulaDateText } from "./formulaDateText";
import { formulaTimeZone } from "./formulaDates";
import { formulaLocale } from "./formulaLocales";
import { FormulaDate, type FormulaValue } from "./formulaSyntax";
import { flatFormulaItems, formulaReferenceText, isFormulaReference } from "./formulaValues";
import { lineWithClosedMentions } from "@/lib/closedMentions";
import { rollupShownText } from "./rollupDateDisplay";
import { rollupShownFunction } from "./rollupPolicy";
import { rollupFormatProperty, rollupNumberText } from "./rollupNumberDisplay";
import { valueAsRead } from "./valueAsRead";
import { copiedDateForProperty, formatDateForProperty, instantOnViewerClock } from "./dateUtils";
import { parsePastedNumber } from "./numberFormat";
import { pastedDateColumnOrder, pastedDateValue } from "./tablePasteDates";
import { namedIn, nameKey, namedThings, type NamedThings } from "./pastedNames";
import type { PastedNames } from "./pasteNamesAsked";
import { fileAttachmentAddress, linkedFile, normalizeFileAttachments } from "./files";
import { pagesWord } from "@/lib/pagesAddressSpace.mjs";

// Copied cells read: a number "3.5", an option's name, options joined by
// "," ("MA,MB"), people's names joined by ", ", related pages' addresses
// joined by ", ", files' addresses joined by ",", "Yes" or "No", a
// formula's or a rollup's values joined by "," (formulaCopyText); a paste
// reads that back for its column's type, and what its type can't read
// leaves the cell empty.

export type TableClipboardPages = {
  /** The pages a row's relation may name, by their database. */
  pagesById: Readonly<Record<string, Page>>;
  /** What a formula or a rollup is worked out with, as its cell works it out: each database's properties and the bounds. */
  propsByDatabaseId?: Readonly<Record<string, readonly DbProperty[]>>;
  bounds?: FormulaBounds;
};

/**
 * A formula's value as a copy of its cell gives it: a list's items flat, empty
 * lists left out, between commas with no space ("true,false", "a, b,c"); a date, a
 * person or a page as its mention, "@"
 * first, alone too ("true,@대상 켬", "@2026년 1월 2일"), a date written as
 * format() writes it, on its own clock ("@2026년 1월 2일 오전 10:30 (UTC)");
 * anything else as its cell shows it.
 */
function formulaCopyText(value: FormulaValue, bounds: FormulaBounds, untitled: string) {
  const viewer = { timeZone: formulaTimeZone(undefined), locale: formulaLocale() };
  const item = (part: FormulaValue) => (part instanceof FormulaDate ? `@${formulaDateText(part, viewer)}`
    : isFormulaReference(part) ? `@${formulaReferenceText(part, untitled)}` : formatFormulaValue(part, bounds, untitled));
  return lineWithClosedMentions(flatFormulaItems(value).map(item).join(","));
}

/** A related value a rollup shows as it is, as a copy of its own cell gives it; a title without a property. */
function rolledUpText(target: DbProperty | undefined, value: unknown, pages: TableClipboardPages, bounds: FormulaBounds): string {
  switch (target?.type ?? "title") {
    case "title":
      return typeof value === "string" ? value : "";
    case "formula":
      return formulaCopyText(value as FormulaValue, bounds, untitledPageDisplayTitle("page"));
    case "checkbox":
      return value === true ? "Yes" : "No";
    case "created_time":
    case "last_edited_time":
      return value ? formatDateForProperty(instantOnViewerClock(value), target as never) : "";
    case "created_by":
    case "last_edited_by":
      return typeof value === "string" && value ? personName(value) : "";
  }
  return storedCellText(target as unknown as CopiedProperty, value, pages);
}

/** A formula's or a rollup's text as a copy of its cell gives it, worked out here. */
function computedCellText(page: Page, prop: DbProperty, pages: TableClipboardPages, bounds: FormulaBounds): string {
  const propsByDb = (pages.propsByDatabaseId ?? {}) as Record<string, DbProperty[]>;
  const pagesById = pages.pagesById as Record<string, Page>;
  const props = propsByDb[prop.databaseId] ?? [];
  if (prop.type === "formula") {
    const untitled = untitledPageDisplayTitle("page");
    const value = evaluateFormula({ row: page, prop, props, pagesById, propsByDb, bounds });
    const display = formulaDisplay(page, prop, bounds, untitled, () => value);
    // A number in the formula's own format copies as it shows.
    return display.number === undefined ? formulaCopyText(value, bounds, untitled) : display.text;
  }
  const relation = props.find((property) => property.id === prop.config?.rollupRelationPropertyId);
  const targetProps = propsByDb[relation?.config?.relationDatabaseId ?? prop.databaseId] ?? [];
  const rollupInput = { row: page, prop, sourceProps: props, targetProps, pagesById, propsByDb, bounds };
  // Related values shown as they are copy each as a copy of its own cell
  // gives it, between commas with no space.
  const shown = evaluateRollupShownValues(rollupInput);
  if (shown) {
    const texts = shown.values.map((value) => rolledUpText(shown.target as DbProperty | undefined, value, pages, bounds)).filter(Boolean);
    return lineWithClosedMentions((rollupShownFunction(prop.config) === "show_unique" ? [...new Set(texts)] : texts).join(","));
  }
  const text = rollupShownText(prop.config?.rollupFunction, evaluateRollupWithComputedDisplay(rollupInput));
  const target = targetProps.find((property) => property.id === prop.config?.rollupTargetPropertyId);
  return rollupNumberText(prop.config?.rollupFunction, text, target ? rollupFormatProperty(target, targetProps, propsByDb) : undefined, bounds.rollup);
}

type Option = { id: string; name: string };
type CopiedProperty = Pick<GraphProperty, "type" | "config">;

function options(property: CopiedProperty): Option[] {
  const raw = (property.config as { options?: unknown } | undefined)?.options;
  return Array.isArray(raw)
    ? raw.flatMap((option) => typeof option?.id === "string" && typeof option?.name === "string" ? [{ id: option.id, name: option.name }] : [])
    : [];
}

function ids(value: unknown): string[] {
  return Array.isArray(value) ? value.filter((id): id is string => typeof id === "string") : typeof value === "string" && value ? [value] : [];
}

function relationTarget(property: GraphProperty) {
  return (property.config as { relationDatabaseId?: string } | undefined)?.relationDatabaseId ?? property.dataSourceId;
}

/**
 * A formula's or a rollup's text as a copy of its cell gives it, worked out
 * for the row's page with its database's own property, which names the
 * properties prop() reads, as its cell is.
 */
export function computedValueText(rowId: string, property: DbProperty, pages: TableClipboardPages): string {
  const page = pages.pagesById[rowId];
  const prop = pages.propsByDatabaseId?.[property.databaseId]?.find((candidate) => candidate.id === property.id) ?? property;
  return page && pages.bounds ? computedCellText(page, prop, pages, pages.bounds) : "";
}

/** A cell's text as a copy gives it to other apps. */
export function tableCellText(property: GraphProperty, row: GraphRow, pages: TableClipboardPages): string {
  // What is worked out reads as the row's page shows it.
  switch (property.type) {
    case "title":
      return pages.pagesById[row.id]?.title ?? String(row.values[property.id]?.value ?? "");
    case "formula":
    case "rollup":
      return computedValueText(row.id, { ...property, databaseId: property.dataSourceId } as unknown as DbProperty, pages);
    case "created_time":
      return row.createdAt ? formatDateForProperty(instantOnViewerClock(row.madeAt ?? row.createdAt), property as never) : "";
    case "last_edited_time":
      return row.updatedAt ? formatDateForProperty(instantOnViewerClock(row.updatedAt), property as never) : "";
    case "created_by":
      return row.createdBy ? personName(row.createdBy) : "";
    case "last_edited_by":
      return row.lastEditedBy ? personName(row.lastEditedBy) : "";
    case "checkbox":
      // An untouched box copies as "No" too.
      return row.values[property.id]?.value === true ? "Yes" : "No";
    case "unique_id": {
      const number = row.values[property.id]?.value;
      if (number === null || number === undefined || number === "") return "";
      const prefix = (property.config as { idPrefix?: string } | undefined)?.idPrefix?.trim();
      return prefix ? `${prefix}-${number}` : String(number);
    }
  }
  // A status that sets none copies its default, as the cell shows it (valueAsRead).
  return storedCellText(property, valueAsRead(row, property, row.values[property.id]?.value), pages);
}

/** A stored value's text as a copy of a cell of its property gives it. */
function storedCellText(property: CopiedProperty, stored: unknown, pages: TableClipboardPages): string {
  if (stored === null || stored === undefined || stored === "") return "";
  switch (property.type) {
    case "select":
    case "status":
    case "multi_select": {
      const byId = new Map(options(property).map((option) => [option.id, option.name]));
      return ids(stored).map((id) => byId.get(id) ?? "").filter(Boolean).join(",");
    }
    case "person":
      return ids(stored).map((id) => personName(id)).filter(Boolean).join(", ");
    case "relation":
      // A related page copies as its address, which a paste reads back.
      return ids(stored).filter((id) => pages.pagesById[id] && !pages.pagesById[id].inTrash)
        .map((id) => absolutePageUrl(id)).join(", ");
    case "date":
      return copiedDateForProperty(stored, property as never);
    case "files":
      // A linked file copies as its address, as written where that opens
      // nothing ("abc"); one uploaded here, which has no
      // lasting address of its own, as its stored one or else its name.
      return normalizeFileAttachments(stored).map((file) => (file.source === "external"
        ? fileAttachmentAddress(file) || file.url.trim() : /^https?:\/\//iu.test(file.url) ? file.url : file.name)).filter(Boolean).join(",");
    default:
      return typeof stored === "object" ? "" : String(stored);
  }
}

const READ_ONLY = new Set(["formula", "rollup", "unique_id", "created_time", "last_edited_time", "created_by", "last_edited_by",
  "button", "verification", "place"]);

/** Whether a paste writes this column: not what is worked out. A files column takes addresses alone (pastedFiles). */
export function tableColumnTakesPaste(property: GraphProperty) {
  return !READ_ONLY.has(property.type);
}

/**
 * The files a files cell takes from pasted text: one linked file named by its
 * address, as the add window's link tab makes it, or one for each where the
 * text is a copy of a files cell, its addresses joined by commas. Null for
 * other words: no file comes of them, and the cell keeps what it holds.
 */
export function pastedFiles(text: string): FileAttachment[] | null {
  const typed = text.trim(), linked = (address: string) => {
    const file = linkedFile(address);
    return /\s/u.test(address) || !fileAttachmentAddress(file) ? null : file;
  };
  const each = typed.split(/\s*,\s*/u).filter(Boolean).map(linked);
  if (each.length > 1 && each.every((file) => file !== null)) return each;
  const one = linked(typed);
  return one && [one];
}

/** The options, the people or the pages a column's pasted text may name, read once for all its cells (pastedLines). */
export function columnNames(property: GraphProperty, pages: TableClipboardPages): NamedThings {
  if (property.type === "relation") {
    const target = relationTarget(property);
    return namedThings(Object.values(pages.pagesById).flatMap((page) => inDatabase(page, target) ? [{ id: page.id, name: page.title ?? "" }] : []));
  }
  if (property.type !== "person") return namedThings(options(property));
  // By a name first, then by an address, those only invited having no other name.
  const people = directoryPeople();
  return namedThings([...people.map((person) => ({ id: person.userId, name: person.displayName ?? "" })),
    ...[...people, ...directoryInvitees()].map((person) => ({ id: person.userId, name: person.email ?? "" }))]);
}

function inDatabase(page: Page | undefined, databaseId: string | undefined) {
  return page?.parentType === "database" && page.parentId === databaseId && !page.inTrash;
}

/**
 * The value pasted text gives a cell of this column, null when its type reads
 * nothing in it; a date's days of two numbers in the order its pasted column
 * reads them (`dayOrder`, tablePasteDates.ts), the cell's own when it is alone.
 * The people and the pages it names that aren't found go to `names`, which
 * also gives the people found by asking (pasteNamesAsked.ts).
 */
export function tableCellFromText(property: GraphProperty, text: string, pages: TableClipboardPages, dayOrder?: CSVColumnDayOrder, names?: PastedNames,
  known: () => NamedThings = () => columnNames(property, pages)): GraphRowValue {
  const typed = text.trim();
  const value = (next: unknown): GraphRowValue => ({ type: property.type, value: next });
  const named = (ids: readonly string[]) => value(ids.length ? ids : null);
  if (!typed) return value(null);
  switch (property.type) {
    case "number":
      return value(parsePastedNumber(typed, property));
    case "checkbox":
      return value(readCSVCheckbox(typed) ?? false);
    case "select":
    case "status":
      return value(known().byKey.get(nameKey(typed)) ?? null);
    case "multi_select":
      return named(namedIn(typed, known()));
    case "person":
      return named(namedIn(typed, known(), names?.people, (part) => names?.found.get(nameKey(part))));
    case "relation":
      // A page's address (as a copy gives it, in either form) or its name.
      return named(namedIn(typed, known(), names?.pages, (part) => {
        const under = /\/pages\/([^/?#\s]+)/u.exec(part)?.[1];
        const id = /\/p\/([^/?#\s]+)/u.exec(part)?.[1] ?? (under && !pagesWord(under) ? under : undefined);
        return id && inDatabase(pages.pagesById[id], relationTarget(property)) ? id : undefined;
      }));
    case "date": {
      const dateFormat = (property.config as { dateFormat?: string } | undefined)?.dateFormat;
      return value(pastedDateValue(typed, dateFormat, dayOrder ?? pastedDateColumnOrder([typed], dateFormat)));
    }
    default:
      return value(typed);
  }
}

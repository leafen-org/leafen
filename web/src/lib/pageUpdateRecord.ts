import type { PageHistorySnapshotResponse } from "@/pageHistoryWire.generated";
import { addedText, type PageUpdateDiff } from "./pageUpdates";
import { untitledPageDisplayTitle } from "./pageTitle";
import { richTextParts, type RichTextParts } from "./richTextSummary";
import type { TextSpan } from "./types";

// A database page's record update: what it changed of its properties and its
// title, as the updates tab and the workspace's updates list a row's edit
// apart from its body's: each changed property's icon and
// name over its new value — a text's added words marked as a line's are, an
// option as its chip, a number as it reads — in the database's order, then
// the title under its property's name. A value cleared shows what it was,
// struck, as the workspace's updates show it. A relation names the pages it
// gained, each on a line, and those it lost, struck — those gained marked
// where it held pages before (pageUpdateRelation). A formula or a rollup,
// worked out from the rest, is no change of the page's own.

/** A database's property, as a version's values are shown with (PageHistoryProperties). */
export type PageUpdateRecordProperty = { id: string; name: string; type: string; position?: string; config?: Record<string, unknown> };

export type PageUpdateProperty = {
  property: PageUpdateRecordProperty;
  /** Its value before the update and after it, as the page's history keeps them. */
  before: unknown;
  after: unknown;
  /** A text value's words split around what the update added to them, and its spans so (richTextSummary.ts). */
  words?: RichTextParts<string>;
  spans?: RichTextParts<TextSpan[]>;
  /** Cleared: its old value shows, struck. */
  cleared?: true;
  /** A relation's pages the update gave it and took from it. */
  relation?: PageUpdateRelation;
  /** The page was made with this list given as empty: its name stands over nothing. */
  blank?: true;
};

/** A related page an update names, by its name for the reader. */
export type PageUpdateRelationPage = { id: string; title: string };

/**
 * What an update did to a relation: the pages it gained and those it lost,
 * by name, in the relation's order, those the reader can't open — closed to
 * them or in the trash now — left out; the pages gained are marked as added
 * where it held a page they can open before. A change that names none of
 * its pages shows its property all the same: "비어 있음" under it where it
 * held one they can open before (marked), nothing where it held none.
 */
export type PageUpdateRelation = { added: PageUpdateRelationPage[]; removed: PageUpdateRelationPage[]; marked: boolean };

/**
 * The relation's rows its versions name, by name for the reader (relationRowTitles), and those
 * a version's values leave out as no one sees them now (relationRowsOutOfSight).
 */
type RecordState = Pick<PageHistorySnapshotResponse, "title" | "values" | "relationRowTitles" | "relationRowsOutOfSight">;

/** The kinds worked out from the page's other values, whose new results are no edit of it. */
const workedOutTypes = new Set(["formula", "rollup"]);

/** The kinds whose value is words, whose added part is marked. */
const textTypes = new Set(["rich_text", "url", "email", "phone_number"]);

/**
 * The kinds whose empty list, given as the page was made, is listed by the
 * property's name alone; any other kind given empty, and one not given, isn't.
 */
const listedEmptyTypes = new Set(["relation", "multi_select"]);

/** A value that holds nothing: none, no words, no options. */
function empty(value: unknown) {
  return value === null || value === undefined || value === "" || (Array.isArray(value) && value.length === 0);
}

function same(left: unknown, right: unknown) {
  if (empty(left) && empty(right)) return true;
  return JSON.stringify(left ?? null) === JSON.stringify(right ?? null);
}

/** A relation's value as the rows it names. */
const asIds = (value: unknown) => Array.isArray(value) ? value.map(String) : [];

/**
 * A relation's change between two of its values, the pages named by `names`
 * (those the reader can open): none when it gained and lost no page at all,
 * its pages only put in another order. Each side is looked through once, the
 * other's pages held in a set: a relation of thousands of pages compared each
 * of one with each of the other, for each update the list showed.
 */
export function pageUpdateRelation(was: unknown, now: unknown, names: Readonly<Record<string, string>>): PageUpdateRelation | null {
  const before = asIds(was), after = asIds(now), held = new Set(before), holds = new Set(after);
  const gained = after.filter((id) => !held.has(id)), lost = before.filter((id) => !holds.has(id));
  if (!gained.length && !lost.length) return null;
  const page = (id: string) => ({ id, title: names[id] || untitledPageDisplayTitle("page") });
  return { added: gained.filter((id) => id in names).map(page), removed: lost.filter((id) => id in names).map(page),
    marked: before.some((id) => id in names) };
}

/** By code unit, as the server orders positions: a locale's order puts "{" before letters. */
const byUnits = (left: string, right: string) => left < right ? -1 : left > right ? 1 : 0;

/** Its properties in the database's order, as the workspace's updates list them (workspace_activity_properties.go). */
function inOrder(properties: readonly PageUpdateRecordProperty[]) {
  return [...properties].sort((left, right) => byUnits(left.position ?? "", right.position ?? "") || byUnits(left.id, right.id));
}

/**
 * What an update changed of a database page's title and properties, against
 * the page before it (none at its making); its values against those it was
 * made with where it became a database's page inside the update (`made`, its
 * owner a wiki gave it among them) (a wiki's new page lists its title
 * alone). Its title given while it was still a page is a page's ("Aa 제목").
 */
export function pageUpdateRecordDiff(
  before: RecordState | null,
  after: RecordState,
  properties: readonly PageUpdateRecordProperty[],
  made?: RecordState | null,
): PageUpdateDiff {
  const changed: PageUpdateProperty[] = [];
  const valuesBefore = made ?? before;
  const names = { ...before?.relationRowTitles, ...made?.relationRowTitles, ...after.relationRowTitles };
  for (const property of inOrder(properties)) {
    if (property.type === "title" || workedOutTypes.has(property.type)) continue;
    // A relation with the rows its values leave out as no one sees them now, which still were gained or lost.
    const named = (state: RecordState | null | undefined) => property.type !== "relation" ? state?.values?.[property.id]?.value ?? null
      : [...asIds(state?.values?.[property.id]?.value), ...(state?.relationRowsOutOfSight?.[property.id] ?? [])];
    const was = named(valuesBefore), now = named(after);
    if (!valuesBefore && empty(now) && listedEmptyTypes.has(property.type) && Array.isArray(after.values?.[property.id]?.value)) {
      changed.push({ property, before: was, after: now, blank: true });
      continue;
    }
    if (same(was, now)) continue;
    if (property.type === "relation") {
      const relation = pageUpdateRelation(was, now, names);
      if (relation) changed.push({ property, before: was, after: now, relation });
      continue;
    }
    if (empty(now)) {
      changed.push({ property, before: was, after: now, cleared: true });
      continue;
    }
    if (!textTypes.has(property.type) || typeof now !== "string") {
      changed.push({ property, before: was, after: now });
      continue;
    }
    const words = addedText(typeof was === "string" ? was : "", now);
    const rich = after.values?.[property.id]?.spans;
    const spans = Array.isArray(rich) ? richTextParts(rich as TextSpan[], now, words) : undefined;
    changed.push({ property, before: was, after: now, words, ...(spans ? { spans } : {}) });
  }
  const title = after.title.trim();
  const titled = (before?.title ?? "").trim() !== title && title;
  const asPage = !after.values || Object.keys(after.values).length === 0;
  return {
    ...(titled ? { title, titleParts: addedText((before?.title ?? "").trim(), title), ...(asPage ? { pageTitle: true as const } : {}) } : {}),
    lines: [],
    properties: changed,
  };
}

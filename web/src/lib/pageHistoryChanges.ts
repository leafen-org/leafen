import type {
  PageHistoryBlock, PageHistoryDatabase, PageHistoryDatabaseRow, PageHistorySnapshotResponse,
} from "@/pageHistoryWire.generated";
import {
  pageHistorySpanChanges, pageHistoryTextChanges, type PageHistoryTextMakers, type PageHistoryTextPart,
} from "@/lib/pageHistoryTextDiff";
import { pageHistoryMarkKey, type PageHistoryMarkMakers } from "@/lib/pageHistoryMakers";
import { pageHistoryCommentedBlocks, withoutCommentMarks } from "@/lib/pageHistoryComments";
import type { TextSpan } from "@/lib/types";

export { pageHistoryTextChanges, type PageHistoryTextPart };

// What a version changed, as the version history marks it: the block it
// changed outlined in blue, the words it added on
// its author's color's tint, and the words it took out struck through in
// that color where they stood. A database's rows are marked the same way: a
// new row on the tint, a changed row outlined with its changed values on the
// tint, and a row taken away kept where it stood, outlined, on red. Where
// more than one maker changed the entry, each one's words in their own color
// (pageHistoryMakers.ts).

// A page's maker and last editor, each with when, which a version reads from
// the versions (page_history_automatic_values.go), not a value it changed:
// the version preview outlines the value an edit changed, never its last
// edited time or editor. Nor a formula's or a rollup's, which the database
// works out from what an edit changed (the server's,
// page_history_computed_values.go): a relation changed is outlined, not the
// rollup summing over it ("1 / 1").
const AUTOMATIC_VALUE_TYPES = new Set(["created_time", "created_by", "last_edited_time", "last_edited_by", "formula", "rollup"]);

/** Whether a property's value in a version is an automatic one. */
function automaticValue(before?: { type?: string }, after?: { type?: string }) {
  return AUTOMATIC_VALUE_TYPES.has(after?.type ?? before?.type ?? "");
}

/** Two stored values the same apart from the discussions marked on their words, none of a value's own changes. */
function sameWithoutComments(left: unknown, right: unknown) {
  return sameStoredValue(left, right) || sameStoredValue(withoutCommentMarks(left), withoutCommentMarks(right));
}

/** Two stored values the same apart from their keys' order, which a version's
 *  copy and a restored one keep differently: a restore isn't a change. */
function sameStoredValue(left: unknown, right: unknown): boolean {
  if (left === right) return true;
  if (typeof left !== "object" || typeof right !== "object" || left === null || right === null) return false;
  if (Array.isArray(left) || Array.isArray(right)) {
    return Array.isArray(left) && Array.isArray(right) && left.length === right.length
      && left.every((item, index) => sameStoredValue(item, right[index]));
  }
  const leftKeys = Object.keys(left), rightKeys = Object.keys(right);
  return leftKeys.length === rightKeys.length && leftKeys.every((key) => Object.hasOwn(right, key)
    && sameStoredValue((left as Record<string, unknown>)[key], (right as Record<string, unknown>)[key]));
}

/**
 * The blocks a version changed from the one before it, each with its text's
 * parts: a new block's text added whole, a changed one's words compared
 * character by character (pageHistorySpanChanges), its mentions and
 * formatting as each side held them where `spansOf` reads them, and a name
 * that isn't its words (a file's, a page's) word by word. A restore brings
 * its new blocks back whole, their words as they read, each among `returned`
 * (the preview tints the block, PageHistoryPreview).
 */
export function pageHistoryBlockChanges(
  before: readonly PageHistoryBlock[],
  after: readonly PageHistoryBlock[],
  textOf: (block: PageHistoryBlock) => string,
  /** Whether `before` holds all its version's blocks; a partial one marks no block as new. */
  beforeComplete = true,
  returned?: Set<string>,
  /** A block's text as its spans, when they read as textOf's text; else its text plain. */
  spansOf?: (block: PageHistoryBlock) => readonly TextSpan[] | null,
  /** Who made a block's words, where more than one maker changed the entry. */
  makers?: PageHistoryMarkMakers | null,
  /** The blocks a discussion was started on, each a change of its own (pageHistoryCommentedBlocks). */
  commented?: ReadonlySet<string>,
) {
  // A block's text as its spans, whether it has spans of its own, and
  // whether they are its words rather than a name.
  const read = (block: PageHistoryBlock, text: string) => {
    const spans = spansOf?.(block);
    return { spans: spans ?? (text ? [{ text }] : []), rich: Boolean(spans), words: Boolean(spans) || text === block.plainText.trim() };
  };
  const previous = new Map(before.map((block) => [block.id, block]));
  const changes = new Map<string, PageHistoryTextPart[]>();
  const madeBy = (block: PageHistoryBlock): PageHistoryTextMakers | undefined => {
    const key = pageHistoryMarkKey({ block: block.id });
    const latest = makers?.latest.get(key);
    if (!latest) return undefined;
    const steps = (makers!.states.get(key) ?? []).map((state) => {
      const held = { ...block, content: state.content, plainText: state.plainText };
      return { by: state.by, spans: read(held, textOf(held)).spans };
    });
    return { steps, latest };
  };
  for (const block of after) {
    const old = previous.get(block.id);
    const text = textOf(block);
    if (!old) {
      if (!beforeComplete) continue;
      returned?.add(block.id);
      const maker = returned ? undefined : madeBy(block);
      changes.set(block.id, !text ? [] : returned ? [{ text }]
        : maker ? pageHistorySpanChanges([], read(block, text).spans, false, maker) : [{ text, change: "added" }]);
      continue;
    }
    if (
      old.type === block.type && old.parentId === block.parentId && old.plainText === block.plainText
      && !commented?.has(block.id) && sameWithoutComments(old.content, block.content)
    ) continue;
    const was = read(old, textOf(old)), now = read(block, text);
    const parts = pageHistorySpanChanges(was.spans, now.spans, !was.words && !now.words, madeBy(block));
    // Plain on both sides, the parts are their text alone.
    changes.set(block.id, was.rich || now.rich ? parts
      : parts.map(({ text, change, by }) => (change ? { text, change, ...(by ? { by } : {}) } : { text })));
  }
  return changes;
}

export type PageHistoryRowMark = {
  row: PageHistoryDatabaseRow;
  change?: "added" | "changed" | "removed";
  /** A changed row's properties whose values changed. */
  changed?: ReadonlySet<string>;
};

/**
 * A version's database rows against the entry before it, in the order the
 * version shows them with each row taken away after the row it followed.
 * Without the database before, every row is new; rows past the first rows
 * either side reads are left unmarked.
 */
export function pageHistoryDatabaseRowChanges(
  before: PageHistoryDatabase | undefined,
  after: PageHistoryDatabase,
): PageHistoryRowMark[] {
  const afterRows = after.rows ?? [];
  if (!before) return afterRows.map((row) => ({ row, change: "added" }));
  const beforeRows = before.rows ?? [];
  const previous = new Map(beforeRows.map((row) => [row.id, row]));
  const marks = afterRows.map((row): PageHistoryRowMark => {
    const old = previous.get(row.id);
    if (!old) return before.hasMoreRows ? { row } : { row, change: "added" };
    const changed = new Set<string>();
    for (const propertyId of new Set([...Object.keys(old.values), ...Object.keys(row.values)])) {
      if (!automaticValue(old.values[propertyId], row.values[propertyId])
        && !sameWithoutComments(old.values[propertyId] ?? null, row.values[propertyId] ?? null)) changed.add(propertyId);
    }
    return changed.size ? { row, change: "changed", changed } : { row };
  });
  if (after.hasMoreRows) return marks;
  const kept = new Set(afterRows.map((row) => row.id));
  const removedAfter = new Map<string, PageHistoryRowMark[]>();
  let followed = "";
  for (const row of beforeRows) {
    if (kept.has(row.id)) {
      followed = row.id;
      continue;
    }
    removedAfter.set(followed, [...(removedAfter.get(followed) ?? []), { row, change: "removed" }]);
  }
  return [
    ...(removedAfter.get("") ?? []),
    ...marks.flatMap((mark) => [mark, ...(removedAfter.get(mark.row.id) ?? [])]),
  ];
}

/** A version's inline database's name as the version had it (versionTitle), else as it is now. */
export function pageHistoryDatabaseName(database: PageHistoryDatabase) {
  return (database.versionTitle ?? database.title ?? "").trim();
}

/** The key of a database's further source's table: its block and the source. */
export function pageHistoryTableKey(blockId: string, dataSourceId: string) {
  return `${blockId}:${dataSourceId}`;
}

/**
 * Each table a version's databases show, by its key: a database's own (its
 * first source's) by its block, and each further source's of a database of
 * several by its block and that source (pageHistoryTableKey). A linked
 * source's, which the version doesn't keep, marks nothing.
 */
function pageHistoryTables(databases: readonly PageHistoryDatabase[]) {
  return databases.flatMap((database) => [
    [database.blockId, database] as const,
    ...(database.sources ?? []).filter((source) => source.dataSourceId !== database.dataSourceId && !source.linked)
      .map((source) => [pageHistoryTableKey(database.blockId, source.dataSourceId ?? ""), source] as const),
  ]);
}

/**
 * Each table of a version's databases against the entry before it, by its
 * key. A version's databases come whole with its first blocks, so one
 * missing before is new.
 */
export function pageHistoryDatabaseChanges(before: readonly PageHistoryDatabase[], after: readonly PageHistoryDatabase[]) {
  const previous = new Map(pageHistoryTables(before));
  return new Map(pageHistoryTables(after).map(([key, table]) => [
    key, pageHistoryDatabaseRowChanges(previous.get(key), table),
  ]));
}

/**
 * Each database's properties whose names a version changed from the entry
 * before it, by its block, so a renamed property's column head is marked.
 */
export function pageHistoryRenamedProperties(before: readonly PageHistoryDatabase[], after: readonly PageHistoryDatabase[]) {
  const previous = new Map(pageHistoryTables(before));
  const renamed = new Map<string, ReadonlySet<string>>();
  for (const [key, table] of pageHistoryTables(after)) {
    const names = new Map((previous.get(key)?.properties ?? []).map((property) => [property.id, property.name]));
    const changed = new Set((table.properties ?? [])
      .filter((property) => names.has(property.id) && names.get(property.id) !== property.name)
      .map((property) => property.id));
    if (changed.size) renamed.set(key, changed);
  }
  return renamed;
}

/**
 * The databases a version changed themselves, not only their rows, by their
 * blocks: their properties (a name, a kind, an option) or their tabs (a view
 * added or taken away), its database block counted as a change of its own
 * and outlined (a property renamed by hand or through the API, a view
 * added); and a row a person added, which they add through a view, changing
 * its rows' order ("1 / 2개 변경 사항", the database then the row). A row an
 * integration or an agent added leaves the view alone, one change ("1 / 1"):
 * an entry made wholly through a connection (`throughConnection`) marks its
 * rows alone. A row brought back from the trash (its `returned`) is the row
 * alone whoever brought it back ("1 / 1" and the database not outlined). A
 * row's value changed alone, or a row taken away by hand or through the API,
 * leaves the database block unmarked (rows moved to the trash through the
 * API, by a row's menu and by the selection bar each drawn red as one
 * change). A view's settings changed (what
 * it shows, sorts or filters, as the version kept them) mark its database
 * beside another change of the entry, but an entry that changed nothing else
 * marks nothing (its shown values, sort or filter changed alone are no
 * change).
 */
export function pageHistoryChangedDatabases(
  before: readonly PageHistoryDatabase[],
  after: readonly PageHistoryDatabase[],
  rowChanges: ReadonlyMap<string, readonly PageHistoryRowMark[]>,
  throughConnection = false,
  /** Whether the entry changed anything besides its databases' views' settings. */
  othersChanged = true,
) {
  const previous = new Map(pageHistoryTables(before));
  const tabs = (views: PageHistoryDatabase["views"]) => (views ?? []).map((view) => [view.id ?? "", view.dataSourceId ?? ""]);
  const changed = new Set<string>(), settings = new Set<string>();
  for (const [key, table] of pageHistoryTables(after)) {
    const old = previous.get(key);
    if (!old) continue;
    if (!sameStoredValue(old.properties ?? [], table.properties ?? []) || !sameStoredValue(tabs(old.views), tabs(table.views))
      || (!throughConnection && rowChanges.get(key)?.some((mark) => mark.change === "added" && !mark.row.returned))) {
      changed.add(table.blockId);
    } else if (!sameStoredValue(old.views ?? [], table.views ?? [])) settings.add(table.blockId);
  }
  if (othersChanged || changed.size) for (const blockId of settings) changed.add(blockId);
  return changed;
}

/**
 * A database page's properties whose values a version changed from the entry
 * before it, which the preview outlines and counts as a change ("1 / 1개": a
 * status set to "할 일"). Without the values before (the page's first entry, or a page
 * that isn't a database's), none.
 */
export function pageHistoryChangedValues(before: PageHistorySnapshotResponse["values"], after: PageHistorySnapshotResponse["values"]) {
  const changed = new Set<string>();
  if (!before || !after) return changed;
  for (const propertyId of new Set([...Object.keys(before), ...Object.keys(after)])) {
    if (!automaticValue(before[propertyId], after[propertyId])
      && !sameStoredValue(before[propertyId]?.value ?? null, after[propertyId]?.value ?? null)) changed.add(propertyId);
  }
  return changed;
}

/**
 * Whether a version changed a value the preview doesn't draw: one of a
 * property deleted since, which the page's properties as they are now leave
 * out (`shown`). The preview outlines the page's title for it, its words
 * untinted, one change beside the values it draws (a value of a property
 * deleted since alone, "1 / 1", the title outlined; with a value still
 * drawn, "1 / 2", the title then the value).
 */
export function pageHistoryUnshownValueChanged(changedValues: ReadonlySet<string>, shown?: ReadonlySet<string>) {
  return Boolean(shown) && [...changedValues].some((propertyId) => !shown!.has(propertyId));
}

/**
 * What a version changed from the entry before it, for its preview: its
 * blocks' words, its databases' rows and renamed properties, a database
 * page's changed values, and, the version whole, the entry before's blocks
 * to keep the deleted ones from.
 */
export function pageHistoryComparison(
  preview: PageHistorySnapshotResponse | null,
  before: PageHistoryComparedVersion | null,
  textOf: (block: PageHistoryBlock) => string,
  /**
   * What made the version (pageHistoryGroupSources). A restore of an older
   * one ("restore"): the blocks it brought back are tinted whole with their
   * words as they read (a block added new, by hand or through the API, keeps
   * its words on the tint). A page locked or unlocked ("page_lock"): its
   * title is the change, outlined ("1 / 1"). Made wholly through a connection
   * ("connection"): the rows it added leave their database unmarked
   * (pageHistoryChangedDatabases).
   */
  sources: ReadonlySet<string> = new Set(),
  /** A block's text as its spans (pageHistoryBlockChanges). */
  spansOf?: (block: PageHistoryBlock) => readonly TextSpan[] | null,
  /** Who made each change, where more than one maker changed the entry (pageHistoryMarkMakers). */
  makers?: PageHistoryMarkMakers | null,
  /** The blocks the version moved (pageHistoryMovedBlocks). */
  moved?: ReadonlySet<string>,
  /** A database page's properties the preview draws, by ID (pageHistoryUnshownValueChanged). */
  shownProperties?: ReadonlySet<string>,
) {
  if (!preview || !before) return null;
  const restored = sources.has("restore");
  // A database the version deleted isn't among what it marks: the preview
  // leaves an inline or a full-page one out, uncounted, its change list
  // naming only the page edited.
  const databaseBlocks = new Set(before.databases.map((database) => database.blockId));
  const titleBefore = (before.title ?? "").trim();
  const titleAfter = (preview.title ?? "").trim();
  const rowChanges = pageHistoryDatabaseChanges(before.databases, preview.databases ?? []);
  const returnedBlocks = restored ? new Set<string>() : undefined;
  const titleKey = pageHistoryMarkKey({ title: true });
  const titleMakers = makers?.latest.get(titleKey) ? {
    latest: makers.latest.get(titleKey),
    steps: (makers.states.get(titleKey) ?? []).map((state) => ({ by: state.by, spans: [{ text: state.plainText.trim() }] })),
  } : undefined;
  const commented = pageHistoryCommentedBlocks(before.blocks, preview.blocks);
  const changes = pageHistoryBlockChanges(before.blocks, preview.blocks, textOf, before.complete, returnedBlocks, spansOf, makers, commented);
  // An inline database renamed: its name's words as a block's, outlining it ("1 / 1", the database outlined and the
  // word added to its name on the tint).
  const namesBefore = new Map(before.databases.map((database) => [database.blockId, pageHistoryDatabaseName(database)]));
  for (const database of preview.databases ?? []) {
    const was = namesBefore.get(database.blockId), now = pageHistoryDatabaseName(database);
    if (!database.fullPage && was !== undefined && was !== now) changes.set(database.blockId, pageHistoryTextChanges(was, now, false));
  }
  // A block moved and not rewritten is tinted whole, its words as they read.
  const tinted = new Set(returnedBlocks);
  for (const block of moved?.size ? preview.blocks : []) {
    if (!moved!.has(block.id) || changes.get(block.id)?.some((part) => part.change)) continue;
    const text = textOf(block);
    changes.set(block.id, text ? [{ text }] : []);
    tinted.add(block.id);
  }
  // An inline database the version made is tinted whole, its name as it
  // reads: the preview tints its block and, over that, its name's line and
  // its table again (PageHistoryChangeMarks.module.css).
  const heldBefore = new Set(before.databases.filter((database) => !database.later).map((database) => database.blockId));
  for (const database of preview.databases ?? []) {
    const parts = changes.get(database.blockId);
    if (database.fullPage || database.later || heldBefore.has(database.blockId) || !parts) continue;
    const text = parts.map((part) => part.text).join("");
    changes.set(database.blockId, text ? [{ text }] : []);
    tinted.add(database.blockId);
  }
  const renamedProperties = pageHistoryRenamedProperties(before.databases, preview.databases ?? []);
  const changedValues = pageHistoryChangedValues(before.values, preview.values);
  // The title's words as a block's are marked: those added on the
  // author's tint, those taken out struck through. A page made untitled with
  // words outlines its name's placeholder as part of its making. A value of a
  // property deleted since outlines it too (pageHistoryUnshownValueChanged).
  const titleParts = titleBefore !== titleAfter ? pageHistoryTextChanges(titleBefore, titleAfter, false, titleMakers)
    : sources.has("page_lock") || (before.versionId === "" && !titleAfter && preview.blocks.length > 0)
      || pageHistoryUnshownValueChanged(changedValues, shownProperties) ? [{ text: titleAfter }] : undefined;
  const kept = new Set(preview.blocks.map((block) => block.id));
  // Whether the entry changed more than its databases' views' settings (pageHistoryChangedDatabases).
  const othersChanged = changes.size > 0 || Boolean(titleParts) || changedValues.size > 0
    || [...rowChanges.values()].some((marks) => marks.some((mark) => mark.change))
    || (!preview.hasMore && before.blocks.some((block) => !kept.has(block.id) && !databaseBlocks.has(block.id)));
  return {
    changes,
    commented,
    returnedBlocks: (restored || tinted.size ? tinted : undefined) as ReadonlySet<string> | undefined,
    moved: moved?.size ? { ids: moved, before: before.blocks } : undefined,
    rowChanges,
    renamedProperties,
    changedDatabases: pageHistoryChangedDatabases(before.databases, preview.databases ?? [], rowChanges, sources.has("connection"), othersChanged),
    changedValues,
    removedFrom: preview.hasMore ? undefined : before.blocks.filter((block) => !databaseBlocks.has(block.id)),
    titleParts,
  };
}

/** The version a preview is compared with: the entry before it, read whole or not. */
export type PageHistoryComparedVersion = {
  versionId: string;
  blocks: PageHistoryBlock[];
  databases: PageHistoryDatabase[];
  complete: boolean;
  /** Where its blocks read on from, when not whole. */
  nextCursor?: string | null;
  title?: string;
  /** A database page's property values in that version. */
  values?: PageHistorySnapshotResponse["values"];
};

/**
 * What the oldest entry of a whole history is compared with: an empty page,
 * so everything it holds reads as added (its title outlined, its text and
 * database rows on the author's tint).
 */
export const pageHistoryEmptyVersion: PageHistoryComparedVersion = {
  versionId: "", blocks: [], databases: [], complete: true, title: "",
};

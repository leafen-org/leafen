import { databaseButtonWays, type DatabaseButtonWays } from "@/lib/databaseButtonRuns";
import type { PlaceSearchResponse } from "@/administratorWire.generated";
import type { ProductStatusSink } from "@/lib/productStatus";
import type { Dispatch, SetStateAction } from "react";
import { i18next } from "@/i18n";
import { refuseViewQueryGrowth } from "@/lib/viewQueryBound";
import {
  type ContentGraph,
  type GraphDataSource,
  type GraphOperation,
  type GraphProperty,
  type GraphRow,
  type GraphValueType,
  type GraphView,
} from "@/contentGraph";
import { distinctGraphPropertyNames, graphPropertiesAfterCommit } from "@/lib/graphFormulaReferences";
import { withButtonLabelSettled } from "@/lib/databaseButtonConfig";
import { rowValueOf, sendRowValues, type RowValuesAnswer, type RowValuesWrite } from "@/lib/rowValuesKept";
import { holdRowTypedIn } from "@/lib/rowTypedIn";
import { typedRowValueIn, typedRowValueSent } from "@/lib/rowValuesTyped";
import { heldTypedWrites } from "@/lib/typedWrites";
import { isRowValueChanged } from "@/lib/rowTitleSave";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import type { TitleValue } from "@/lib/titleMerge";
import { newId } from "@/lib/ids";
import { propertiesStepped, recordPropertiesEdited, type RecordProperties } from "@/lib/propertyEditSteps";
import { rowsWhileTypeChanges } from "@/lib/propertyTypeChangeRows";
import { madePropertyViews } from "@/lib/madePropertyViews";
import type { CopiesPlace, PastedPlace } from "@/components/database/viewRowOrder";
import {
  graphDataSourceAuthorityPageId, graphOperationsAuthorityPageId, persistGraphOperationRuns, rowsWithinLimits, saveRowsShownAtOnce, saveShownAtOnce,
} from "@/lib/nativeGraphAuthority";
import type { Session } from "@/types";
import type { PageGraphStore } from "@/lib/pageGraphStore";
import { rowDatesOnWritersClock } from "@/lib/writerClock";
import { api } from "@/api";
import type { SearchOrganizationPeopleInput, SearchOrganizationPeopleResult } from "@/lib/typeaheadSearch";
import { markDatabaseViewShown, withoutDeletedProperties } from "@/lib/databaseDeletedProperties";
import { propertyDeletion } from "@/lib/relatedPropertyDeletion";
import { rowMoveStep, saveRowMove, stepRowMove, type RowMoveStep } from "@/lib/nativeRowMoveSteps";
import { persistRowParts } from "@/lib/graphChangeParts";
import { createTableRowSteps, type RecordRows, type RowStep } from "@/lib/nativeTableRowSteps";
import type { RowsPutIn } from "@/lib/nativeTableRowsPasted";
import { givenBack, sameCell, sameValue } from "@/lib/valueSteps";
import { datesMovedBy, type RecordDatesShown } from "@/lib/datesShownAhead";
import { viewWriteFollowingTitle } from "@/lib/databaseTitleShown";
import { peopleAboutsOf, peopleOwnValue, peopleRowsWritten, savePeopleAbouts } from "@/components/database/peopleSourceCells";

export type NativeTableProductAdapter = {
 searchPlaces?(query: string, signal?: AbortSignal): Promise<PlaceSearchResponse>;
  /** Makes a row after another, or last; or, given one, just before that row. */
  createRow(source: GraphDataSource, parentId: string | null, afterRowId: string | null, isCurrent: () => boolean, seedValues?: Readonly<Record<string, unknown>>, beforeRowId?: string,
    /** The sub-item relations a row made under another names it in, which the page reads before the server says. */
    subitemPair?: { parentPropertyId: string; childrenPropertyId: string },
    /** Its title is typed where it shows, and no page of it opens next. */
    atOnce?: boolean,
    /** Its page opens as it is made, which makes it no step of the page's ⌘Z. */
    opensPage?: boolean,
    /** What the press changes with the row, run as it shows so both draw together (TableView, the card views). */
    alongside?: (row: GraphRow) => void): Promise<GraphRow | null>;
  publishCreatedRow(row: GraphRow, isCurrent: () => boolean): GraphRow | null;
  /** Changes a row made here as the page holds it by then, not as it is drawn: one gone meanwhile stays gone. */
  fillCreatedRow(rowId: string, fill: (held: GraphRow) => GraphRow): void;
  /**
   * `typed`: a value typed into its cell, saved once the typing ends
   * (lib/typedWrites.ts); `typedOn`, the title or text its field says it was typed on (lib/rowValuesTyped.ts);
   * `options`, those a value picks that are made with it.
   */
  commitRows(rows: readonly GraphRow[], isCurrent: () => boolean, typed?: boolean, typedOn?: TitleValue | null, options?: RowValuesWrite["options"]): Promise<void>;
  /**
   * Saves a row's title as commitRows does, shown at once and a step of ⌘Z,
   * through the row's page's route over the title it was typed on (`read`),
   * merged there with another saved since, which it then shows (rowValuesKept.ts).
   */
  commitRowTitleAsRead?(row: GraphRow, propertyId: string, read: TitleValue | null, isCurrent: () => boolean): Promise<void>;
  /** The row's own page body was edited here: it shows itself last edited now, by this person (rowBodyEdits.ts). */
  rowEditedHere?(rowId: string): void;
  /** Puts back what a change of values replaced (or, made again, what it gave), over the cells still as it left them. */
  restoreValues(changes: readonly ValueChange[], forward: boolean): Promise<boolean>;
  /**
   * Rows moved in a view, a step of the page's ⌘Z (nativeRowMoveSteps.ts):
   * their new places, or the view with `rowIds` in its own order, and by row
   * the values the move sets with them (another group's), in the same step;
   * `withDates`, the rows' dates written at once by another write, whose step joins it.
   */
  moveRows?(rows: readonly GraphRow[], view: GraphView | undefined, rowIds: readonly string[], isCurrent: () => boolean,
    values?: Readonly<Record<string, GraphRow["values"]>>, withDates?: boolean): Promise<void>;
  /** Takes back (or makes again) a move. */
  stepMove?(step: RowMoveStep, forward: boolean): Promise<boolean>;
  /**
   * A row a row's "+" made beside it, placed so in `view` (the view as shown,
   * its own order holding the row there): a sorted view asks whether its
   * sort goes, true when it asks (useDatabasePersonalQueries, sortedViewDrop.ts).
   */
  rowMadeBeside?(view: GraphView): boolean;
  /** Saves properties and, when given, the view that shows them, in one step for the table; `from`, the view a new property is made from, alone shows it, of the database's tables. */
  commitProperties(properties: readonly GraphProperty[], isCurrent: () => boolean, view?: GraphView, from?: string): Promise<void>;
  deleteProperties(propertyIds: readonly string[], isCurrent: () => boolean): Promise<void>;
  /** `asked`: the person already answered `trashAsks` for them. */
  deleteRows(rowIds: readonly string[], isCurrent: () => boolean, asked?: boolean): Promise<void>;
  /** Asks first where rows take sub-items this screen doesn't show to the trash with them (rowTrashAsk.ts); whether they go. */
  trashAsks?(rowIds: readonly string[]): Promise<boolean>;
  /** A row's menu opens: what its question would count is read ahead of the press (trashAsks). */
  trashAskAhead?(rowId: string): void;
  /** Takes away a row just made and left untitled with Escape, a step of the page's ⌘Z. */
  discardRow?(rowId: string): Promise<void>;
  /**
   * Rows moved to the trash at the press, as drawn before (with their sub-items), a step of the page's ⌘Z
   * from then; `letGo` stops keeping them hidden for the server's answer. What it gives takes the step out again.
   */
  rowsTrashed?(rowIds: readonly string[], drawn?: readonly GraphRow[], letGo?: () => void): ((taken?: boolean) => void) | void;
  /** Rows their own pages changed (their menu's icon, copy, move): a view that reads its rows itself ("내 작업") reads them again. */
  rowsChanged?(): void;
  /** Takes back (or makes again) a step of rows: a row made, rows to the trash. */
  stepRows?(step: RowStep, forward: boolean): Promise<boolean>;
  /**
   * A paste's rows: those it fills (`changed`) take their values and its lines past them are rows made after
   * `afterRowId` (`made`: the values each new row starts with, `seeds` theirs all), one step of ⌘Z; gives the rows made.
   * What the paste changes with them, their place in a view keeping its own order, is drawn with them (`alongside`).
   */
  pasteRows?(source: GraphDataSource, changed: readonly GraphRow[], made: { parentId: string | null; afterRowId: string | null;
    seeds: Readonly<Record<string, unknown>>; rows: readonly GraphRow["values"][] }, isCurrent: () => boolean,
    subitemPair?: { parentPropertyId: string; childrenPropertyId: string }, alongside?: (rowIds: readonly string[]) => void): Promise<readonly string[]>;
  /** Puts properties back or forward as a step of the page's ⌘Z history. */
  stepProperties?(from: readonly GraphProperty[], to: readonly GraphProperty[]): Promise<boolean>;
  /** Duplicates the rows, in the order given, and says which rows are their copies: drawn at once, the server making them behind (rowCopiesHere.ts); in a view keeping its own order where `place` says (viewRowOrder.ts), else after the last row. */
  duplicateRows(rowIds: readonly string[], isCurrent: () => boolean, inView?: GraphView, place?: CopiesPlace | PastedPlace): Promise<string[]>;
  /** Puts in what was pasted among the rows (nativeTableRowsPasted.ts). */ putRowsIn?: RowsPutIn;
  /** A person's change to the view's settings (`step`) is a step of the page's ⌘Z; one a program makes is not. */
  updateView(view: GraphView, isCurrent: () => boolean, step?: boolean): Promise<void>;
  /** Says the view was shown, once this page's writes are saved; the page is read again when the server wrote its fallback (useShownViewFallback). */
  viewShown?(view: GraphView): Promise<void>;
  /** Runs a row's database button, and says where it runs (databaseButtonRuns.ts); none where nothing is run. */
  runButton?: DatabaseButtonWays["runButton"];
  buttonPlace?: DatabaseButtonWays["buttonPlace"];
  /** The organization whose people a person cell picks from. */
  organizationId?: string;
  searchPeople?(
    input: SearchOrganizationPeopleInput,
    options: { signal?: AbortSignal },
  ): Promise<SearchOrganizationPeopleResult>;
};

type AdapterOptions = {
  graph: ContentGraph;
  pageId: string | null;
  persistGraphOperations(pageId: string, operations: GraphOperation[]): Promise<boolean>;
  /** Saves a value typed into a cell once the typing ends, with the rest collected (the coordinator's collect). */
  collectGraphOperations?(pageId: string, operations: GraphOperation[]): Promise<boolean>;
  /** Saves a person's change to views as one step of the page's ⌘Z (useContentGraphWrites commitViewStep). */
  persistViewStep?(pageId: string, operations: GraphOperation[]): Promise<boolean>;
  rereadGraph?(pageId: string): Promise<boolean>;
  /** Reads from the server once every write made here to the page is saved. */
  readAfterWrites?<Value>(pageId: string, read: () => Promise<Value | null>): Promise<Value | null>;
  session?: Session | null;
  organizationId?: string;
  /** The workspace whose people a person cell picks from, among its organization's. */
  workspaceId?: string | null;
  setGraph: Dispatch<SetStateAction<ContentGraph>>;
  setMessage: ProductStatusSink;
  /** The open page's graph store, where a ⌘Z's rows show ahead of the server (nativeTableRowSteps.ts). */
  graphStore?: PageGraphStore | null;
  /** Records a step of values as it shows; what it gives takes the step back if the server refuses the save. */
  recordValues?(changes: readonly ValueChange[], withDates?: boolean): ((refused?: (change: ValueChange) => boolean) => void) | void;
  /** Dates moved, a step as they show, the server's date command taking them back (useDatabaseDateCommandHistory). */
  recordDates?: RecordDatesShown;
  /** A row made or rows trashed here, which join it too; what it gives takes the step out again. */
  recordRows?: RecordRows;
  /** Properties' names or settings changed, which join it too. */
  recordProperties?: RecordProperties;
  /** Rows moved in a view, which join it too. */
  /** `withDates`: the moved rows' dates were written at once by another write, whose date command joins the step. */
  recordMove?(step: RowMoveStep, withDates?: boolean): void;
};

type CellValue = GraphRow["values"][string] | undefined;

/** One cell's change: what it held before and what it was given. */
export type ValueChange = { rowId: string; propertyId: string; type: string; before: CellValue; after: CellValue };

/** Cells a step of ⌘Z or ⌘⇧Z put back (`forward` false) or again, said as they show, as a timeline's new bar opens its title again. */
export const ROW_VALUES_STEPPED_EVENT = "leafen:row-values-stepped";

// A number typed in a row shared to edit on its own, held till its typing pauses or ends as the database's rows' are.
const heldAlone = heldTypedWrites();

/**
 * The cells a save changed, with what each held before. A new row's aren't a
 * step, nor are dates: the server answers a date's change with a command of
 * its own that undoes the dates it moved with it (useDatabaseDateCommandHistory).
 */
export function valueChangesOf(graph: ContentGraph, changes: readonly GraphRow[]): ValueChange[] {
  return changes.flatMap((change) => {
    const shown = graph.rows.find(({ id }) => id === change.id);
    if (!shown) return [];
    return Object.entries(change.values).map(([propertyId, after]) => ({
      rowId: change.id, propertyId, type: after?.type ?? shown.values[propertyId]?.type ?? "rich_text", before: shown.values[propertyId], after,
    })).filter((value) => value.type !== "date");
  });
}

/**
 * A row as the values it changes from the row shown, which the server merges
 * into the row's others: a value edited in another cell a moment before, still
 * on its way, is not written back over with what this edit's row held.
 */
function rowChange(shown: readonly GraphRow[], row: GraphRow): GraphRow {
  const before = shown.find(({ id }) => id === row.id);
  if (!before) return row;
  return { ...row, values: Object.fromEntries(Object.entries(row.values).filter(([id, value]) => !sameValue(value, before.values[id]))) };
}

export function createNativeTableProductAdapter({
  graph,
  pageId,
  persistGraphOperations,
  collectGraphOperations,
  persistViewStep,
  rereadGraph,
  readAfterWrites,
  session,
  organizationId,
  workspaceId,
  setGraph,
  setMessage,
  recordValues,
  recordDates,
  recordRows,
  recordProperties,
  recordMove,
  graphStore,
}: AdapterOptions): NativeTableProductAdapter {
  async function persist(operations: GraphOperation[], typed = false) {
    return persistGraphOperationRuns(graph, pageId, operations, typed && collectGraphOperations ? collectGraphOperations : persistGraphOperations);
  }
  // Rows' values, People's About going to its person's profile (peopleSourceCells.ts); one refused there reads the graph again.
  async function persistRows(operations: GraphOperation[], typed: boolean, refused?: Set<string>) {
    const { rest, abouts } = peopleAboutsOf(graph, operations);
    const [saved, aboutsSaved] = await Promise.all([persistRowParts(rest, (part) => persist(part, typed), refused),
      savePeopleAbouts(session, workspaceId, abouts, typed)]);
    if (!aboutsSaved) {
      setMessage(i18next.t("databaseView:toast.couldntSaveChanges"), "error");
      if (pageId) void rereadGraph?.(pageId);
    }
    return saved && aboutsSaved;
  }
  const moveWrites = { graph, pageId, persist, setGraph, editedBy: session?.user.id };
  const rowSteps = createTableRowSteps({ graph, pageId, persist, rereadGraph, session, setGraph, setMessage, recordRows, store: graphStore, workspaceId });

  // Each save of values is a step of the page's ⌘Z; taking one back or making it again saves without a step of
  // its own. The step is there as the edit shows, so a ⌘Z right after typing
  // takes it back (2026-11-09: it came only with the server's answer, and the
  // first ⌘Z found nothing); a save the server refuses takes its step back.
  // A value typed into its cell goes through the row's page, kept on the device at each key, in its database's turn (rowValuesTyped.ts);
  // a refused one reads the graph again.
  // `refusedRows` is given the rows of a change the server refused among others it took: the step keeps the others' values.
  async function saveRows(rows: readonly GraphRow[], isCurrent: () => boolean, record: boolean, typed = false, typedOn?: TitleValue | null,
    refusedRows = new Set<string>(), options?: RowValuesWrite["options"]) {
    const changes = peopleRowsWritten(graph, rowsWithinLimits(graph, rows.map((row) => rowDatesOnWritersClock(rowChange(graph.rows, row)))));
    if (!changes.length) return false;
    let written = false;
    const steps = record ? valueChangesOf(graph, changes) : [];
    // Dates among them are the same step (valueStepRecorder).
    const datesAnswered = record ? recordDates?.(datesMovedBy(graph, changes, setGraph)) : undefined;
    const withdraw = steps.length ? recordValues?.(steps, Boolean(datesAnswered)) : undefined;
    // People's own values keep to the way they go (peopleSourceCells.ts).
    const cell = typed && session && changes.length === 1 && !Object.keys(changes[0].values).some((id) => peopleOwnValue(graph, changes[0], id))
      ? typedRowValueIn(changes[0]) : null;
    const lane = cell && graphDataSourceAuthorityPageId(graph, pageId, changes[0].dataSourceId);
    // The row typed in stands where it is till the typing ends (rowTypedIn.ts).
    if (cell) holdRowTypedIn(graph.rows.find(({ id }) => id === cell.rowId));
    // Rows shared with a reader to edit on their own take their values through their pages (rowValuesReadOnly).
    const alone = !cell && session && changes.every((change) => graph.rows.find(({ id }) => id === change.id)?.editableForMe) ? session : null;
    // A refusal says why where the server named a reason (the row deleted for good since, say), and the rows are read again.
    let refusal: unknown;
    const refused = () => {
      setMessage(heldRefusalReason(refusal) || i18next.t("databaseView:toast.couldntSaveChanges"), "error");
      if (pageId) void rereadGraph?.(pageId);
      return false;
    };
    const writeAlone = (reader: Session) => Promise.all(changes.map((change) => sendRowValues(reader, change.id, { values: change.values, ...(options ? { options } : {}) },
      graphDataSourceAuthorityPageId(graph, pageId, change.dataSourceId)))).then(() => true, (error: unknown) => { refusal = error; return refused(); });
    const persisted = alone ? async () => (written = await (typed && changes.length === 1
      ? heldAlone.hold(`${changes[0].id}/${Object.keys(changes[0].values).join()}`, () => writeAlone(alone)) : writeAlone(alone)))
      : cell && session && lane ? async () => (written = await typedRowValueSent(session, cell, lane,
      { before: graph.rows.find(({ id }) => id === cell.rowId)?.values[cell.propertyId], typedOn }, (value) => setGraph((current) => ({ ...current, rows: current.rows.map((row) =>
        row.id === cell.rowId ? { ...row, values: { ...row.values, [cell.propertyId]: value as GraphRow["values"][string] } } : row) })),
      (error) => { refusal = error; })
      .then((saved) => saved || refused()))
      : async (operations: GraphOperation[]) => (written = await persistRows(operations, typed, refusedRows));
    // The options they pick, made with them, show at once too.
    if (alone && options) setGraph((current) => ({ ...current, properties: current.properties.map((property) => options[property.id]
      ? { ...property, config: { ...property.config, options: [...(property.config.options as unknown[] | undefined ?? []), ...options[property.id]] } } : property) }));
    const shown = await saveRowsShownAtOnce(graph, pageId, changes, persisted, isCurrent, setGraph, session?.user.id);
    datesAnswered?.();
    if (!written) withdraw?.(refusedRows.size ? ({ rowId }) => refusedRows.has(rowId) : undefined);
    if (shown) setMessage(i18next.t("databaseView:status.saved"));
    return written;
  }

  async function commitRows(rows: readonly GraphRow[], isCurrent: () => boolean, typed = false, typedOn?: TitleValue | null, options?: RowValuesWrite["options"]) {
    await saveRows(rows, isCurrent, true, typed, typedOn, undefined, options);
  }

  // Written through the row's page over the title it was typed on, kept in the outbox behind the page's other changes (rowValuesKept.ts);
  // its step of ⌘Z is the typing's, taken as the typing paused or ended, whatever the server makes of it.
  async function commitRowTitleAsRead(row: GraphRow, propertyId: string, read: TitleValue | null, isCurrent: () => boolean) {
    const value = row.values[propertyId], reader = session;
    if (!value || !reader || peopleOwnValue(graph, row, propertyId)) return;
    const changes = [rowChange(graph.rows, row)];
    const steps = valueChangesOf(graph, changes);
    const withdraw = steps.length ? recordValues?.(steps) : undefined;
    try {
      let answer: RowValuesAnswer | null = null;
      await saveRowsShownAtOnce(graph, pageId, changes, async () => {
        answer = await sendRowValues(reader, row.id, { values: { [propertyId]: value }, ...(read ? { expected: { [propertyId]: rowValueOf(value.type, read) } } : {}) },
        graphDataSourceAuthorityPageId(graph, pageId, row.dataSourceId));
        return true;
      }, isCurrent, setGraph, reader.user.id);
      // Merged with a title saved elsewhere meanwhile, the row shows the title written; typed on since, what that is written as holds both.
      const merged = (answer as RowValuesAnswer | null)?.merged?.[propertyId];
      if (merged && isCurrent()) setGraph((current) => ({ ...current, rows: current.rows.map((shown) => shown.id === row.id && sameCell(shown.values[propertyId], value)
        ? { ...shown, values: { ...shown.values, [propertyId]: merged as GraphRow["values"][string] } } : shown) }));
    } catch (error) {
      withdraw?.();
      if (!isRowValueChanged(error)) {
        setMessage(heldRefusalReason(error) || i18next.t("databaseView:toast.couldntSaveChanges"), "error");
        if (pageId) void rereadGraph?.(pageId);
      }
      throw error;
    }
  }

  // A step is taken back only over the cells as it left them: one changed
  // since, here or by someone else, isn't written over and the table says so,
  // as a date's command restores only the dates still as it left them.
  async function restoreValues(changes: readonly ValueChange[], forward: boolean) {
    const rows = new Map<string, GraphRow>();
    let left = false;
    for (const change of changes) {
      const row = rows.get(change.rowId) ?? graph.rows.find(({ id }) => id === change.rowId);
      if (!row || !sameCell(row.values[change.propertyId], forward ? change.before : change.after)) {
        left = true;
        continue;
      }
      const value = givenBack((forward ? change.after : change.before) ?? { type: change.type as GraphValueType, value: null });
      rows.set(change.rowId, { ...row, values: { ...row.values, [change.propertyId]: value } });
    }
    if (left) setMessage(i18next.t("databaseView:status.undoChanged"), "default");
    if (rows.size === 0) return true;
    // Shown at once (saveRowsShownAtOnce), they are said in the same frame.
    const saved = saveRows([...rows.values()], () => true, false);
    window.dispatchEvent(new CustomEvent(ROW_VALUES_STEPPED_EVENT, { detail: { changes: changes.filter(({ rowId }) => rows.has(rowId)), forward } }));
    return await saved;
  }
  // A view that lives with its source is saved with the properties; a linked
  // database's view lives on the page showing it and is saved after them.
  // Both show at once, so a new column appears where the view puts it and a
  // setting changed right after builds on this one.
  // A property made from a view stays out of the source's other tables that
  // set what they show, and out of the tables views in other layouts left
  // behind, the one it was made from too (madePropertyViews).
  const commitProperties = async (changed: readonly GraphProperty[], isCurrent: () => boolean, view?: GraphView, from?: string) => {
    await saveProperties(changed, isCurrent, view, from);
  };
  /** Whether they were saved where they were made. */
  async function saveProperties(changed: readonly GraphProperty[], isCurrent: () => boolean, view?: GraphView, from?: string) {
    const properties = distinctGraphPropertyNames(graph.properties, changed)
      .map((next) => withButtonLabelSettled(next, graph.properties.find(({ id }) => id === next.id)));
    if (!properties.length) return true;
    const saved: GraphOperation[] = properties.map((property) => ({ kind: "upsertProperty", property }));
    const views = madePropertyViews(graph, pageId, properties, { from, shown: view });
    const shown: GraphOperation[] = views.map((next) => ({ kind: "upsertView", view: next }));
    const together = shown.length > 0 && graphOperationsAuthorityPageId(graph, pageId, [...saved, ...shown]) !== null;
    // It joins the history as it is sent, whether or not the menu that asked is still open, and leaves it refused.
    const persistStep = async (operations: GraphOperation[]) => {
      const withdraw = stepping ? undefined : recordPropertiesEdited(recordProperties, graph, properties);
      const done = await persist(operations);
      if (!done) withdraw?.();
      return done;
    };
    // The views of a page other than the source's go first, naming the new
    // property before the source has it: the server leaves that page's tables
    // as they are and hides it in the source's (database_new_property_hiding.go).
    // The writes go out in the order made (nativeContentGraphWriteCoordinator).
    const viewsSaved = shown.length && !together ? persist(shown) : undefined;
    if (!await saveShownAtOnce(graph, pageId, together ? [...saved, ...shown] : saved, persistStep, isCurrent, () => setGraph((current) => ({
      ...current,
      rows: rowsWhileTypeChanges(current.rows, current.properties, properties),
      properties: graphPropertiesAfterCommit(current.properties, properties),
      views: current.views.map((candidate) => views.find((next) => next.id === candidate.id) ?? candidate),
    })))) return false;
    if (viewsSaved && (!await viewsSaved || !isCurrent())) return false;
    // A new Verification property brings its Owner, which the server adds.
    const verifying = properties.some((property) => property.type === "verification"
      && graph.properties.find((candidate) => candidate.id === property.id)?.type !== "verification");
    if (verifying && pageId && rereadGraph) await rereadGraph(pageId);
    setMessage(i18next.t("databaseView:status.saved"));
    return true;
  }

  let stepping = false;
  // Only what the step changed goes back, or again, on the properties as shown (propertyWithChange).
  async function stepProperties(from: readonly GraphProperty[], to: readonly GraphProperty[]) {
    stepping = true;
    try {
      return await saveProperties(propertiesStepped(graph.properties, from, to), () => true);
    } finally {
      stepping = false;
    }
  }

  return {
    organizationId,
    rowEditedHere: (rowId) => {
      const now = new Date().toISOString();
      const by = session?.user.id;
      setGraph((current) => current.rows.some(({ id }) => id === rowId)
        ? { ...current, rows: current.rows.map((row) => row.id === rowId ? { ...row, updatedAt: now, ...(by ? { lastEditedBy: by } : {}) } : row) }
        : current);
    },
    searchPlaces: session && pageId ? (query,signal) => api.searchPlaces(session,pageId,query,signal) : undefined,
    // A person cell offers its workspace's people, not its
    // organization's other workspaces' (organization_people_workspace.go),
    // and those it invited by an address without an account yet.
    searchPeople: session
      ? (input, options) => api.searchOrganizationPeople(session, { ...input, ...(workspaceId ? { workspaceId, invitees: true } : {}) }, options)
      : undefined,
    ...(session ? databaseButtonWays({ graph, pageId, session, rereadGraph }) : {}),
    // Rows made, trashed and brought back, taken away as made, and duplicated (nativeTableRowSteps.ts).
    ...rowSteps,
    // A paste's step takes its rows to the trash and puts back what the rows it filled held; made again, both come back.
    // Both show at the key, neither waiting for the other's answer.
    async stepRows(step, forward) {
      if (!step.values?.length) return rowSteps.stepRows!(step, forward);
      const [stepped, restored] = await Promise.all([!step.rowIds.length || rowSteps.stepRows!(step, forward), restoreValues(step.values, forward)]);
      return stepped && restored;
    },
    // Taken as the press found the table: what it shows on the way (its rows, the values) is its own (tableCellPaste.ts).
    async pasteRows(source, changed, made, isCurrent, subitemPair, alongside) {
      if (!isCurrent()) return [];
      const rows = peopleRowsWritten(graph, rowsWithinLimits(graph, changed.map((row) => rowDatesOnWritersClock(rowChange(graph.rows, row)))));
      const values = valueChangesOf(graph, rows).filter(({ before, after }) => !sameCell(before, after));
      const pasted = rowSteps.makeRows(source, made.parentId, made.afterRowId, made.seeds, made.rows, subitemPair);
      // Dates written over in the rows it fills are the same step (saveRows).
      const datesAnswered = pasted.rows.length ? recordDates?.(datesMovedBy(graph, rows, setGraph)) : undefined;
      const step: RowStep = { key: `rows/pasted/${newId()}`, kind: "made", rowIds: pasted.rows.map(({ id }) => id), made: pasted.rows, values };
      const drop = pasted.rows.length ? recordRows?.(step, Boolean(datesAnswered)) : undefined;
      // The rows filled go before the rows made: a ⌘Z pressed meanwhile waits for their dates' answer alone.
      const refused = new Set<string>();
      const filled = rows.length ? saveRows(rows, () => true, false, false, undefined, refused) : Promise.resolve(true);
      const placed = pasted.make();
      if (step.rowIds.length) alongside?.(step.rowIds);
      if (!await filled && !refused.size) for (const { id } of rows) refused.add(id);
      datesAnswered?.();
      for (const id of await placed) refused.add(id);
      // The step is what the server took: a part refused, the rest still goes back together.
      if (refused.size) Object.assign(step, { rowIds: step.rowIds.filter((id) => !refused.has(id)), made: pasted.rows.filter(({ id }) => !refused.has(id)),
        values: values.filter(({ rowId }) => !refused.has(rowId)) });
      if (!step.rowIds.length && !step.values?.length) drop?.();
      return [...step.rowIds];
    },
    commitRows,
    commitRowTitleAsRead,
    restoreValues,
    // Only their places go, with the values the move sets (`values`, another group's): the others stay as they are.
    async moveRows(rows, view, rowIds, isCurrent, values, withDates) {
      const moved = rows.map((row) => ({ ...row, values: values?.[row.id] ?? {} }));
      const step = rowMoveStep(graph, moved, view, rowIds);
      if (step.rows.length || step.view) recordMove?.(step, withDates);
      if (await saveRowMove(moveWrites, moved, view, isCurrent)) setMessage(i18next.t("databaseView:status.saved"));
    },
    stepMove: (step, forward) => stepRowMove(moveWrites, step, forward, setMessage),
    commitProperties,
    stepProperties,
    async deleteProperties(propertyIds, isCurrent) {
      const ids = [...new Set(propertyIds)].filter((id) => graph.properties.some((property) => property.id === id && property.type !== "title"));
      if (!ids.length || !await persist(ids.map((id) => ({ kind: "deleteProperty", propertyDeletion: propertyDeletion(id) })))) return;
      if (!isCurrent()) return;
      setGraph((current) => ({ ...current, properties: withoutDeletedProperties(current.properties, ids) }));
      setMessage(i18next.t("databaseView:status.deleted"));
    },
    async updateView(view, isCurrent, step) {
      if (refuseViewQueryGrowth(graph.views.find((candidate) => candidate.id === view.id)?.config, view.config, setMessage)) return;
      const save = step && persistViewStep ? (operations: GraphOperation[]) => persistGraphOperationRuns(graph, pageId, operations, persistViewStep) : persist;
      const write = viewWriteFollowingTitle(graph, view);
      if (!await saveShownAtOnce(graph, pageId, write.operations, save, isCurrent, () => setGraph((current) => ({
        ...current, views: write.apply(current.views),
      })))) return;
      setMessage(i18next.t("databaseView:status.saved"));
    },
    // After a deletion still being sent, so the server holds it.
    async viewShown(view) {
      const authorityPageId = graphOperationsAuthorityPageId(graph, pageId, [{ kind: "upsertView", view }]);
      if (!authorityPageId || !session || !readAfterWrites) return;
      const shown = await readAfterWrites(authorityPageId, () => markDatabaseViewShown(session, authorityPageId, view.id));
      if (shown?.changed && rereadGraph) await rereadGraph(authorityPageId);
    },
  };
}

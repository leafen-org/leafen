import type { ProductStatusSink } from "@/lib/productStatus";
import type { Dispatch, SetStateAction } from "react";
import { i18next } from "@/i18n";
import { refuseViewQueryGrowth } from "@/lib/viewQueryBound";
import { api } from "@/api";
import {
  createGraphProperty,
  type ContentGraph,
  type GraphDataSource,
  type GraphOperation,
  type GraphProperty,
  type GraphRow,
  type GraphRowValue,
  type GraphView,
} from "@/contentGraph";
import type { DatabaseDependencyGraphResponse } from "@/databaseQueryWire.generated";
import type { ViewFilterSeedValues } from "@/components/database/query";
import { writtenDateRange } from "@/components/database/dateUtils";
import { firstViewDateSource } from "@/components/database/viewDateSource";
import { newId } from "@/lib/ids";
import { persistRowParts } from "@/lib/graphChangeParts";
import { graphPositionBetween } from "@/lib/nativeBoardProductAdapter";
import {
  graphDataSourceAuthorityPageId,
  persistGraphOperationRuns,
  rowsWithinLimits,
  saveRowsShownAtOnce,
  saveShownAtOnce,
  showRowsChanged,
} from "@/lib/nativeGraphAuthority";
import { rowPlaceAsWritten } from "@/lib/rowPlaceKept";
import type { Session } from "@/types";
import { newRowStart } from "@/lib/newRowStart";
import { makeRowHere } from "@/lib/rowMadeHere";
import { madeByReader } from "@/lib/databaseEditableAlone";
import { spliceItems } from "@/lib/rowsReplaced";
import { recordRowMade, type RecordRows } from "@/lib/nativeTableRowSteps";
import { valueChangesOf, type ValueChange } from "@/lib/nativeTableProductAdapter";
import { sameCell } from "@/lib/valueSteps";
import { viewWriteFollowingTitle } from "@/lib/databaseTitleShown";
import { rowDatesOnWritersClock } from "@/lib/writerClock";
import { writtenCell } from "@/lib/writtenCell";
import { showDependencyShifts } from "@/lib/dependencyShiftShown";
import { datesMovedBy, type RecordDatesShown } from "@/lib/datesShownAhead";

export type NativeTimelineDependencyRead = {
  cursor: string | null;
  dataSourceId: string;
  expectedRevision: number;
  signal: AbortSignal;
  visibleRowIds: readonly string[];
};

export type NativeTimelineProductAdapter = {
  /** alongside: what the press changes with the row (its title's editor), run as it shows so both draw together; `after`: the bar it is linked after, drawn so. */
  createDatedRow(source: GraphDataSource, view: GraphView, dayKey: string, seeds: ViewFilterSeedValues, isCurrent: () => boolean,
    alongside?: (row: GraphRow) => void, after?: { predecessorRowId: string; revision: number }): Promise<GraphRow | null>;
  createDatePropertyAndSelect(source: GraphDataSource, view: GraphView, name: string, isCurrent: () => boolean): Promise<void>;
  /**
   * id: the link's, which the caller shows before the server has it (timelineDependencyEdits); `propertyId`: the database's
   * Blocked by, whose value the link is, a step of the page's ⌘Z. Says whether the server took it.
   */
  createDependency(source: GraphDataSource, successorRowId: string, predecessorRowId: string, revision: number, isCurrent: () => boolean, id?: string, propertyId?: string): Promise<boolean>;
  /** Takes the links between two rows (`link`, in the Blocked by `propertyId`) away by their IDs, or, none known yet, by that value; saying whether the server took it. */
  deleteDependency(source: GraphDataSource, edgeIds: readonly string[], revision: number, isCurrent: () => boolean,
    link?: { successorRowId: string; predecessorRowId: string; propertyId: string }): Promise<boolean>;
  loadDependencies(input: NativeTimelineDependencyRead): Promise<DatabaseDependencyGraphResponse>;
  /** Writes a row's values, and those of the rows that move with it (`alongside`, by row: chosen bars carried along the days), in one write. */
  moveOrResizeRow(rowId: string, values: Readonly<Record<string, unknown>>, isCurrent: () => boolean, alongside?: Readonly<Record<string, Readonly<Record<string, unknown>>>>): Promise<void>;
  /** A person's change to the view's settings (`step`) is a step of the page's ⌘Z; one a program makes is not. */
  updateView(view: GraphView, isCurrent: () => boolean, step?: boolean): Promise<void>;
};

type AdapterOptions = {
  graph: ContentGraph;
  pageId: string | null;
  persistGraphOperations(pageId: string, operations: GraphOperation[]): Promise<boolean>;
  /** Saves a person's change to views as one step of the page's ⌘Z (useContentGraphWrites commitViewStep). */
  persistViewStep?(pageId: string, operations: GraphOperation[]): Promise<boolean>;
  session: Session;
  setGraph: Dispatch<SetStateAction<ContentGraph>>;
  setMessage: ProductStatusSink;
  /** A bar made here joins the page's ⌘Z, as a table's row (nativeTableRowSteps.ts). */
  recordRows?: RecordRows;
  /** A value written here other than a date joins it too, as a table's (nativeTableProductAdapter.ts). */
  recordValues?(changes: readonly ValueChange[], withDates?: boolean, apart?: boolean): ((refused?: (change: ValueChange) => boolean) => void) | void;
  /** Its dates moved, a step of it as they show, the server's date command taking them back (useDatabaseDateCommandHistory). */
  recordDates?: RecordDatesShown;
};

function rowValue(property: GraphProperty, value: unknown): GraphRowValue {
  return writtenCell(property.type, value);
}

export function createNativeTimelineProductAdapter({
  graph,
  pageId,
  persistGraphOperations,
  persistViewStep,
  session,
  setGraph,
  setMessage,
  recordRows,
  recordValues,
  recordDates,
}: AdapterOptions): NativeTimelineProductAdapter {
  async function persist(operations: GraphOperation[]) {
    return persistGraphOperationRuns(graph, pageId, operations, persistGraphOperations);
  }

  async function updateView(view: GraphView, isCurrent: () => boolean, step?: boolean) {
    if (refuseViewQueryGrowth(graph.views.find((candidate) => candidate.id === view.id)?.config, view.config, setMessage)) return;
    const save = step && persistViewStep ? (operations: GraphOperation[]) => persistGraphOperationRuns(graph, pageId, operations, persistViewStep) : persist;
    const write = viewWriteFollowingTitle(graph, view);
    if (!await saveShownAtOnce(graph, pageId, write.operations, save, isCurrent, () => setGraph((current) => ({
      ...current, views: write.apply(current.views),
    })))) return;
    setMessage(i18next.t("databaseView:status.saved"));
  }

  /**
   * A link drawn or taken away is its later task's Blocked by (`propertyId` of `rowId`, `linked` what it names after), which
   * the server writes along (database_dependency_relations.go): it shows there as it is made, the task it moves with it, and is
   * a step of the page's ⌘Z as any value a row holds (valueSteps.ts), the dates it moved the same step. A link whose ID isn't
   * known yet, given back a moment before, goes by that value.
   */
  async function saveLink(sent: GraphOperation[], isCurrent: () => boolean, propertyId: string | undefined, rowId: string | undefined,
    linked: (held: readonly string[]) => string[]) {
    const row = propertyId ? graph.rows.find((candidate) => candidate.id === rowId) : undefined, before = propertyId ? row?.values[propertyId] : undefined;
    const after: GraphRowValue = { type: "relation", value: linked(Array.isArray(before?.value) ? before.value.filter((id): id is string => typeof id === "string") : []) };
    const next = row && propertyId ? { ...row, values: { [propertyId]: after } } : undefined;
    const operations: GraphOperation[] = sent.length || !next ? sent : [{ kind: "upsertRow", row: rowPlaceAsWritten(graph, next) }];
    if (!operations.length) return false;
    const datesAnswered = next && recordDates?.(datesMovedBy(graph, [next], setGraph, operations));
    const withdraw = next && propertyId ? recordValues?.([{ rowId: next.id, propertyId, type: "relation", before, after }], Boolean(datesAnswered), true) : undefined;
    const saved = persist(operations);
    if (next) showRowsChanged(graph, [next], operations, setGraph, session?.user.id);
    else if (isCurrent()) showDependencyShifts(graph, operations, setGraph);
    const written = await saved;
    datesAnswered?.();
    if (!written) {
      withdraw?.();
      // Refused, it goes as it is answered; what else it changed as the page is read again.
      if (next && propertyId) setGraph((current) => ({ ...current, rows: current.rows.map((shown) => shown.id === next.id && sameCell(shown.values[propertyId], after)
        ? { ...shown, values: { ...shown.values, [propertyId]: before ?? { ...after, value: null } } } : shown) }));
      return false;
    }
    if (isCurrent()) setMessage(i18next.t("databaseView:status.saved"));
    return true;
  }

  return {
    async createDatedRow(source, view, dayKey, seeds, isCurrent, alongside, after) {
      const title = graph.properties.find((property) => property.dataSourceId === source.id && property.type === "title");
      const datePropertyId = typeof view.config.timelineBy === "string"
        ? view.config.timelineBy
        : typeof view.config.calendarBy === "string"
          ? view.config.calendarBy
          // The date the timeline shows by when it names none (TimelineView).
          : firstViewDateSource(graph.properties.filter((property) => property.dataSourceId === source.id))?.id;
      const dateProperty = graph.properties.find((property) => property.id === datePropertyId && property.dataSourceId === source.id);
      if (!title || !dateProperty) return null;
      const endProperty = graph.properties.find(property => property.id === view.config.timelineEndBy
        && property.dataSourceId === source.id && property.type === "date" && property.id !== dateProperty.id);
      const range = writtenDateRange(dayKey);
      // A rollup's dates are its related pages': a page made by one has none of its own; one made with no day
      // (the table's "+ 새로 만들기") has none either.
      const dates = dateProperty.type !== "date" || !dayKey ? {} : endProperty && range.end
        ? { [dateProperty.id]: rowValue(dateProperty, range.start), [endProperty.id]: rowValue(endProperty, range.end) }
        : { [dateProperty.id]: rowValue(dateProperty, dayKey) };
      const sourceProperties = new Map(graph.properties.filter((property) => property.dataSourceId === source.id).map((property) => [property.id, property]));
      const seeded = Object.fromEntries(Object.entries(seeds.properties).flatMap(([propertyId, value]) => {
        const property = sourceProperties.get(propertyId);
        return property ? [[propertyId, rowValue(property, value)]] : [];
      }));
      const siblings = graph.rows.filter((row) => row.dataSourceId === source.id);
      const start = newRowStart(source, title.id, graph.properties);
      const row = rowDatesOnWritersClock<GraphRow>({
        id: newId(),
        dataSourceId: source.id,
        subitemParentId: null,
        position: graphPositionBetween(siblings.at(-1)?.position, undefined),
        values: { ...start?.values, ...seeded, ...(seeds.title || !start ? { [title.id]: rowValue(title, seeds.title ?? "") } : {}), ...dates },
        // A page made here has nothing in it yet.
        hasContent: false,
        ...start?.look,
      });
      // Made on this device first and sent behind (rowMadeHere.ts), its bar
      // drawn in the press with its title's editor (alongside), as a table's
      // row typed in place: its page opens later from what is kept here, as
      // that row's does, not waited for (it held the bar up to 300 ms). One
      // made `after` a bar goes with the link drawn to it, in the same change,
      // which the server moves past that bar where they would overlap, as a
      // link drawn to a bar moves it (database_dependency_link_shift.go).
      const link = after && { kind: "upsertDependencyEdge" as const, dependencyEdge: { id: newId(), dataSourceId: source.id,
        predecessorRowId: after.predecessorRowId, successorRowId: row.id, expectedRevision: after.revision } };
      const { saved } = makeRowHere(row, session.user.id, () => persist(link ? [{ kind: "upsertRow", row }, link] : [{ kind: "upsertRow", row }]),
        () => setGraph((current) => ({ ...current, rows: current.rows.filter((candidate) => candidate.id !== row.id) })));
      // A bar made here is a step of the page's ⌘Z from its press, left
      // empty with Escape or not: a title typed at once is taken back first,
      // then the bar, and ⌘⇧Z brings it back, as a table's row
      // (recordRowMade) — one moved by its link with it, its move and all.
      // One its database's reader makes is none: taking it back is a change of the database.
      const theirs = madeByReader(graph, source.id);
      if (!theirs.editableForMe) recordRowMade(recordRows, row, saved, link ? Object.keys(dates) : undefined);
      if (!isCurrent()) return null;
      // Put in as a splice of the rows shown (lib/rowsReplaced.ts): what the views work out of their rows is worked out for it alone;
      // moved by its link where they would overlap in the same frame (dependencyShiftShown.ts).
      setGraph((current) => ({ ...current, rows: spliceItems(current.rows, [], [[current.rows.length, { ...row, ...theirs }]]) }));
      if (link) showDependencyShifts(graph, [{ kind: "upsertRow", row }, link], setGraph);
      setMessage(i18next.t("databaseView:status.saved"));
      alongside?.(row);
      return row;
    },
    async createDatePropertyAndSelect(source, view, name, isCurrent) {
      const created = createGraphProperty(
        graph.properties.filter((property) => property.dataSourceId === source.id),
        source.id,
        "date",
        name,
        {},
      );
      const nextView: GraphView = { ...view, config: { ...view.config, timelineBy: created.property.id } };
      // Shown in the press and saved behind it, as a setting is (a press answers
      // on the next frame); one the server refuses
      // goes as the page is read again. Shown once saved, the timeline stayed
      // on "날짜 속성 없음" for the server's round trip.
      if (!await saveShownAtOnce(graph, pageId, [...created.operations, { kind: "upsertView", view: nextView }], persist, isCurrent, () => setGraph((current) => ({
        ...current,
        properties: [...current.properties, created.property],
        views: current.views.map((candidate) => candidate.id === view.id ? nextView : candidate),
      })))) return;
      setMessage(i18next.t("databaseView:status.saved"));
    },
    createDependency(source, successorRowId, predecessorRowId, revision, isCurrent, id = newId(), propertyId) {
      return saveLink([{ kind: "upsertDependencyEdge", dependencyEdge: { id, dataSourceId: source.id, predecessorRowId, successorRowId, expectedRevision: revision } }],
        isCurrent, propertyId, successorRowId, (held) => [...held.filter((rowId) => rowId !== predecessorRowId).sort(), predecessorRowId]);
    },
    deleteDependency(source, edgeIds, revision, isCurrent, link) {
      return saveLink(edgeIds.map((id) => ({ kind: "deleteDependencyEdge", dependencyEdgeDeletion: { id, dataSourceId: source.id, expectedRevision: revision } })),
        isCurrent, link?.propertyId, link?.successorRowId, (held) => held.filter((rowId) => rowId !== link?.predecessorRowId).sort());
    },
    loadDependencies({ cursor, dataSourceId, expectedRevision, signal, visibleRowIds }) {
		const authorityPageId = graphDataSourceAuthorityPageId(graph, pageId, dataSourceId);
		if (!authorityPageId) throw new Error("Timeline dependency read requires a page.");
		return api.databaseDependencyGraph(session, authorityPageId, {
        cursor,
        dataSourceId,
        expectedRevision,
        limit: 100,
        visibleRowIds: [...visibleRowIds],
      }, signal);
    },
    async moveOrResizeRow(rowId, values, isCurrent, alongside = {}) {
      // Only the values changed go, which the server merges into the row's others; the rows moved
      // with it go in the same write, one date command and one step of ⌘Z (database_date_commands.go).
      const nexts = rowsWithinLimits(graph, Object.entries({ ...alongside, [rowId]: values }).flatMap(([id, written]) => {
        const row = graph.rows.find((candidate) => candidate.id === id);
        if (!row) return [];
        const properties = new Map(graph.properties.filter((property) => property.dataSourceId === row.dataSourceId).map((property) => [property.id, property]));
        const nextValues: typeof row.values = {};
        for (const [propertyId, value] of Object.entries(written)) {
          const property = properties.get(propertyId);
          if (property) nextValues[propertyId] = rowValue(property, value);
        }
        // A bar's times are the writer's moments, a moved one on its zone at its new day's offset (writerClock.ts).
        return [rowDatesOnWritersClock({ ...row, values: nextValues })];
      }));
      if (!nexts.some((next) => next.id === rowId)) return;
      // A value other than a date — a new bar's title — that changes is a
      // step of the page's ⌘Z as it shows, as a table's: a title typed into
      // a bar just made is taken back first, then the bar; one left as it was (Escape out of an empty title) is
      // none. Its dates are a step as they show too, the server's date command's to undo, a ⌘Z pressed before its answer
      // waiting for it (recordDatesShown), the same step as the values written with them.
      const steps = valueChangesOf(graph, nexts).filter(({ before, after }) => !sameCell(before, after));
      const datesAnswered = recordDates?.(datesMovedBy(graph, nexts, setGraph));
      const withdraw = steps.length ? recordValues?.(steps, Boolean(datesAnswered)) : undefined;
      let written = false;
      const refused = new Set<string>();
      const shown = await saveRowsShownAtOnce(graph, pageId, nexts, async (operations) => (written = await persistRowParts(operations, persist, refused)),
        isCurrent, setGraph, session.user.id);
      datesAnswered?.();
      if (!written) withdraw?.(refused.size ? ({ rowId: id }) => refused.has(id) : undefined);
      if (!shown) return;
      setMessage(i18next.t("databaseView:status.saved"));
    },
    updateView,
  };
}

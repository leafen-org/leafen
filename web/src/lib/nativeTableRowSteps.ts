import type { ProductStatusSink } from "@/lib/productStatus";
import type { Dispatch, SetStateAction } from "react";
import { i18next } from "@/i18n";
import type { ContentGraph, GraphDataSource, GraphOperation, GraphRow } from "@/contentGraph";
import { newId } from "@/lib/ids";
import { graphChangeParts } from "@/lib/graphChangeParts";
import { graphPositionBetween } from "@/lib/graphPosition";
import { rowsWithinLimits, saveRowsShownAtOnce } from "@/lib/nativeGraphAuthority";
import type { NativeTableProductAdapter, ValueChange } from "@/lib/nativeTableProductAdapter";
import type { Session } from "@/types";
import { newRowStart } from "@/lib/newRowStart";
import { holdRowsGone, rowsDrawn, rowsHolderPage, withoutRows, withRowsAsDrawn } from "@/lib/rowsShownAtPress";
import { sendRowTrash } from "@/lib/rowTrashKept";
import type { PageGraphStore } from "@/lib/pageGraphStore";
import { makeRowHere, makeRowsHere, rowFilledWith } from "@/lib/rowMadeHere";
import { madeByReader } from "@/lib/databaseEditableAlone";
import { sameHeld } from "@/lib/datesShownAhead";
import { rowPlace } from "@/lib/rowPlaceKept";
import { replaceItems, spliceItems } from "@/lib/rowsReplaced";
import { saveViewShown, viewOrderStepWrite, type ViewOrderStep } from "@/lib/nativeRowMoveSteps";
import { createTableRowCopies } from "@/lib/nativeTableRowCopies";
import { createTableRowsPasted } from "@/lib/nativeTableRowsPasted";
import { cutHere, cutRowAt, keepRowsAsTrashed, stepCutRowIn, type CutRowIn } from "@/lib/nativeTableCutRows";
import { chooseAsAtUndo, chooseStepRows, keepChoiceForRedo } from "@/lib/stepRowChoice";

/**
 * A step of rows: one made, which ⌘Z sends to the trash when it still holds
 * the values it was made with, or rows trashed, which it brings back. A title
 * typed into a new row is a step of its own, taken back first.
 */
/**
 * Rows a step made, trashed, copied or took away as made (`drawn`); a copy's
 * undo chooses the rows it came from again, and puts back the order of the
 * view keeping its own that the copies were placed in (`view`). Rows a paste
 * made carry the values it gave the rows it filled (`values`), taken back and
 * given again with them (nativeTableProductAdapter pasteRows).
 */
export type RowStep = { key: string; kind: "made" | "trashed" | "copied" | "discarded"; rowIds: readonly string[];
  /** Rows made, as they were made. */ made?: readonly GraphRow[];
  from?: readonly string[]; drawn?: readonly GraphRow[]; view?: ViewOrderStep; values?: readonly ValueChange[]; /** A row made's values its making may move (dates by its link). */ moves?: readonly string[];
  /** Rows a press keeps hidden until the server has them in the trash (useDatabaseRowActions): a step of them taken meanwhile lets them go first. */
  letGo?: () => void;
  /** What a paste brought in beside the rows it made (nativeTableRowsPasted.ts): those cut, each going back where it was, the database they came into, and what settles once all came. */
  cut?: readonly CutRowIn[]; dataSourceId?: string; settled?: Promise<void> };

/** A table's row steps: rows made, trashed and brought back, taken away as made, and duplicated. */
export type TableRowSteps = Pick<NativeTableProductAdapter, "createRow" | "publishCreatedRow" | "fillCreatedRow" | "deleteRows" | "discardRow" | "rowsTrashed"
  | "stepRows" | "duplicateRows" | "putRowsIn"> & { makeRows: MakeRows };

/**
 * Rows made after a row among its parent's, in order — each with the values
 * `seeds` give (written as a new row's are) and its own — shown together, no
 * step of their own: `make` shows and sends them, and gives those the server
 * didn't take, which leave again.
 */
type MakeRows = (source: GraphDataSource, parentId: string | null, afterRowId: string | null, seeds: Readonly<Record<string, unknown>>,
  rows: readonly GraphRow["values"][], subitemPair?: { parentPropertyId: string; childrenPropertyId: string }) => { rows: GraphRow[]; make(): Promise<string[]> };

/** How many rows made together one change carries: the server takes a change whole, and one of its rows at a time waits for no other writer long. */
const ROWS_MADE_BY_ONE_CHANGE = 200;

export type RowStepOptions = {
  graph: ContentGraph;
  pageId: string | null;
  /** Saves the table's writes on the pages that hold them (nativeTableProductAdapter persist). */
  persist(operations: GraphOperation[]): Promise<boolean>;
  rereadGraph?(pageId: string): Promise<boolean>;
  session?: Session | null;
  setGraph: Dispatch<SetStateAction<ContentGraph>>;
  setMessage: ProductStatusSink;
  /** A row made or rows trashed here, which join the page's ⌘Z; what it gives takes the step out again. */
  recordRows?: RecordRows;
  /** The open page's graph store, where a step's rows show ahead of the server (holdRowsGone). */
  store?: PageGraphStore | null;
  /** The workspace the page is in, which a page copied in from another goes to. */
  workspaceId?: string | null;
};

/**
 * Records a step of rows as it shows; what it gives takes the step out again: the save refused, or a notice's button took back what it did (`taken`).
 * Dates shown moved just before are the same step (`withDates`, useDatabaseDateCommandHistory recordWithDates).
 */
export type RecordRows = (step: RowStep, withDates?: boolean) => ((taken?: boolean) => void) | void;

/** The key of the step of the page's ⌘Z that made a row (recordRowMade). */
export const rowMadeStepKey = (rowId: string) => `rows/made/${rowId}`;

/**
 * A row made where it shows is a step of the page's ⌘Z from the press that
 * made it, before what is typed into it next — a title typed at once is
 * taken back first, then the row, in a table, board, list and gallery
 * alike; recorded at the server's answer, it came after
 * the title's step, so the first ⌘Z found the row changed and did nothing
 * and the row was never taken away. The server refusing the row takes the
 * step out again.
 */
export function recordRowMade(recordRows: RecordRows | undefined, row: GraphRow, saved: Promise<boolean>, moves?: readonly string[]) {
  const drop = recordRows?.({ key: rowMadeStepKey(row.id), kind: "made", rowIds: [row.id], made: [row], moves });
  if (drop) void saved.then((ok) => { if (!ok) drop(); });
}

// The values people set, not those Leafen works out (a formula, a rollup,
// when and by whom a row was made or changed).
const VALUES_SET_BY_PEOPLE = new Set(["title", "rich_text", "number", "url", "email", "phone", "select", "multi_select", "status", "person",
  "relation", "date", "files", "checkbox"]);
// The values Leafen works out and writes itself, which a row's write never
// carries: the server refuses a row sent with them. An ID's number goes with
// a row brought back as made, which keeps it (database_unique_id_allocation.go).
const VALUES_WORKED_OUT = new Set(["created_time", "last_edited_time", "created_by", "last_edited_by", "rollup", "formula",
  "button", "location", "last_visited_time"]);

/** A row's values as a write bringing it back carries them: those Leafen works out left for the server, its ID's number kept. */
function valuesWritten(values: GraphRow["values"]): GraphRow["values"] {
  return Object.fromEntries(Object.entries(values).filter(([, value]) => !VALUES_WORKED_OUT.has(value?.type ?? "")));
}

function descendantIds(rows: readonly GraphRow[], rootIds: readonly string[]) {
  const admitted = new Set(rootIds);
  let changed = true;
  while (changed) {
    changed = false;
    for (const row of rows) {
      if (row.subitemParentId && admitted.has(row.subitemParentId) && !admitted.has(row.id)) {
        admitted.add(row.id);
        changed = true;
      }
    }
  }
  return admitted;
}

// A row put in its place among its siblings, as the page shows it read again: a row made before or after another
// isn't left at the end until then. A splice of the rows shown (lib/rowsReplaced.ts), so what the views work out of
// their rows — their pages, their order — is worked out for it alone: made anew, every row's page was made again and
// a list drew all its rows again for the one made (2026-11-14).
function withRowPlaced(shown: readonly GraphRow[], row: GraphRow) {
  const was = shown.findIndex(({ id }) => id === row.id);
  const rows = was < 0 ? shown : shown.filter(({ id }) => id !== row.id);
  const at = rows.findIndex((candidate) => candidate.dataSourceId === row.dataSourceId
    && (candidate.subitemParentId ?? null) === (row.subitemParentId ?? null) && candidate.position > row.position);
  return spliceItems(shown, was < 0 ? [] : [was], [[at < 0 ? rows.length : at, row]]);
}

// The rows a step last took to the trash with their sub-items, as drawn
// then: the next step back brings them back so, at the press.
const drawnWhenTrashed = new WeakMap<RowStep, readonly GraphRow[]>();
// The rows a paste's cut brought in, as drawn when they were taken back out.
const cutRowsDrawn = new Map<string, GraphRow>();
// The hold a step's rows are shown by while its server half is on its way: the step taken again meanwhile (⌘Z
// then ⌘⇧Z at once, the step landing as it is taken) lets it go, the rows shown one way at a time.
const stepHolds = new WeakMap<RowStep, () => void>();

export function createTableRowSteps({ graph, pageId, persist, rereadGraph, session, setGraph, setMessage, recordRows, store, workspaceId }: RowStepOptions): TableRowSteps {
  // A step's rows leave for the trash, or come back as drawn, at the press,
  // shown so over every read of the page meanwhile (holdRowsGone); their
  // row pages are written behind, each read first — one already where the
  // step takes it is left — and the page read again. They go as the
  // trash's one way (rowTrashKept.ts): kept for a server out of reach, they
  // stay as shown and go once it can take them, the page read then. One the
  // server refuses, changed since, puts the rows back as they were, the table
  // saying so (a press answers on the next frame — ⌘Z of a copy waited for
  // the server, 925 ms on a NAS, and a server out of reach was said to be a
  // row changed elsewhere, and the row came back 25 ms after ⌘Z).
  function showMoved(step: RowStep, rowIds: readonly string[], trash: boolean) {
    const drawn = trash ? (store ? rowsDrawn(store, rowIds, true) : graph.rows.filter(({ id }) => descendantIds(graph.rows, rowIds).has(id)))
      : drawnWhenTrashed.get(step) ?? step.drawn ?? [];
    if (trash && drawn.length) drawnWhenTrashed.set(step, drawn);
    if (!drawn.length) return { drawn, shown: false, release: () => {} };
    if (store) {
      stepHolds.get(step)?.();
      const release = holdRowsGone(store, drawn, !trash, true);
      stepHolds.set(step, () => release());
      return { drawn, shown: true, release };
    }
    setGraph(trash ? withoutRows(new Set(drawn.map(({ id }) => id))) : withRowsAsDrawn(drawn));
    return { drawn, shown: true, release: (refused: boolean | "kept" = false) => {
      if (refused === true) setGraph(trash ? withRowsAsDrawn(drawn) : withoutRows(new Set(drawn.map(({ id }) => id))));
    } };
  }
  // `choose`: what is chosen as rows brought back show (stepRowChoice.ts), at once where they come back drawn, else once the server has them.
  async function moveRows(step: RowStep, rowIds: readonly string[], trash: boolean, choose?: () => void) {
    if (!session) return false;
    const { drawn, shown, release } = showMoved(step, rowIds, trash);
    const chooseBack = () => choose?.();
    if (shown && !trash) chooseBack();
    // A paste taken back before all it brings came takes back all that did.
    if (step.settled) { await step.settled; rowIds = step.rowIds; }
    const sent = !rowIds.length ? "sent" : await sendRowTrash(session, rowIds, trash, { pageId: rowsHolderPage(graph, drawn, pageId), drawn }).catch(() => null);
    const reading = pageId && rereadGraph ? rereadGraph(pageId).catch(() => false) : null;
    if (sent === "kept") {
      release("kept");
      return true;
    }
    if (sent === null) release(true);
    await reading;
    release();
    if (sent === null) setMessage(i18next.t("databaseView:status.undoChanged"), "default");
    else if (!trash && !shown) chooseBack();
    return true;
  }

  // The rows a paste brought in by a cut go back where they were cut from, or come in again (nativeTableCutRows.ts):
  // another of this database's to its place in it, where its view keeps no order of its own.
  async function stepCut({ cut = [], dataSourceId = "", view, settled }: RowStep, forward: boolean) {
    if (!session || !cut.length && !settled) return true;
    const show = () => {
      const elsewhere = cut.filter((one) => !cutHere(one, dataSourceId)).map(({ rowId }) => rowId);
      if (!store || !elsewhere.length) return null;
      const drawn = forward ? elsewhere.flatMap((id) => cutRowsDrawn.get(id) ?? []) : rowsDrawn(store, elsewhere);
      if (!forward) for (const row of drawn) cutRowsDrawn.set(row.id, row);
      return holdRowsGone(store, drawn, forward, true);
    };
    let release = show();
    await settled;
    release ??= show();
    let refused = false;
    for (const one of forward ? cut : [...cut].reverse()) {
      if (!cutHere(one, dataSourceId)) await stepCutRowIn(session, one, dataSourceId, forward).catch(() => { refused = true; });
      else if (!view && "dataSourceId" in one.from) {
        const next = { ...graph.rows.find(({ id }) => id === one.rowId), ...cutRowAt(one, forward ? one.position : one.from.position) };
        if (!await saveRowsShownAtOnce(graph, pageId, [next], persist, () => true, setGraph, session.user.id)) refused = true;
      }
    }
    if (refused) setMessage(i18next.t("databaseView:status.undoChanged"), "default");
    if (cut.length && pageId && rereadGraph) await rereadGraph(pageId).catch(() => false);
    release?.(refused);
    return true;
  }

  // The title cell of a row drawn again, chosen once the table shows it: a
  // table's chosen cell is the one holding the focus.
  function chooseTitleOnceDrawn(rowId: string) {
    if (typeof document === "undefined") return;
    requestAnimationFrame(() => document.querySelector<HTMLElement>(
      `[data-table-row-id="${CSS.escape(rowId)}"] > [data-table-cell][data-title="true"]`)?.focus({ preventScroll: true }));
  }

  // ⌘Z takes a row made here to the trash only as it was left, or as the server filled it from its template
  // (rowFilledWith): one changed since by someone else stays, the table saying so, and a paste's others go.
  async function stepRows(step: RowStep, forward: boolean) {
    // ⌘Z brings trashed rows back chosen; ⌘⇧Z gives back what was chosen at that ⌘Z (stepRowChoice.ts).
    if (step.kind === "trashed") {
      if (forward) chooseAsAtUndo(step);
      else keepChoiceForRedo(step);
      return moveRows(step, step.rowIds, forward, () => chooseStepRows(step.rowIds));
    }
    // ⌘Z brings back a row taken away as made, as it was drawn, its title cell
    // chosen; ⌘⇧Z takes it away again, the choice left on its line
    // (useChosenCellOutlivesRow). It goes with the values people set and the
    // ID number it was given, which it keeps (3 however often it comes back),
    // the server working out its others.
    if (step.kind === "discarded") {
      const drawn = step.drawn ?? [];
      setGraph(forward ? withoutRows(new Set(step.rowIds)) : withRowsAsDrawn(drawn));
      if (!forward && step.rowIds[0]) chooseTitleOnceDrawn(step.rowIds[0]);
      return persist(forward ? step.rowIds.map((id) => ({ kind: "deleteRow" as const, rowDeletion: { id } }))
        : drawn.map(({ id, dataSourceId, subitemParentId, position, values }) => ({ kind: "upsertRow" as const,
          row: { id, dataSourceId, subitemParentId, position, values: valuesWritten(values) } })));
    }
    // ⌘Z takes copies away and chooses their rows again; ⌘⇧Z brings them back,
    // chosen as the views were at that ⌘Z — the copies, unless a press let them go since (stepRowChoice.ts).
    // The view's order the copies were written into goes back and comes again
    // with them, shown at the press: in a grouped view no row of which was
    // placed, ⌘D wrote the group's rows down first, and ⌘Z takes that back
    // with the copy.
    if (step.kind === "copied") {
      const view = step.view && viewOrderStepWrite(graph, step.view, forward);
      if (view) void saveViewShown({ graph, pageId, persist, setGraph }, view).catch(() => false);
      const cuts = stepCut(step, forward), both = (moved: Promise<boolean>) => Promise.all([moved, cuts]).then((done) => done.every(Boolean));
      if (!forward) keepChoiceForRedo(step);
      else if (chooseAsAtUndo(step)) return both(moveRows(step, step.rowIds, false));
      const moved = moveRows(step, step.rowIds, !forward, () => chooseStepRows(step.rowIds));
      if (!forward && step.from?.length) chooseStepRows(step.from);
      return both(moved);
    }
    // A row made again with ⌘⇧Z is chosen as it shows.
    if (forward) return moveRows(step, step.rowIds, false, () => chooseStepRows(step.rowIds));
    const people = new Set(graph.properties.filter(({ id, type }) => VALUES_SET_BY_PEOPLE.has(type) && !step.moves?.includes(id)).map(({ id }) => id));
    const asMade = (step.made ?? []).filter(({ id, values }) => {
      const shown = graph.rows[rowPlace(graph.rows, id)], filled = rowFilledWith(id);
      const asMadeWith = (propertyId: string) => sameHeld(shown.values[propertyId], values[propertyId])
        || Boolean(filled?.[propertyId]) && sameHeld(shown.values[propertyId], filled?.[propertyId]);
      return shown && Object.keys({ ...values, ...shown.values }).every((propertyId) => !people.has(propertyId) || asMadeWith(propertyId));
    }).map(({ id }) => id);
    if (asMade.length < step.rowIds.length) setMessage(i18next.t("databaseView:status.undoChanged"), "default");
    return !asMade.length || moveRows(step, asMade, true);
  }

  function publishCreatedRow(row: GraphRow, isCurrent: () => boolean) {
    if (!isCurrent()) return null;
    // In its place among its siblings (withRowPlaced).
    setGraph((current) => ({ ...current, rows: withRowPlaced(current.rows, row) }));
    setMessage(i18next.t("databaseView:status.saved"));
    return row;
  }

  // Made at once as createRow makes one, by one change (makeRowsHere) or as many as they fill (graphChangeParts), shown in one drawing.
  const makeRows: MakeRows = (source, parentId, afterRowId, seeds, rowsValues, subitemPair) => {
    const title = graph.properties.find((property) => property.dataSourceId === source.id && property.type === "title");
    if (!title || !rowsValues.length) return { rows: [], make: () => Promise.resolve([]) };
    const siblings = graph.rows.filter((row) => row.dataSourceId === source.id && row.subitemParentId === parentId);
    const at = afterRowId ? siblings.findIndex((row) => row.id === afterRowId) : -1;
    const next = at < 0 ? siblings.length : at + 1, after = siblings[next]?.position;
    let before = siblings[next - 1]?.position;
    const seeded = Object.fromEntries(Object.entries(seeds).flatMap(([propertyId, value]) => {
      const property = graph.properties.find((candidate) => candidate.dataSourceId === source.id && candidate.id === propertyId);
      return property ? [[property.id, { type: property.type, value }]] : [];
    }));
    const made = rowsValues.map((values) => {
      const start = newRowStart(source, title.id, graph.properties);
      before = graphPositionBetween(before, after);
      const [row] = rowsWithinLimits(graph, [{ id: newId(), dataSourceId: source.id, subitemParentId: parentId, position: before,
        values: { [title.id]: { type: "title", value: "" }, ...start?.values, ...seeded, ...values } as GraphRow["values"] }]);
      const parent = parentId && subitemPair ? { [subitemPair.parentPropertyId]: { type: "relation" as const, value: [parentId] } } : {};
      return { row, shown: { ...row, values: { ...row.values, ...parent }, hasContent: false, ...start?.look } as GraphRow };
    });
    const ids = made.map(({ shown }) => shown.id);
    return { rows: made.map(({ shown }) => shown), make() {
      const rowsMade = new Map(made.map(({ row }) => [row.id, row]));
      const saves = graphChangeParts(made.map(({ row }) => ({ kind: "upsertRow", row })), ROWS_MADE_BY_ONE_CHANGE).map((part) => {
        const partIds = part.flatMap((operation) => operation.kind === "upsertRow" ? [operation.row.id] : []);
        return makeRowsHere(partIds.map((id) => rowsMade.get(id)!), session?.user.id, () => persist(part),
          () => setGraph(withoutRows(new Set(partIds)))).saved.then((ok) => ok ? [] : partIds);
      });
      setGraph((current) => ({ ...current, rows: made.reduce((rows, { shown }) => withRowPlaced(rows, shown), current.rows).map((candidate) => {
        if (!parentId || !subitemPair || candidate.id !== parentId) return candidate;
        const held = candidate.values[subitemPair.childrenPropertyId]?.value;
        const children = Array.isArray(held) ? held.filter((id) => !ids.includes(id)) : [];
        return { ...candidate, values: { ...candidate.values, [subitemPair.childrenPropertyId]: { type: "relation", value: [...children, ...ids] } } };
      }) }));
      setMessage(i18next.t("databaseView:status.saved"));
      return Promise.all(saves).then((refused) => refused.flat());
    } };
  };

  return {
    publishCreatedRow,
    fillCreatedRow: (rowId, fill) => setGraph((current) => {
      const at = rowPlace(current.rows, rowId);
      return at < 0 ? current : { ...current, rows: replaceItems(current.rows, new Map([[at, fill(current.rows[at])]])) };
    }),
    makeRows,
    async createRow(source, parentId, afterRowId, isCurrent, seedValues = {}, beforeRowId, subitemPair, _atOnce = false, opensPage = false, alongside) {
      const title = graph.properties.find((property) => property.dataSourceId === source.id && property.type === "title");
      if (!title) return null;
      const siblings = graph.rows.filter((row) => row.dataSourceId === source.id && row.subitemParentId === parentId);
      const beforeIndex = beforeRowId ? siblings.findIndex((row) => row.id === beforeRowId) : -1;
      const afterIndex = beforeIndex >= 0 ? beforeIndex - 1 : afterRowId ? siblings.findIndex((row) => row.id === afterRowId) : -1;
      const beforePosition = afterIndex >= 0 ? siblings[afterIndex]?.position : beforeIndex >= 0 ? undefined : siblings.at(-1)?.position;
      const afterPosition = afterIndex >= 0 || beforeIndex >= 0 ? siblings[afterIndex + 1]?.position : undefined;
      const values = Object.fromEntries(Object.entries(seedValues).flatMap(([propertyId, value]) => {
        const property = graph.properties.find((candidate) => candidate.dataSourceId === source.id && candidate.id === propertyId);
        return property ? [[property.id, { type: property.type, value }]] : [];
      }));
      const start = newRowStart(source, title.id, graph.properties);
      const given = { [title.id]: { type: "title", value: "" }, ...start?.values, ...values } as GraphRow["values"];
      const row: GraphRow = {
        id: newId(),
        dataSourceId: source.id,
        subitemParentId: parentId,
        position: graphPositionBetween(beforePosition, afterPosition),
        values: given,
      };
      // A row comes at once, its title typed where it shows or
      // its page open: it is made on this device first and goes out behind
      // (rowMadeHere.ts), so what is typed next goes in however long the
      // server takes (2026-11-05: on a network that stopped a row waited six
      // seconds, and a title typed meanwhile went when the person pressed
      // elsewhere; 2026-11-12: "새로 만들기"'s page never opened, and the
      // body typed in it was lost). One the server refuses goes again, and
      // the page says so and is read again.
      const { saved, pageReady } = makeRowHere(row, session?.user.id, () => persist([{ kind: "upsertRow", row }]),
        () => setGraph((current) => ({ ...current, rows: current.rows.filter((candidate) => candidate.id !== row.id) })));
      // A row made where it shows is a step of the page's ⌘Z (recordRowMade); one whose page
      // opens as it is made ("새로 만들기") is not (⌘Z after closing that page
      // keeps the row, and takes a row typed in under the table away).
      // A sub-item is made naming its parent, which its page shows it with: told without, ⌘Z took the name for someone else's change and left the row.
      const nested: GraphRow["values"] = parentId && subitemPair ? { [subitemPair.parentPropertyId]: { type: "relation", value: [parentId] } } : {};
      // One its database's reader makes is none: taking it back is a change of the database.
      const theirs = madeByReader(graph, source.id);
      if (!opensPage && !theirs.editableForMe) recordRowMade(recordRows, { ...row, values: { ...row.values, ...nested } }, saved);
      // A page opening next opens from what is kept here.
      if (opensPage) await pageReady;
      if (!isCurrent()) return null;
      // An empty page, under its parent in the sub-item relations, which name it in theirs too.
      const shown: GraphRow = { ...row, ...theirs, hasContent: false, ...start?.look };
      if (parentId && subitemPair) {
        shown.values = { ...row.values, ...nested };
        setGraph((current) => ({ ...current, rows: current.rows.map((candidate) => {
          if (candidate.id !== parentId) return candidate;
          const held = candidate.values[subitemPair.childrenPropertyId]?.value;
          const children = Array.isArray(held) ? held.filter((id) => id !== row.id) : [];
          return { ...candidate, values: { ...candidate.values, [subitemPair.childrenPropertyId]: { type: "relation", value: [...children, row.id] } } };
        }) }));
      }
      const published = publishCreatedRow(shown, isCurrent);
      // What else the press changes with the row — its place in a view keeping
      // its own order, the rows a view shows, its title's focus — is drawn
      // with it: set later, it drew the page's database a second time inside
      // the press (2026-11-14: +8 ms a list, +14 ms a table, CPU ×1).
      if (published) alongside?.(published);
      return published;
    },
    rowsTrashed: recordRows ? (rowIds, drawn, letGo) => {
      keepRowsAsTrashed(drawn ?? []);
      return recordRows({ key: `rows/trashed/${newId()}`, kind: "trashed", rowIds: [...rowIds], ...(drawn?.length ? { drawn } : {}), ...(letGo ? { letGo } : {}) });
    } : undefined,
    stepRows,
    // The rows leave the table at the press (a
    // press answers on the next frame — they stayed until the server had
    // deleted them); refused, they are back where they were drawn.
    async deleteRows(rowIds, isCurrent) {
      const ids = descendantIds(graph.rows, rowIds);
      if (!ids.size) return;
      const drawn = graph.rows.filter(({ id }) => ids.has(id));
      setGraph(withoutRows(ids));
      let deleted = false;
      try {
        deleted = await persist([...ids].map((id) => ({ kind: "deleteRow", rowDeletion: { id } })));
      } finally {
        if (!deleted && isCurrent()) setGraph(withRowsAsDrawn(drawn));
      }
      if (deleted && isCurrent()) setMessage(i18next.t("databaseView:status.deleted"));
    },
    // A row "+ 새 페이지" made, left with Escape before anything was written in its title, goes at
    // once and leaves no page (freshRows.ts); refused, it is back.
    // Its step is the page's from the press, so a ⌘Z pressed before the server has taken it away finds it, its
    // writes going after the removal's; refused, the step goes.
    async discardRow(rowId) {
      const drawn = graph.rows.filter(({ id }) => id === rowId);
      if (!drawn.length) return;
      setGraph(withoutRows(new Set([rowId])));
      const drop = recordRows?.({ key: `rows/discarded/${rowId}`, kind: "discarded", rowIds: [rowId], drawn });
      if (!await persist([{ kind: "deleteRow", rowDeletion: { id: rowId } }])) { setGraph(withRowsAsDrawn(drawn)); drop?.(); }
    },
    ...createTableRowCopies({ graph, pageId, persist, rereadGraph, session, setGraph, setMessage, recordRows }),
    ...createTableRowsPasted({ graph, pageId, persist, rereadGraph, session, setGraph, setMessage, recordRows, workspaceId }),
  };
}

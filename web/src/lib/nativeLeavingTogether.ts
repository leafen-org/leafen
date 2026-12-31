import { graphWireBounds, type GraphOperation } from "@/contentGraph";
import type { GraphMutationTurn } from "@/contentGraphWire.generated";
import { databaseRowPageBounds } from "@/databaseRowPageWire.generated";
import { newId } from "@/lib/ids";
import { keptChangeCalls, rowsOfKeptCall } from "./keptChangeCalls";
import type { NativePageMetadataChange } from "./nativePageMetadata";
import type { PageStateMade } from "./pageStateMade";
import type { NativeGraphMutation, NativeMetadataMutation, NativeRowValues } from "./nativePageLaneEntries";

// As a page goes, a page's changes made here and not yet answered — one on
// its way, the next waiting in the lane for that one's answer, or one made
// as the page goes — have no time to go one after another: the one waiting
// stayed on the device until Leafen was opened again there, and the server
// held the change before it meanwhile (2026-11-27: a letter typed in a
// table's title cell, a text cell or a row page's title and taken back with
// ⌘Z, the tab closed at once on a server answering in 400 ms; the letter
// stood until the page was opened again in that browser, and for good after
// a private window closed). Sent apart as the page goes, two requests reach
// the server in either order. So they go in one request, in the order the
// page made them, whichever route each goes by alone; each stays kept as
// it was and goes again in its turn after the next opening, where the server
// answers the one it took already as taken: the page ends as it was left.

type Together = { change: NativeGraphMutation; members: string[] };

// What a change holds besides these makes it go by itself.
const CONTENT = new Set(["mutationId", "operations", "pageId", "words", "typing", "wordsBack", "rowTemplates"]);
const ROW_VALUES = new Set(["mutationId", "operations", "pageId", "rowValues"]);
// Operations that go behind no change not in their request (goingInTurn).
const NOT_BESIDE = new Set<string>(["deleteBlock", "deleteDataSource", "deleteProperty", "deleteRow", "restoreDateCommand"]);

const only = (change: NativeGraphMutation, fields: Set<string>) => Object.entries(change).every(([key, value]) => fields.has(key) || value === undefined);

type RowValuesInput = NonNullable<NativeRowValues["input"]>;

/** A row's values written by its page's route alone (rowValuesKept.ts), as that route takes them; null for any other change. */
function rowValuesOf(change: NativeGraphMutation): { rowId: string; input: RowValuesInput } | null {
  const row = change.rowValues, input = row?.input;
  return only(change, ROW_VALUES) && change.operations.length === 0 && row && input && !row.taskStatus && !row.presentation
    && !input.restoreDateCommand && !input.redo && !input.inTurn ? { rowId: row.rowId, input } : null;
}

/** A change as the content route takes it in its turn, one only a route of its own takes by that route's requests; null for one read first. */
function turnOf(change: NativeGraphMutation): GraphMutationTurn | null {
  const { mutationId, words, typing, rowTemplates } = change, operations = change.operations as GraphOperation[];
  const row = rowValuesOf(change);
  if (row) {
    const { values, expected, options } = row.input;
    return { mutationId, operations: [], rowValues: { rowId: row.rowId, values, ...(expected ? { expected } : {}),
      ...(options ? { options } : {}) } as NonNullable<GraphMutationTurn["rowValues"]> };
  }
  const calls = keptChangeCalls(change);
  if (calls) return calls.length <= graphWireBounds.routeCallsInTurn ? { mutationId, operations: [], byRoute: calls } : null;
  if (!only(change, CONTENT) || !Array.isArray(operations) || operations.length === 0) return null;
  return { mutationId, operations, ...(words ? { words } : {}), ...(typing ? { typing } : {}), ...(rowTemplates?.length ? { rowTemplates } : {}) };
}

// Whether a change may reach the server ahead of `older`, which goes by a
// request of its own (a row's move, a database start) or waits for one. What
// `older` makes, the one behind it finds missing, and waits, kept. But a
// deletion, a row's trash among them, would take less than it names, what
// `older` then makes or moves coming back; a row's copy or move would leave
// what `older` does to it behind; and what `older` writes in the same row
// would land over the one written after it.
function mayOvertake(older: NativeGraphMutation, change: NativeGraphMutation) {
  const operations = change.operations as GraphOperation[], rows = new Set(rowsOfKeptCall(older));
  if (change.rowTrash || change.rowCopy || change.rowMove || change.rowValues?.input?.restoreDateCommand) return false;
  if (operations.some(({ kind }) => NOT_BESIDE.has(kind))) return false;
  return !(change.rowValues && rows.has(change.rowValues.rowId)) && !operations.some((operation) => operation.kind === "upsertRow" && rows.has(operation.row.id));
}

// The page's oldest change may be on its way by itself already: every route
// answers the one it took as taken but a row's move, which finds the row gone
// where it went and would stop those behind it. Behind another, none went yet.
const goesByItself = (oldest: NativeGraphMutation) => oldest.rowMove !== undefined || turnOf(oldest) === null;
// Its own sending reads the row first, which a page going has no time for: it goes in its turn, alone too.
const readsFirst = (change: NativeGraphMutation) => change.rowCopy !== undefined || change.rowValues?.presentation !== undefined;

// The changes go as one request of the content route that names each, in the
// order made, under its own ID, with the text written with it (`inTurn`):
// the server takes them one after another, each once, the one on its way too
// — taken first by itself or here, it is answered as taken the second time —
// so a block's deletion goes in its turn with the rest (2026-11-30: kept
// back, a new line's link picker closed by Escape as the tab closed left the
// line on the server until the page was opened again in that browser; sent
// before in a change made of them all under a new ID, the deletion was taken,
// and refused after the reload, the block gone, when it went again in its
// turn). A row's values, which go alone by its page's route, take their turn
// among them, each over the values the server held as it was made
// (`expected`): apart, a letter typed in a table's cell and the value ⌘Z
// takes it back to, one by each route, reached the server in either order,
// and the letter stood over the value (2026-12-15). What only a route of its
// own takes goes by that route's requests in its turn (keptChangeCalls.ts):
// gone by itself, a row's trash went and the ⌘Z behind it stayed on the
// device, the row in the trash until the page was opened again in that
// browser. Behind an oldest change that can't go so (`behind`), they go
// beside it, which may land after them: none that mayn't goes, and waits,
// kept, for its turn after the next opening. One alone goes as itself, by its
// own route under its own ID, which the server takes once however often it is
// sent, but one whose own route reads the row first.
function goingInTurn(chain: readonly NativeGraphMutation[], least: number, behind?: NativeGraphMutation): Together | null {
  const turns: GraphMutationTurn[] = [];
  for (const change of chain) {
    const turn = turnOf(change);
    if (!turn || (behind && !mayOvertake(behind, change)) || turns.length === graphWireBounds.mutationsInTurn) break;
    turns.push(turn);
  }
  if (turns.length < least) return null;
  const members = turns.map(({ mutationId }) => mutationId), [first] = chain;
  if (turns.length === 1 && !readsFirst(first)) return { change: first, members };
  return { change: { mutationId: newId(), operations: [], pageId: first.pageId, ...(ofOneRow(chain.slice(0, turns.length)) ?? { inTurn: turns }) }, members };
}

// A row's values alone go as one request of its page's route, whose writes
// take turns so too (2026-11-30: sent as one write made of them all under a
// new ID, each went again in its turn after the next opening and was refused
// for the value it was written over, which a later one had changed): someone
// the row alone is shared with writes it there.
function ofOneRow(chain: readonly NativeGraphMutation[]): Pick<NativeGraphMutation, "rowValues"> | null {
  const rowId = chain[0].rowValues?.rowId, inTurn: NonNullable<RowValuesInput["inTurn"]> = [];
  for (const change of chain) {
    const row = rowValuesOf(change);
    if (!rowId || row?.rowId !== rowId || inTurn.length === databaseRowPageBounds.valuesInTurn) return null;
    const { values, expected, options } = row.input;
    inTurn.push({ mutationId: change.mutationId, values, ...(expected ? { expected } : {}), ...(options ? { options } : {}) });
  }
  return rowId ? { rowValues: { rowId, input: { values: {}, inTurn } } } : null;
}

/**
 * What of a page's changes not yet answered here, oldest first, goes in one
 * request as the page goes, and which of them it holds; null when none can.
 * The oldest may be on its way: it goes with those behind it when it can, or
 * else by itself (nativePageMutationLeaving.ts) and they beside it, when
 * they may. None goes ahead of an older one of the same place.
 * One alone goes as itself would, a content change under its own ID: it may
 * not have gone yet, its turn in the lane still to come (2026-11-27: a ⌘Z's
 * change waited between two steps of the lane as the page went, on a
 * NAS-like server), and sent twice it is taken once.
 */
export function changesGoingTogether(chain: readonly NativeGraphMutation[]): Together | null {
  if (chain.length === 0) return null;
  const [oldest] = chain;
  if (goesByItself(oldest)) return goingInTurn(chain.slice(1), 1, oldest);
  return goingInTurn(chain, chain.length === 1 || readsFirst(oldest) ? 1 : 2);
}

/**
 * A page's settings changes not yet answered here, oldest first, as one
 * change as the page goes: on the page the oldest was made on, each one's
 * fields over the ones before it — a title with the marks it was written
 * with — naming them all (`after`), and with a new ID. Sent apart, the one
 * behind was refused for its base cursor once the one ahead of it landed
 * (2026-11-27: a page title's letter on its way and its ⌘Z made as the tab
 * closed; the letter stood until Leafen was opened again). It carries them
 * (`carriesAfter`): the server takes it past that cursor when the page's last
 * change is one of them, and them with it (page_metadata_after_own.go); each
 * stays kept as it was, answered as taken after the next opening. Each part of the page's state goes as its last press
 * (pageStateMade.ts). Null for one alone, which goes as itself,
 * and for a wiki's page, whose changes the wiki's route holds to the title
 * each was typed on (sendKeptPageMetadata).
 */
export function settingsGoingTogether(chain: readonly NativeMetadataMutation[]): NativeMetadataMutation | null {
  if (chain.length < 2 || chain.some(({ baseline }) => baseline.wikiDataSourceId)) return null;
  let change: NativePageMetadataChange = {}, made: PageStateMade = {};
  for (const member of chain) {
    made = { ...made, ...member.made };
    // A title written again takes its own marks (none for plain words).
    const { titleSpans: _spans, ...words } = change;
    change = { ...(member.change.title === undefined ? change : words), ...member.change };
  }
  // A place taken only to keep an order shown stays so only when each one was.
  const { keepLastEdit: _kept, ...joined } = change;
  return { baseline: chain[0].baseline, change: chain.every((member) => member.change.keepLastEdit) ? change : joined, mutationId: newId(),
    pageId: chain[0].pageId, after: chain.map(({ mutationId }) => mutationId), carriesAfter: true, ...(Object.keys(made).length ? { made } : {}) };
}

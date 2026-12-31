import { startTransition, useEffect, useMemo, useState } from "react";
import { compareGraphOrder, type ContentGraph, type GraphOperation, type GraphRow, type GraphView } from "@/contentGraph";
import type { DatabaseRowPagePresentationInput, DatabaseRowPageValue } from "@/databaseRowPageWire.generated";
import { createDatabaseToolbarTemplateRow, readDatabaseToolbarConfig } from "@/databaseToolbarConfigApi";
import { placeCaret } from "@/components/editor/focus";
import { rowOrderWithNew, rowsInViewOrder } from "@/components/database/viewRowOrder";
import { heldKeptInPlace } from "@/lib/heldInPlace";
import { collectAuthenticatedContentGraph, collectContentGraphToFirstRow } from "@/lib/authenticatedContentGraph";
import type { PagePresentationChange } from "@/components/page/pagePresentation";
import { sendContentGraphChange } from "@/lib/contentGraphSend";
import { newId } from "@/lib/ids";
import { graphPositionBetween } from "@/lib/nativeBoardProductAdapter";
import { newRowStart } from "@/lib/newRowStart";
import { makeRowHere, rowPageMadeHere, tellRowMadeHere } from "@/lib/rowMadeHere";
import { rowPlaceAsWritten } from "@/lib/rowPlaceKept";
import { rowValueOf, sendRowPresentation, sendRowValues } from "@/lib/rowValuesKept";
import {
  fillRowFromTemplateAhead, heldRowTemplate, madeFromTemplate, readRowTemplateAhead, rowTemplateToMakeFrom, rowTemplateValues, rowWithTemplateIcon,
} from "@/lib/rowTemplateHere";
import { isNewSprintName } from "@/lib/sprintRows";
import type { TextSpan } from "@/lib/types";
import { sameTitle, type TitleValue } from "@/lib/titleMerge";
import { graphTakesNewRows, madeByReader } from "@/lib/databaseEditableAlone";
import type { Session } from "@/types";
import type { SidebarLayoutShortcut, SidebarLayoutView } from "@/workspaceMembershipWire.generated";

// The pages holding the databases the sidebar's shortcuts add to, as last
// read here as far as each database's first row (collectContentGraphToFirstRow),
// so a shortcut's "새 페이지" makes its row on this device at the press
// (useSidebarShortcutAhead); and the first place each database's new rows
// took here, so one made before the page is read again still goes first,
// not level with the last one.
const heldGraphs = new Map<string, { graph: ContentGraph; canEdit: boolean }>();
const madeFirst = new Map<string, string>();
// The orders being written down over all of a view's rows (writeShownOrder).
const orderWrites = new Map<string, Promise<unknown>>();
const heldKey = (session: Pick<Session, "user">, id: string) => `${session.user.id}\u0000${id}`;
const aheadKey = (session: Pick<Session, "user">, pageId: string, dataSourceId: string) => heldKey(session, `${pageId}\u0000${dataSourceId}`);

/** The view a section shows or a shortcut adds to: the one it names, else its database's first. */
export function sidebarTargetView(view: SidebarLayoutView, graph: ContentGraph): GraphView | undefined {
  const same = graph.views.filter((candidate) => candidate.dataSourceId === view.dataSourceId);
  return same.find((candidate) => candidate.id === view.viewId)
    ?? [...same].sort((left, right) => (left.position < right.position ? -1 : left.position > right.position ? 1 : 0))[0];
}

/** Where a view's New places a row in the order it keeps of its own, if it keeps one and isn't sorted. */
function newRowPlace(view: GraphView): "first" | "last" | null {
  const sorted = Array.isArray(view.config.sorts) && view.config.sorts.length > 0;
  if (sorted || !Array.isArray(view.config.rowOrder)) return null;
  return view.type === "board" ? "last" : view.type === "table" || view.type === "list" || view.type === "gallery" ? "first" : null;
}

/**
 * The view with rows made from the sidebar placed in its own order where its
 * New places a row (viewRowOrder.ts): a table's, list's or gallery's first, a
 * board's last; null for a view that keeps the database's one order or is
 * sorted. Left out of its order, a row a section's "+" made showed after the
 * rows the view had placed — second, behind one made in its table.
 */
export function viewWithRowsPlaced(target: GraphView, rows: readonly GraphRow[], madeIds: readonly string[]): GraphView | null {
  const place = newRowPlace(target);
  if (!place) return null;
  const own = rows.filter((row) => row.dataSourceId === target.dataSourceId && !row.subitemParentId);
  let config: Record<string, unknown> = target.config;
  for (const rowId of madeIds) {
    const rowOrder = rowOrderWithNew(config, rowId, place, rowsInViewOrder(own, config).map(({ id }) => id));
    if (!rowOrder) return null;
    config = { ...config, rowOrder };
  }
  return { ...target, config };
}

/** The page holding a shortcut's database as last read here, or none. */
export function heldSidebarGraph(session: Session, pageId: string, dataSourceId: string) {
  return heldGraphs.get(aheadKey(session, pageId, dataSourceId));
}

/**
 * Writes down the order a view shows with a new row first, as the view's own
 * New does (viewRowOrder.ts rowOrderWithNew), from all its rows read now,
 * behind the press: a shortcut's row is placed first over the order read
 * ahead, which holds no rows to write down, and rows made after it would
 * show before the ones the view had not placed. One at a time for a view, so
 * each reads what the one before wrote. With the server out of reach it is
 * left at that: the row is already first.
 */
function writeShownOrder(session: Session, pageId: string, viewId: string, rowId: string) {
  const key = heldKey(session, viewId);
  const next = (orderWrites.get(key) ?? Promise.resolve()).then(async () => {
    const graph = (await collectAuthenticatedContentGraph(session, pageId, null))?.graph;
    const view = graph?.views.find((candidate) => candidate.id === viewId);
    const placed = graph && view ? viewWithRowsPlaced(view, graph.rows, [rowId]) : null;
    if (placed) await sendContentGraphChange(session, pageId, [{ kind: "upsertView", view: placed }]);
  }).catch(() => undefined);
  orderWrites.set(key, next);
}

/**
 * The row a sidebar view section's "새 페이지" makes, first among its
 * database's rows, from the section's template when it names one still there.
 * Returns its id, which is its page's, the values it was made with, and
 * whether it waits here for a server out of reach (kept), to be sent once
 * the server can be reached. ⌘Z doesn't take it back.
 *
 * Given where it is shown (`here`), it is made on this device first, as a
 * database's own new rows are (rowMadeHere.ts): `shown` hears it at once,
 * its page opens from copies made here, and it goes to the server behind,
 * kept in the outbox while the server is out of reach; `saved` says when the
 * server has it (a press answers on the next
 * frame). One from a template comes with the template's title, values, icon
 * and body as read ahead here (useSidebarViewTemplateAhead,
 * rowTemplateHere.ts), and the server fills what it leaves empty as it makes
 * the row — the body too when it wasn't copied here. Without `here` a
 * template's row is made by the server first. A `graph` whose rows go only
 * as far as the database's first (`toFirstRow`) places it all the same.
 */
export async function createSidebarViewRow(
  session: Session, view: SidebarLayoutView, graph: ContentGraph,
  here?: { workspaceId: string; shown: (row: GraphRow, saved: Promise<boolean>) => void },
  toFirstRow = false,
): Promise<{ rowId: string; values: GraphRow["values"]; kept: boolean }> {
  const first = graph.rows
    .filter((row) => row.dataSourceId === view.dataSourceId && !row.subitemParentId)
    .sort(compareGraphOrder)[0]?.position;
  const madeHere = madeFirst.get(heldKey(session, view.dataSourceId));
  const position = graphPositionBetween(undefined, madeHere && (!first || madeHere < first) ? madeHere : first);
  madeFirst.set(heldKey(session, view.dataSourceId), position);
  if (view.templateId && !here) {
    const config = await readDatabaseToolbarConfig(session, view.pageId, view.dataSourceId).catch(() => null);
    const template = config?.templates.find((candidate) => candidate.id === view.templateId && !candidate.deleted);
    if (template) {
      const created = await createDatabaseToolbarTemplateRow(session, view.pageId, view.dataSourceId, {
        requestId: newId(),
        templateId: template.id,
        expectedTemplateRevision: template.templateAuthorityRevision,
        position,
        timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone,
      });
      return { rowId: created.rowId, values: {}, kept: false };
    }
  }
  const title = graph.properties.find((property) => property.dataSourceId === view.dataSourceId && property.type === "title");
  // The view's template as held here; one deleted since gives nothing.
  const held = view.templateId ? heldRowTemplate(session, view.templateId) : undefined;
  const template = held && !held.deleted ? held : undefined;
  const templateValues = Object.entries(template ? rowTemplateValues(session, template, graph.properties, view.dataSourceId) : {})
    .flatMap(([id, value]) => {
      const property = graph.properties.find((candidate) => candidate.id === id);
      return property ? [[id, { type: property.type, value }] as const] : [];
    });
  const target = sidebarTargetView(view, graph);
  const row: GraphRow = {
    id: newId(),
    dataSourceId: view.dataSourceId,
    subitemParentId: null,
    position,
    values: {
      ...title ? newRowStart(graph.dataSources.find(({ id }) => id === view.dataSourceId), title.id, graph.properties)?.values
        ?? { [title.id]: { type: "title" as const, value: "" } } : {},
      ...Object.fromEntries(templateValues),
    },
  };
  // The view it is added to places it as its New would, sent right behind the row, kept with it while the
  // server is out of reach. Over a graph without its rows, one that writes down the order it shows takes it
  // first over that order, the rest following, once the server has the row.
  const unread = toFirstRow && target !== undefined && newRowPlace(target) === "first";
  // The order is its editors' to write: one its database's reader makes is theirs alone to edit.
  const theirs = madeByReader(graph, view.dataSourceId);
  const placed = target && !theirs.editableForMe ? viewWithRowsPlaced(target, unread ? [] : graph.rows, [row.id]) : null;
  // A shortcut's database as read ahead holds it too, so its next press places the next row before it.
  const key = aheadKey(session, view.pageId, view.dataSourceId);
  const ahead = heldGraphs.get(key);
  if (ahead?.graph === graph) {
    heldGraphs.set(key, { ...ahead, graph: { ...graph, rows: [...graph.rows, row],
      views: placed ? graph.views.map((candidate) => candidate.id === placed.id ? placed : candidate) : graph.views } });
  }
  const place = () => placed ? sendContentGraphChange(session, view.pageId, [{ kind: "upsertView", view: placed }])
    .then(() => { if (unread) writeShownOrder(session, view.pageId, placed.id, row.id); }, () => undefined) : undefined;
  if (here) {
    // Its making names the view's template, which the server fills it from as
    // it makes it: its icon, the values it couldn't give here, its body when
    // not copied here (rowTemplateToMakeFrom).
    const templateId = held?.deleted ? undefined : view.templateId;
    const making = templateId ? rowTemplateToMakeFrom(session, templateId) : null;
    const { saved, pageReady } = makeRowHere(row, session.user.id,
      () => sendContentGraphChange(session, view.pageId, [{ kind: "upsertRow", row }]).then(() => true), () => {}, making?.template);
    // Placed at once, not once the server has the row: the section read again
    // as it was kept found the row and not its place, and showed it last until
    // the server was reached.
    void place();
    const made = making ? madeFromTemplate(session, row.id, making) : null;
    const shown = { ...rowWithTemplateIcon(row, template), ...theirs };
    const sourcePageId = graph.dataSources.find(({ id }) => id === view.dataSourceId)?.pageId ?? view.pageId;
    rowPageMadeHere(session, shown, graph.properties, sourcePageId, here.workspaceId, graph);
    // The page holding the database, open, shows it too, drawn behind the
    // press's frame (startTransition): drawn in it, its table held the press
    // 190 ms (2026-11-13, NAS condition).
    // With the view's order that places it, so it stands there at once, as it will once sent.
    startTransition(() => tellRowMadeHere(view.pageId, shown, placed));
    // Shown made now by its maker, so a view ordered newest first places it first, as the server will.
    here.shown({ ...shown, createdAt: new Date().toISOString(), createdBy: session.user.id }, saved);
    // Its page offers no templates while the server copies the template's body.
    if (templateId && made && !made.copied) fillRowFromTemplateAhead(session, row.id, templateId, made.filled.then(() => undefined));
    await Promise.all([pageReady, made?.shown]);
    return { rowId: row.id, values: row.values, kept: false };
  }
  const sent = await sendContentGraphChange(session, view.pageId, [{ kind: "upsertRow", row }]);
  void place();
  return { rowId: row.id, values: row.values, kept: sent === "kept" };
}

/**
 * Reads a view section's template ahead while the section shows to one who
 * may add to it, and again as the tab comes back, so its "새 페이지" makes
 * the row with the template's title, values, icon and body at the press
 * (createSidebarViewRow).
 */
export function useSidebarViewTemplateAhead(session: Session, view: SidebarLayoutView, editable: boolean) {
  const { pageId, dataSourceId, templateId } = view;
  useEffect(() => {
    if (!editable || !templateId) return;
    let live = true;
    const read = () => void readDatabaseToolbarConfig(session, pageId, dataSourceId).then((config) => {
      const template = config.templates.find(({ id }) => id === templateId);
      if (live && template) readRowTemplateAhead(session, template.id, template);
    }, () => undefined);
    read();
    const again = () => { if (document.visibilityState === "visible") read(); };
    document.addEventListener("visibilitychange", again);
    return () => {
      live = false;
      document.removeEventListener("visibilitychange", again);
    };
  }, [session, pageId, dataSourceId, templateId, editable]);
}

/**
 * Reads ahead the page holding a shortcut's database while the shortcut
 * shows, and again as the tab comes back, with its template, so its "새
 * 페이지" makes the row here at the press, as a view section's does
 * (openSidebarShortcut).
 */
export function useSidebarShortcutAhead(session: Session, shortcut: SidebarLayoutShortcut) {
  const view = useMemo(() => sidebarShortcutView(shortcut), [shortcut]);
  const [editable, setEditable] = useState(false);
  const { pageId, dataSourceId } = view;
  useEffect(() => {
    let live = true;
    const read = () => void collectContentGraphToFirstRow(session, pageId, dataSourceId, () => live).then((found) => {
      if (!live || !found) return;
      const adds = graphTakesNewRows(found, dataSourceId);
      heldGraphs.set(aheadKey(session, pageId, dataSourceId), { graph: found.graph, canEdit: adds });
      setEditable(adds);
    }, () => undefined);
    read();
    const again = () => { if (document.visibilityState === "visible") read(); };
    document.addEventListener("visibilitychange", again);
    return () => {
      live = false;
      document.removeEventListener("visibilitychange", again);
    };
  }, [session, pageId, dataSourceId]);
  useSidebarViewTemplateAhead(session, view, editable);
}

/** A shortcut's read ahead, drawing nothing. */
export function SidebarShortcutAhead({ session, shortcut }: { session: Session; shortcut: SidebarLayoutShortcut }) {
  useSidebarShortcutAhead(session, shortcut);
  return null;
}

/**
 * Puts the cursor in a new row's title once its page opens, after the page takes the keys itself.
 */
export function focusNewRowTitle(rowId: string, tries = 40) {
  const title = document.querySelector<HTMLElement>(
    `[data-standalone-row="${CSS.escape(rowId)}"] [data-row-page-title], [data-row-peek-panel] [data-row-page-title]`,
  );
  if (title) {
    window.requestAnimationFrame(() => window.requestAnimationFrame(() => {
      // What is being typed for it in its place gives it the caret as that rests (heldInPlace.ts).
      if (heldKeptInPlace()) return;
      if (!isNewSprintName(title.textContent) || !placeCaret(title, "select")) title.focus();
    }));
    return;
  }
  if (tries > 0) window.setTimeout(() => focusNewRowTitle(rowId, tries - 1), 50);
}

/** A database's new-page shortcut read as the view its page is added to. */
export function sidebarShortcutView(shortcut: SidebarLayoutShortcut): SidebarLayoutView {
  return {
    key: shortcut.key, pageId: shortcut.pageId, dataSourceId: shortcut.dataSourceId ?? "", viewId: shortcut.viewId ?? "",
    name: shortcut.name, showIcons: false, templateId: shortcut.templateId,
  };
}

/** A view section's row's name, as its title holds it. */
export function sidebarViewRowName(view: SidebarLayoutView, graph: ContentGraph, rowId: string): SidebarViewRowName | null {
  const row = graph.rows.find((candidate) => candidate.id === rowId);
  const property = graph.properties.find((candidate) => candidate.dataSourceId === view.dataSourceId && candidate.type === "title");
  if (!row || !property) return null;
  const value = row.values[property.id];
  const title = String(value?.value ?? "");
  const spans = value?.spans as TextSpan[] | undefined;
  return spans?.length && spans.map((span) => span.text).join("") === title ? { title, spans } : { title };
}

/** A row's name, with its spans while it has any. */
export type SidebarViewRowName = { title: string; spans?: TextSpan[] };

/** Whether two names are one, however their spans are shaped (sameTitle). */
export function sameSidebarViewRowName(a: SidebarViewRowName, b: SidebarViewRowName) {
  return sameTitle(a, b);
}

/**
 * Renames a view section's row, as a sidebar page's "이름 바꾸기" does: the
 * row's title alone is written over the one it was typed on (`typedOn`),
 * another's words saved since staying, with the spans its rename box kept —
 * its mentions — or as plain words when the box opened with none; a name it
 * already has only as a step of ⌘Z (`again`). Answers the name written, or
 * null when nothing was.
 */
export async function renameSidebarViewRow(
  session: Session, view: SidebarLayoutView, graph: ContentGraph, rowId: string, name: SidebarViewRowName, again = false, typedOn?: TitleValue,
): Promise<SidebarViewRowName | null> {
  const change = sidebarViewRowNameChange(view, graph, rowId, name);
  if (!change) return null;
  const now = sidebarViewRowName(view, graph, rowId);
  if (!again && now && (sameSidebarViewRowName(change.written, now) || !name.spans && change.written.title === now.title)) return null;
  await sendRowValues(session, rowId, { values: change.values, ...(typedOn ? { expected: { [change.propertyId]: rowValueOf("title", typedOn) } } : {}) }, view.pageId);
  return change.written;
}

/**
 * The change renaming a view section's row writes — its title alone, on
 * one line — and the name it gives, which its rename shows at once
 * (lib/renameShownAtPress.ts); none for a row or title the graph lacks.
 */
export function sidebarViewRowNameChange(view: SidebarLayoutView, graph: ContentGraph, rowId: string, name: SidebarViewRowName) {
  const row = graph.rows.find((candidate) => candidate.id === rowId);
  const property = graph.properties.find((candidate) => candidate.dataSourceId === view.dataSourceId && candidate.type === "title");
  if (!row || !property) return null;
  const value = name.title.replace(/\s*\n+\s*/gu, " ");
  const spans = name.spans && name.spans.map((span) => span.text).join("") === value ? name.spans : undefined;
  const written: SidebarViewRowName = spans ? { title: value, spans } : { title: value };
  // Written as the row it read, where it stands (rowPlaceKept.ts): one deleted for good elsewhere since isn't made again by its name.
  const values: Record<string, DatabaseRowPageValue> = { [property.id]: { type: "title", value, ...(name.spans ? { spans: (spans ?? []) as DatabaseRowPageValue["spans"] } : {}) } };
  const operation: GraphOperation = { kind: "upsertRow", row: rowPlaceAsWritten(graph, { ...row, values: values as GraphRow["values"] }) };
  return { operation, propertyId: property.id, values, written };
}

/**
 * Gives a sidebar view row the icon its rename popover picked, as its page's
 * header does: any page icon, kept in the outbox behind the row's other
 * changes on `pageId`, the page holding its database (rowValuesKept.ts).
 */
export async function changeSidebarViewRowIcon(session: Session, rowId: string, change: PagePresentationChange, pageId?: string | null): Promise<boolean> {
  if (change.iconType === undefined) return false;
  await sendRowPresentation(session, rowId, { icon: change.icon ?? "", iconType: change.iconType as DatabaseRowPagePresentationInput["iconType"] }, pageId);
  return true;
}

import type { Dispatch, SetStateAction } from "react";
import type { GraphRow } from "@/contentGraph";
import { movePageIntoDatabase } from "@/databaseRowPageApi";
import { databaseRowPageErrorCodes, type DatabaseRowPageMoveDroppedProperty } from "@/databaseRowPageWire.generated";
import { afterNextPaint } from "@/lib/afterPress";
import type { DatabaseRowMoveDestination, DatabaseRowPageService } from "@/lib/databaseRowPageService";
import { errorField } from "@/lib/errorField";
import { newId } from "@/lib/ids";
import { holdPageThroughMove } from "@/lib/pageBecomingRow";
import type { PageGraphStore } from "@/lib/pageGraphStore";
import { holdRowsMoved, rowsMovedShown } from "@/lib/rowsMovedAtPress";
import { holdRowsGone, rowsDrawn, rowsHolderPage } from "@/lib/rowsShownAtPress";
import { chooseAsAtUndo, chooseStepRows, keepChoiceForRedo } from "@/lib/stepRowChoice";
import type { Bootstrap, Page, Session } from "@/types";
import { askRowMove } from "./rowMoveQuestion";

/** Asks whether the rows go though these values go for good; rowMoveLosses says which of them do. */
export type AskRowMove = (dropped: readonly DatabaseRowPageMoveDroppedProperty[]) => Promise<boolean>;

/** What came of a move of rows' pages: how many went — none where the person kept them — and why others were refused. */
export type RowPagesMoved = { count: number; refused?: unknown };

/** A move refused as the place can't hold a value, its own refusal or the one an outbox's change was given (keptChangeWent.ts). */
function dropsValues(error: unknown) {
  const code = errorField(error, "code") ?? errorField(errorField(error, "cause"), "code");
  return code === databaseRowPageErrorCodes.moveDropsValues;
}

/**
 * Moves rows' pages by `send`, handed over at once in their order. The server
 * isn't asked first what the place can't hold: it keeps that for the rows'
 * return and takes them (acceptDroppedComingBack). One that would lose a value
 * for good — a server a release older — refuses the move instead, which has
 * moved nothing; only then is it asked what goes (`preview`) and the person
 * asked (`ask`), once for all of those rows, brought back meanwhile
 * (`waiting`), and those agreed to go with the values named.
 */
export async function moveRowPagesAsking(rowIds: readonly string[], { send, preview, ask, waiting, going }: {
  send(rowId: string, acceptDroppedPropertyIds: string[]): Promise<unknown>;
  preview(rowId: string): Promise<readonly DatabaseRowPageMoveDroppedProperty[]>;
  ask: AskRowMove;
  /** The rows held back, asked about, and those going after all. */
  waiting?(rowIds: readonly string[]): void;
  going?(rowIds: readonly string[]): void;
}): Promise<{ moved: string[]; refused?: unknown }> {
  const refusals = new Map<string, unknown>();
  const sending = (ids: readonly string[], accepted: (rowId: string) => string[]) => Promise.all(ids.map((rowId) => (
    send(rowId, accepted(rowId)).then(() => { refusals.delete(rowId); }, (error: unknown) => { refusals.set(rowId, error); }))));
  await sending(rowIds, () => []);
  const asked = rowIds.filter((rowId) => dropsValues(refusals.get(rowId)));
  if (asked.length) {
    waiting?.(asked);
    const dropped = new Map<string, readonly DatabaseRowPageMoveDroppedProperty[]>();
    for (const rowId of asked) dropped.set(rowId, await preview(rowId));
    const each = [...new Map([...dropped.values()].flat().map((property) => [property.propertyId, property])).values()];
    if (await ask(each)) {
      going?.(asked);
      await sending(asked, (rowId) => dropped.get(rowId)!.map(({ propertyId }) => propertyId));
    } else {
      for (const rowId of asked) refusals.set(rowId, undefined);
    }
  }
  return { moved: rowIds.filter((rowId) => !refusals.has(rowId)), refused: [...refusals.values()].find(Boolean) };
}

/**
 * Moves one row's page to a place listed under its menu, where it has no
 * popover to go by (DatabaseRowMoveSubmenu): asked about as there, false when
 * it stays, thrown when it is refused.
 */
export async function moveRowPageAsking(service: Pick<DatabaseRowPageService, "move" | "previewMove"> | null | undefined, rowId: string,
  { id, kind = "database", title }: { id: string; kind?: "database" | "page"; title: string }): Promise<boolean> {
  if (!service) return false;
  const target = { kind, id };
  const { moved, refused } = await moveRowPagesAsking([rowId], { send: (row, accepted) => service.move(row, target, accepted),
    preview: (row) => service.previewMove(row, target), ask: askRowMove(title) });
  if (refused) throw refused;
  return moved.length > 0;
}

/**
 * How the pages' move popover moves the pages of database rows — a
 * row's from its menus, or several chosen together, which go and come back as
 * one: shown at the press (a press answers on the next frame), in the database
 * they go to where the open page draws it, else gone, and held so over every
 * graph the page reads until the server moved them and it was read again. A
 * row the server refuses is back where it was, the others gone. Each move is
 * kept in the outbox from the press (rowMoveKept.ts), so a reload, a closed
 * tab or a server out of reach loses none; its way back goes behind it on the
 * same page's lane, or, out of a page, once the server made it one.
 * `choose`: chosen in their view as they left, they are chosen again as ⌘Z
 * brings them back, and as at that ⌘Z when it is done again (stepRowChoice.ts).
 */
export function rowPagesMove({ session, service, store, rows, setData, reread, choose = false }: {
  session: Session;
  service: Pick<DatabaseRowPageService, "move" | "previewMove">;
  store: PageGraphStore | null;
  /**
   * The rows, none under another of them, as a row's sub-items go with it; and,
   * where the open page doesn't draw one — a row opened at its own address,
   * a favorite —, the data source it is in ("" while it isn't read, with no way
   * back then), the page holding that and its place among the rows there.
   */
  rows: readonly { id: string; dataSourceId: string; pageId?: string | null; position?: string }[];
  setData?: Dispatch<SetStateAction<Bootstrap>>;
  reread(): Promise<unknown>;
  choose?: boolean;
}) {
  // Each row with its sub-items as the open page drew them before they left.
  const drawn = new Map<string, readonly GraphRow[]>(), chosen = {}, rowIds = rows.map(({ id }) => id);
  const placeOf = new Map(rows.map(({ id, dataSourceId, pageId, position }) => [id, { dataSourceId, pageId: pageId || null, position }]));
  const drawnOf = (ids: readonly string[]) => ids.flatMap((id) => drawn.get(id) ?? []);
  const into = (target: DatabaseRowMoveDestination) => target.kind === "database" ? target.id : "";
  const hold = (ids: readonly string[], target: DatabaseRowMoveDestination, atOnce = false) => (
    into(target) ? holdRowsMoved(store, drawnOf(ids), into(target), { position: target.position, atOnce }) : holdRowsGone(store, drawnOf(ids), false, atOnce));
  // What is held gone, and what is held back meanwhile, until the page is read again.
  let away: (refused?: boolean) => void = () => undefined, back: (() => void)[] = [];
  let going: Promise<unknown> = Promise.resolve(), went = rowIds;
  const bringBack = (ids: readonly string[], target: DatabaseRowMoveDestination) => {
    const rest = rowIds.filter((id) => !ids.includes(id)), before = away;
    away = rest.length ? hold(rest, target) : () => undefined;
    before();
    back.push(holdRowsGone(store, drawnOf(ids), true));
  };
  return {
    /** Shows them gone from the press until the returned release; released as refused, they are back. `again`, at ⌘⇧Z, which closes nothing first, at once. */
    leave: (target: DatabaseRowMoveDestination, again = false) => {
      for (const { id, pageId } of rows) {
        const now = rowsDrawn(store, [id]), root = now.find((row) => row.id === id);
        if (!root) continue;
        drawn.set(id, now.filter((row) => row.dataSourceId === root.dataSourceId));
        // Where it is drawn, not where its page was read: moved on before the server answered its last move, it goes from there, and back there.
        placeOf.set(id, { dataSourceId: root.dataSourceId, pageId: rowsHolderPage(store, [root], pageId) || null, position: root.position });
      }
      away = hold(rowIds, target, again);
      back = [];
      return (refused?: boolean) => {
        away(refused);
        for (const release of back) release();
      };
    },
    move: async (target: DatabaseRowMoveDestination, ask: AskRowMove, again = false): Promise<RowPagesMoved> => {
      if (again && choose) chooseAsAtUndo(chosen);
      const moving = moveRowPagesAsking(rowIds, {
        send: (rowId, accepted) => service.move(rowId, target, accepted, { pageId: placeOf.get(rowId)!.pageId,
          step: again ? { from: placeOf.get(rowId)!.dataSourceId, back: false } : undefined,
          shown: rowsMovedShown(store, [rowId, ...drawnOf([rowId]).map(({ id }) => id)], into(target)) }),
        preview: (rowId) => service.previewMove(rowId, target),
        ask, waiting: (ids) => bringBack(ids, target), going: () => { away(); away = hold(rowIds, target); },
      });
      going = moving;
      const { moved, refused } = await moving, left = rowIds.filter((id) => !moved.includes(id));
      went = moved;
      if (!moved.length) {
        if (!refused) return { count: 0 };
        // Back where it was at once, then as the server has it: someone else may have moved it first.
        void reread();
        throw refused;
      }
      if (left.length) bringBack(left, target);
      await reread();
      return { count: moved.length, refused };
    },
    /** Puts them back where they were from where they went, shown so at the press. */
    undo: async (target: DatabaseRowMoveDestination) => {
      const were = drawnOf(rowIds), shown = holdRowsGone(store, were, true, true);
      if (choose) {
        keepChoiceForRedo(chosen);
        // Back at the key, chosen the frame after: drawn with the bar over the view, the key's frame took half as long again.
        afterNextPaint(() => chooseStepRows(rowIds));
      }
      const place = (rowId: string) => ({ dataSourceId: placeOf.get(rowId)!.dataSourceId, position: placeOf.get(rowId)!.position });
      // Out of a page it goes in again as one, the open one drawn till then (pageBecomingRow.ts).
      const turned = target.kind === "page" ? holdPageThroughMove(session, [...rowIds]) : () => undefined;
      let listed: Page[] = [];
      const last = [...rowIds].reverse();
      try {
        if (target.kind === "page") {
          const ids = new Set(rowIds);
          setData?.((current) => {
            listed = current.pages.filter(({ id }) => ids.has(id));
            return listed.length ? { ...current, pages: current.pages.filter(({ id }) => !ids.has(id)) } : current;
          });
          await going.catch(() => undefined);
          for (const rowId of last.filter((id) => went.includes(id))) await movePageIntoDatabase(session, rowId, { requestId: newId(), ...place(rowId) }, new AbortController().signal);
        } else {
          await Promise.all(last.map((rowId) => service.move(rowId, { kind: "database", id: place(rowId).dataSourceId, position: place(rowId).position }, [], {
            step: { from: target.id, back: true }, pageId: placeOf.get(rowId)!.pageId,
            shown: (drawn.get(rowId) ?? []).map((row) => ({ kind: "upsertRow" as const, row })) })));
        }
      } catch (error) {
        shown(true);
        const pages = listed;
        if (pages.length) setData?.((current) => ({ ...current, pages: [...current.pages.filter(({ id }) => !pages.some((page) => page.id === id)), ...pages] }));
        turned(true);
        await reread();
        throw error;
      }
      turned();
      await reread();
      shown();
    },
  };
}

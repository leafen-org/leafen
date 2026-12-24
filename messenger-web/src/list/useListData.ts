// A list as the server keeps it, followed while it is open: its columns and
// views, every item of it, and what the reader may do; each change someone
// makes comes in as it is made (file_sub on the live line), and the whole is
// read again when the line comes back.
import { useCallback, useEffect, useRef, useState } from "react";

import { acted, sayWhy } from "../act";
import { callMethod } from "../api";
import type { FileObject } from "../filesWire.generated";
import type { ListFacts, ListMetadata, ListsInfoAnswer } from "../listsWire.generated";
import { useLive } from "../liveBus";
import { watch } from "../watching";
import { HOLDS, words, type Column, type Item, type View } from "./model";

/** A list as slackLists.info answers it, its views as the screen keeps them. */
export type ListInfo = Omit<FileObject & ListFacts, "list_metadata"> & Required<Pick<FileObject, "title">> & {
  list_metadata: Omit<ListMetadata, "views"> & { views: View[] };
};
export type Sharing = Pick<ListsInfoAnswer, "users" | "channels" | "everyone"> & Partial<Pick<ListsInfoAnswer, "owner_shares">>;
export type ListData = {
  info: ListInfo;
  sharing: Sharing;
  items: Item[];
};

const PAGE = 1000;

// The cells a call gives: the column, the row, and the value by its kind.
export type CellValue = Record<string, unknown>;

/** A cell set: the item as it was, the field, the value given the server and
 * the one shown; the value it is set over, where nothing else is to be (was),
 * and who hears how the server keeps it (kept) before another change goes. */
export type CellChange = { item: Item; column: Column; given: CellValue; shown: unknown; was?: () => unknown; kept?: (value: unknown) => void };

// How many items' cells one call sets: a long paste goes as a few calls, one
// after another, each a short write.
const ITEMS_A_CALL = 100;

const same = (one: unknown, other: unknown) => JSON.stringify(one) === JSON.stringify(other);

// The refusals of a value a field doesn't take (listdoc's cell checks), or that
// names what is no longer there.
const UNTAKEN = /^(invalid_|over_cell_fields_limit$|uneditable_column$|(user|channel|file)_not_found$)/;

const byPlace = (items: Item[]) => [...items].sort((a, b) => a.position - b.position);

export function useListData(id: string, onGone: () => void) {
  const [data, setData] = useState<ListData | null>(null);
  const [why, setWhy] = useState("");
  const [blind, setBlind] = useState<Blind>(NOBODY);
  const turn = useRef(0);
  // The items someone changed or took away while the list's pages are read:
  // as they are now, not as a page read before said them.
  const heard = useRef(new Set<string>());
  const readInfo = useCallback(async () => {
    const answer = await callMethod("slackLists.info", { list_id: id });
    if (!answer.ok) return { why: answer.error };
    return { info: answer.list as ListInfo, sharing: { users: answer.users, channels: answer.channels, everyone: answer.everyone, owner_shares: answer.owner_shares } as Sharing };
  }, [id]);

  // The list shows with its first page of items, the rest added a page at a
  // time as they come; a page that can't be read is said as the whole list
  // couldn't be, never some of it as all.
  const load = useCallback(async () => {
    const mine = ++turn.current;
    heard.current = new Set();
    const [about, first] = await Promise.all([readInfo(), readPage(id, "")]);
    if (mine !== turn.current) return;
    if ("why" in about || "why" in first) {
      setWhy(("why" in about ? about.why : "why" in first ? first.why : "") ?? "");
      return;
    }
    setWhy("");
    // What changed meanwhile stays as it is now.
    setData((now) => ({ ...about, items: byPlace([...first.items.filter((item) => !heard.current.has(item.id)), ...(now?.items ?? []).filter((item) => heard.current.has(item.id))]) }));
    for (let cursor = first.next; cursor; ) {
      const page = await readPage(id, cursor);
      if (mine !== turn.current) return;
      if ("why" in page) {
        setData(null);
        setWhy(page.why);
        return;
      }
      const added = page.items.filter((item) => !heard.current.has(item.id));
      setData((now) => now && { ...now, items: byPlace([...now.items, ...added]) });
      cursor = page.next;
    }
  }, [id, readInfo]);

  useEffect(() => {
    setData(null);
    setWhy("");
    // Followed first, so nothing that changes while it is read is missed.
    const leave = watch(id);
    void load();
    return () => {
      turn.current++;
      leave();
    };
  }, [id, load]);

  const put = useCallback((changed: Item[], gone: string[] = []) => {
    const away = new Set([...gone, ...changed.map((item) => item.id)]);
    for (const one of away) heard.current.add(one);
    setData((now) => now && { ...now, items: byPlace([...now.items.filter((item) => !away.has(item.id) && !gone.includes(item.parent_record_id ?? "")), ...changed.filter((item) => !item.archived)]) });
  }, []);

  useLive((event) => {
    if (event.type === "list_items_changed" && event.list_id === id) {
      const [items, gone] = [((event.items as Item[] | null) ?? []).map((item) => ({ ...item, cells: item.cells ?? {} })), (event.gone as string[] | null) ?? []];
      put(items, gone);
      // The list was edited as its items were, by whoever changed the last of them.
      const newest = items.reduce<Item | undefined>((last, item) => (last && last.updated_timestamp >= item.updated_timestamp ? last : item), undefined);
      const at = newest?.updated_timestamp ?? Math.floor(Date.now() / 1000);
      setData((now) => now && (at < now.info.updated ? now : { ...now, info: { ...now.info, updated: at, last_editor: newest?.updated_by } }));
    }
    else if (event.type === "file_deleted" && event.file_id === id) onGone();
    else if (event.type === "hello") void load();
    else if ((event.type === "list_changed" && event.list_id === id && event.whole) || (event.type === "file_access_changed" && event.file_id === id)) void load();
    else if ((event.type === "list_changed" && event.list_id === id) || (event.type === "file_change" && event.file_id === id))
      void readInfo().then((about) => !("why" in about) && setData((now) => now && { ...now, ...about }));
  });

  // Changes go to the server one after another, in the order they were made:
  // each shows at once, whichever the line brings back first.
  const last = useRef<Promise<unknown>>(Promise.resolve());
  const inTurn = <T,>(send: () => Promise<T>): Promise<T> => {
    const sent = last.current.then(send);
    last.current = sent.catch(() => {});
    return sent;
  };
  // An item moved, gone or back is drawn before its change goes; refused, the
  // list is read as it is.
  const itemsWent = (method: "slackLists.items.move" | "slackLists.items.deleteMultiple" | "slackLists.items.restore" | "slackLists.items.archive", args: Record<string, string>) =>
    inTurn(async () => {
      const went = (await acted(method, { list_id: id, ...args })).ok;
      if (!went) void load();
      return went;
    });

  // Every change shows at once, all of it in one drawing, and goes to the
  // server an item's cells together, a run of items a call. A value a field
  // doesn't take refuses its whole call: that run then goes an item at a
  // time, and an item refused a cell at a time, so the rest still go in. One
  // refused is put back, with why — any other refusal with those not sent yet
  // —, each cell only while it still shows what was set, so nothing changed
  // since is undone.
  const setCells = async (changes: CellChange[]) => {
    if (changes.length === 0) return true;
    const shown = (now: Item, mine: CellChange[], back: boolean) => {
      const cells = { ...now.cells };
      for (const one of mine) {
        if (back && !same(cells[one.column.id], one.shown)) continue;
        const value = back ? one.item.cells[one.column.id] : one.shown;
        if (value === undefined) delete cells[one.column.id];
        else cells[one.column.id] = value;
      }
      return { ...now, cells };
    };
    const byItems = (some: CellChange[]) => {
      const mine = new Map<string, CellChange[]>();
      for (const one of some) mine.set(one.item.id, [...(mine.get(one.item.id) ?? []), one]);
      return mine;
    };
    const draw = (some: CellChange[], back: boolean) => {
      const mine = byItems(some);
      setData((now) => now && { ...now, items: now.items.map((item) => (mine.has(item.id) ? shown(item, mine.get(item.id)!, back) : item)) });
    };
    const send = async (mine: CellChange[]) => {
      const answer = await inTurn(async () => {
        const cells = mine.map(({ item, column, given, was }) => ({ row_id: item.id, column_id: column.id, ...given, ...(was ? { was: was() ?? null } : {}) }));
        const answer = await callMethod("slackLists.items.update", { list_id: id, bare: "true", cells: JSON.stringify(cells) });
        if (!answer.ok) return answer;
        const kept = new Map((answer.items as Item[]).map((item) => [item.id, item.cells]));
        for (const one of mine) if (kept.get(one.item.id)) one.kept?.(kept.get(one.item.id)![one.column.id]);
        return answer;
      });
      // Someone named here who can't open the list: whoever named them is asked.
      if (!answer.ok) return answer;
      const without = (answer.without_access as string[] | undefined) ?? [];
      const put = mine.filter(({ column }) => HOLDS[column.type] === "user").map(({ item, column, shown }) => {
        const before = words(item.cells[column.id]);
        return { item: item.id, people: words(shown).filter((one) => without.includes(one) && !before.includes(one)) };
      }).filter(({ people }) => people.length > 0);
      if (put.length > 0)
        setBlind((now) => ({ people: [...new Set([...now.people, ...put.flatMap(({ people }) => people)])], items: [...new Set([...now.items, ...put.map(({ item }) => item)])] }));
      return answer;
    };
    type Refused = { error: string; detail?: unknown };
    // What was refused of some cells, the first of it; the rest went in.
    const settle = async (mine: CellChange[]): Promise<Refused | null> => {
      const answer = await send(mine);
      if (answer.ok) return null;
      const items = [...byItems(mine).values()];
      const parts = !UNTAKEN.test(answer.error) ? [] : items.length > 1 ? items : mine.map((one) => [one]);
      if (parts.length < 2) return draw(mine, true), answer;
      let refused: Refused | null = null;
      for (const [at, part] of parts.entries()) {
        const why = await settle(part);
        if (why && !UNTAKEN.test(why.error)) return draw(parts.slice(at + 1).flat(), true), why;
        refused ??= why;
      }
      return refused;
    };
    draw(changes, false);
    const items = [...byItems(changes).values()];
    for (let at = 0; at < items.length; at += ITEMS_A_CALL) {
      const refused = await settle(items.slice(at, at + ITEMS_A_CALL).flat());
      if (!refused) continue;
      sayWhy(refused.error, typeof refused.detail === "string" ? refused.detail : "");
      if (UNTAKEN.test(refused.error)) continue;
      draw(items.slice(at + ITEMS_A_CALL).flat(), true);
      return false;
    }
    return true;
  };
  const addItem = async (fields: { column: Column; given: CellValue }[] = [], where: { after?: string; parent?: string; copy?: string } = {}): Promise<string | null> => {
    const answer = await inTurn(() => acted("slackLists.items.create", {
      list_id: id,
      initial_fields: JSON.stringify(fields.map(({ column, given }) => ({ column_id: column.id, ...given }))),
      ...(where.after ? { after: where.after } : {}),
      ...(where.parent ? { parent_item_id: where.parent } : {}),
      ...(where.copy ? { duplicated_item_id: where.copy } : {}),
    }));
    return answer.ok ? (answer.item as { id: string }).id : null;
  };
  const move = (item: Item, after: string, parent?: string) => {
    const others = (data?.items ?? []).filter((one) => one.id !== item.id);
    const before = others.findIndex((one) => one.id === after);
    const [low, high] = [others[before]?.position, others[before + 1]?.position];
    const position = high === undefined ? (low ?? 0) + 1 : low === undefined ? high - 1 : (low + high) / 2;
    put([{ ...item, position, ...(parent !== undefined ? { parent_record_id: parent || undefined } : {}) }]);
    return itemsWent("slackLists.items.move", { id: item.id, ...(after ? { after } : { first: "true" }), ...(parent !== undefined ? { parent_item_id: parent } : {}) });
  };
  const remove = (ids: string[]) => {
    put([], ids);
    return itemsWent("slackLists.items.deleteMultiple", { ids: ids.join(",") });
  };
  // Items the reader deleted, put back as they were (items, with their subtasks).
  const restore = (ids: string[], items: Item[]) => {
    put(items);
    return itemsWent("slackLists.items.restore", { ids: ids.join(",") });
  };
  // Items put away, a hundred to a call, or back (items, those to draw again).
  const archive = async (ids: string[], archived: boolean, items: Item[] = []) => {
    put(items, archived ? ids : []);
    for (let at = 0; at < ids.length; at += ITEMS_A_CALL) if (!(await itemsWent("slackLists.items.archive", { ids: ids.slice(at, at + ITEMS_A_CALL).join(","), archived: String(archived) }))) return false;
    return true;
  };
  const editColumn = async (operation: string, column: Partial<Column>, after?: string): Promise<Column | null> => {
    const answer = await acted("slackLists.columns.edit", { list_id: id, operation, column: JSON.stringify(column), ...(after !== undefined ? { after } : {}) });
    return answer.ok ? (answer.column as Column) : null;
  };
  // A field given another kind; the version that puts it back as it was, null where it was refused.
  const convertColumn = async (column: Partial<Column>): Promise<number | null> => {
    const answer = await acted("slackLists.columns.edit", { list_id: id, operation: "convert", column: JSON.stringify(column) });
    if (!answer.ok) return null;
    return answer.version!;
  };
  const putColumnBack = async (column: string, version: number) =>
    (await acted("slackLists.columns.edit", { list_id: id, operation: "unconvert", column: JSON.stringify({ id: column }), version: String(version) })).ok;
  const setViews = (change: (views: View[]) => View[]) =>
    setData((now) => now && { ...now, info: { ...now.info, list_metadata: { ...now.info.list_metadata, views: change(now.info.list_metadata.views) } } });
  const editView = async (operation: string, view: Partial<View>): Promise<View | null> => {
    // The list's default shows as it is pressed; refused, it is put back.
    const before = operation === "default" ? data?.info.list_metadata.views : undefined;
    if (before) setViews((views) => views.map((one) => ({ ...one, is_default_view: one.id === view.id })));
    const answer = await acted("slackLists.views.edit", { list_id: id, operation, view: JSON.stringify(view) }, before && (() => setViews(() => before)));
    if (!answer.ok) return null;
    // A view changed shows as saved at once, before the list is read again.
    const saved = answer.view as View;
    if (operation === "update") setViews((views) => views.map((one) => (one.id === saved.id ? saved : one)));
    return saved;
  };
  const edit = async (fields: Record<string, string>) => (await acted("slackLists.update", { id, ...fields })).ok;

  return { data, why, again: () => void load(), blind, setBlind, setCells, addItem, move, remove, restore, archive, editColumn, convertColumn, putColumnBack, editView, edit };
}

/** People just put in items who can't open the list, and those items. */
export type Blind = { people: string[]; items: string[] };
export const NOBODY: Blind = { people: [], items: [] };

export type ListEdits = Omit<ReturnType<typeof useListData>, "data" | "why" | "again" | "blind" | "setBlind">;

/** A page of a list's items, in their order, and where the next starts ("" at the end); or why it couldn't be read. */
async function readPage(list: string, cursor: string, archived = false): Promise<{ items: Item[]; next: string } | { why: string }> {
  const answer = await callMethod("slackLists.items.list", { list_id: list, bare: "true", limit: String(PAGE), ...(archived ? { archived: "true" } : {}), ...(cursor ? { cursor } : {}) });
  if (!answer.ok) return { why: answer.error };
  return { items: (answer.items as Item[] | null) ?? [], next: (answer.response_metadata as { next_cursor?: string } | undefined)?.next_cursor ?? "" };
}

/** Every item of a list, put away (archived) or not; or why they couldn't be read. */
export async function readItems(list: string, archived = false): Promise<{ items: Item[] } | { why: string }> {
  const items: Item[] = [];
  let cursor = "";
  do {
    const page = await readPage(list, cursor, archived);
    if ("why" in page) return page;
    items.push(...page.items);
    cursor = page.next;
  } while (cursor);
  return { items };
}

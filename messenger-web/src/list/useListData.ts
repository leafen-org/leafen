// A list as the server keeps it, followed while it is open: its columns and
// views, every item of it, and what the reader may do; each change someone
// makes comes in as it is made (file_sub on the live line), and the whole is
// read again when the line comes back.
import { useCallback, useEffect, useRef, useState } from "react";

import { acted, sayWhy } from "../act";
import { callMethod } from "../api";
import { useLive } from "../liveBus";
import { watch } from "../watching";
import { HOLDS, words, type Column, type Item, type View } from "./model";

export type ListInfo = {
  id: string;
  title: string;
  access: "read" | "write" | "owner";
  // How many people opened it.
  viewers?: number;
  user?: string;
  created?: number;
  updated: number;
  last_editor?: string;
  list_metadata: { schema: Column[]; views: View[]; description: string; description_blocks: unknown[]; todo_mode: boolean; is_template: boolean };
  list_limits: { row_count: number; archived_row_count: number; row_count_limit: number };
};
export type Sharing = { users: { id: string; access: string }[]; channels: { id?: string; access: string }[]; everyone: string; owner_shares?: boolean };
export type ListData = {
  info: ListInfo;
  sharing: Sharing;
  items: Item[];
};

const PAGE = 1000;

// The cells a call gives: the column, the row, and the value by its kind.
export type CellValue = Record<string, unknown>;

/** A cell set: the item as it was, the field, the value given the server and
 * the one shown. */
export type CellChange = { item: Item; column: Column; given: CellValue; shown: unknown };

// How many items' cells one call sets: a long paste goes as a few calls, one
// after another, each a short write.
const ITEMS_A_CALL = 100;

const same = (one: unknown, other: unknown) => JSON.stringify(one) === JSON.stringify(other);

// The refusals of a value a field doesn't take (listdoc's cell checks).
const UNTAKEN = /^(invalid_|over_cell_fields_limit$|uneditable_column$)/;

const byPlace = (items: Item[]) => [...items].sort((a, b) => a.position - b.position);

export function useListData(id: string, onGone: () => void) {
  const [data, setData] = useState<ListData | null>(null);
  const [why, setWhy] = useState("");
  const [blind, setBlind] = useState<string[]>([]);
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
    if (event.type === "list_items_changed" && event.list_id === id) put(((event.items as Item[] | null) ?? []).map((item) => ({ ...item, cells: item.cells ?? {} })), (event.gone as string[] | null) ?? []);
    else if (event.type === "file_deleted" && event.file_id === id) onGone();
    else if (event.type === "hello") void load();
    else if ((event.type === "list_changed" && event.list_id === id && event.whole) || (event.type === "file_access_changed" && event.file_id === id)) void load();
    else if ((event.type === "list_changed" && event.list_id === id) || (event.type === "file_change" && event.file_id === id))
      void readInfo().then((about) => !("why" in about) && setData((now) => now && { ...now, ...about }));
  });

  // Every change shows at once, all of it in one drawing, and goes to the
  // server an item's cells together, a run of items a call. A value a field
  // doesn't take refuses its whole call: that run then goes an item at a
  // time, so the rest still go in. One refused is put back, with why — any
  // other refusal with those not sent yet —, each cell only while it still
  // shows what was set, so nothing changed since is undone.
  const setCells = async (changes: CellChange[]) => {
    if (changes.length === 0) return true;
    const byItem = new Map<string, CellChange[]>();
    for (const one of changes) byItem.set(one.item.id, [...(byItem.get(one.item.id) ?? []), one]);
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
    const draw = (ids: string[], back: boolean) => {
      const mine = new Map(ids.map((one) => [one, byItem.get(one)!]));
      setData((now) => now && { ...now, items: now.items.map((item) => (mine.has(item.id) ? shown(item, mine.get(item.id)!, back) : item)) });
    };
    const send = async (run: string[]) => {
      const cells = run.flatMap((one) => byItem.get(one)!.map(({ item, column, given }) => ({ row_id: item.id, column_id: column.id, ...given })));
      const answer = await callMethod("slackLists.items.update", { list_id: id, cells: JSON.stringify(cells) });
      // Someone named here who can't open the list: whoever named them is asked.
      const people = run.flatMap((one) => byItem.get(one)!.filter(({ column }) => HOLDS[column.type] === "user"));
      const named = people.flatMap(({ shown }) => words(shown));
      if (answer.ok && people.length > 0) setBlind(((answer.without_access as string[] | undefined) ?? []).filter((one) => named.includes(one)));
      return answer;
    };
    const ids = [...byItem.keys()];
    draw(ids, false);
    for (let at = 0; at < ids.length; at += ITEMS_A_CALL) {
      const run = ids.slice(at, at + ITEMS_A_CALL);
      const answer = await send(run);
      if (answer.ok) continue;
      if (run.length === 1 || !UNTAKEN.test(answer.error)) {
        draw(ids.slice(at), true);
        sayWhy(answer.error, typeof answer.detail === "string" ? answer.detail : "");
        return false;
      }
      let refused: typeof answer | null = null;
      for (const one of run) {
        const each = await send([one]);
        if (each.ok) continue;
        draw([one], true);
        refused ??= each;
      }
      if (refused && !refused.ok) sayWhy(refused.error, typeof refused.detail === "string" ? refused.detail : "");
    }
    return true;
  };
  const setCell = (item: Item, column: Column, given: CellValue, shown: unknown) => setCells([{ item, column, given, shown }]);
  const addItem = async (fields: { column: Column; given: CellValue }[] = [], where: { after?: string; parent?: string; copy?: string } = {}): Promise<string | null> => {
    const answer = await acted("slackLists.items.create", {
      list_id: id,
      initial_fields: JSON.stringify(fields.map(({ column, given }) => ({ column_id: column.id, ...given }))),
      ...(where.after ? { after: where.after } : {}),
      ...(where.parent ? { parent_item_id: where.parent } : {}),
      ...(where.copy ? { duplicated_item_id: where.copy } : {}),
    });
    return answer.ok ? (answer.item as { id: string }).id : null;
  };
  const move = async (item: Item, after: string, parent?: string) =>
    (await acted("slackLists.items.move", { list_id: id, id: item.id, ...(after ? { after } : { first: "true" }), ...(parent !== undefined ? { parent_item_id: parent } : {}) })).ok;
  const remove = async (ids: string[]) => (await acted("slackLists.items.deleteMultiple", { list_id: id, ids: ids.join(",") })).ok;
  const archive = async (ids: string[], archived: boolean) => (await acted("slackLists.items.archive", { list_id: id, ids: ids.join(","), archived: String(archived) })).ok;
  const editColumn = async (operation: string, column: Partial<Column>, after?: string): Promise<Column | null> => {
    const answer = await acted("slackLists.columns.edit", { list_id: id, operation, column: JSON.stringify(column), ...(after !== undefined ? { after } : {}) });
    return answer.ok ? (answer.column as Column) : null;
  };
  const editView = async (operation: string, view: Partial<View>): Promise<View | null> => {
    const answer = await acted("slackLists.views.edit", { list_id: id, operation, view: JSON.stringify(view) });
    if (!answer.ok) return null;
    // A view changed shows as saved at once, before the list is read again.
    const saved = answer.view as View;
    if (operation === "update")
      setData((now) => now && { ...now, info: { ...now.info, list_metadata: { ...now.info.list_metadata, views: now.info.list_metadata.views.map((one) => (one.id === saved.id ? saved : one)) } } });
    return saved;
  };
  const edit = async (fields: Record<string, string>) => (await acted("slackLists.update", { id, ...fields })).ok;

  return { data, why, again: () => void load(), blind, setBlind, setCell, setCells, addItem, move, remove, archive, editColumn, editView, edit };
}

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

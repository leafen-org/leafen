// A list as the server keeps it, followed while it is open: its columns and
// views, every item of it, and what the reader may do; each change someone
// makes comes in as it is made (file_sub on the live line), and the whole is
// read again when the line comes back.
import { useCallback, useEffect, useRef, useState } from "react";

import { acted } from "../act";
import { callMethod } from "../api";
import { useLive } from "../liveBus";
import { watch } from "../watching";
import { HOLDS, words, type Column, type Item, type View } from "./model";

export type ListInfo = {
  id: string;
  title: string;
  access: "read" | "write" | "owner";
  user?: string;
  created?: number;
  updated: number;
  last_editor?: string;
  list_metadata: { schema: Column[]; views: View[]; description: string; description_blocks: unknown[]; todo_mode: boolean; is_template: boolean };
  list_limits: { row_count: number; archived_row_count: number; row_count_limit: number };
};
export type Sharing = { users: { id: string; access: string }[]; channels: { id?: string; access: string }[]; everyone: string };
export type ListData = {
  info: ListInfo;
  sharing: Sharing;
  items: Item[];
};

const PAGE = 1000;

// The cells a call gives: the column, the row, and the value by its kind.
export type CellValue = Record<string, unknown>;

const byPlace = (items: Item[]) => [...items].sort((a, b) => a.position - b.position);

export function useListData(id: string, onGone: () => void) {
  const [data, setData] = useState<ListData | null>(null);
  const [why, setWhy] = useState("");
  const [blind, setBlind] = useState<string[]>([]);
  const turn = useRef(0);
  const readInfo = useCallback(async () => {
    const answer = await callMethod("slackLists.info", { list_id: id });
    if (!answer.ok) return { why: answer.error };
    return { info: answer.list as ListInfo, sharing: { users: answer.users, channels: answer.channels, everyone: answer.everyone } as Sharing };
  }, [id]);

  const load = useCallback(async () => {
    const mine = ++turn.current;
    const [about, items] = await Promise.all([readInfo(), readItems(id)]);
    if (mine !== turn.current) return;
    if ("why" in about || "why" in items) {
      setWhy(("why" in about ? about.why : "why" in items ? items.why : "") ?? "");
      return;
    }
    setWhy("");
    setData({ ...about, items: byPlace(items.items) });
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

  // Every change shows at once and is put back, with why, when refused.
  const setCell = async (item: Item, column: Column, given: CellValue, shown: unknown) => {
    const before = item;
    const cells = { ...item.cells };
    if (shown === undefined) delete cells[column.id];
    else cells[column.id] = shown;
    put([{ ...item, cells }]);
    const answer = await acted("slackLists.items.update", { list_id: id, cells: JSON.stringify([{ row_id: item.id, column_id: column.id, ...given }]) }, () => put([before]));
    // Someone named here who can't open the list: whoever named them is asked.
    if (answer.ok && HOLDS[column.type] === "user") setBlind(((answer.without_access as string[] | undefined) ?? []).filter((one) => words(shown).includes(one)));
    return answer.ok;
  };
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
    return answer.ok ? (answer.view as View) : null;
  };
  const edit = async (fields: Record<string, string>) => (await acted("slackLists.update", { id, ...fields })).ok;

  return { data, why, again: () => void load(), blind, setBlind, setCell, addItem, move, remove, archive, editColumn, editView, edit };
}

export type ListEdits = Omit<ReturnType<typeof useListData>, "data" | "why" | "again" | "blind" | "setBlind">;

/** Every item of a list, put away (archived) or not; or why they couldn't be read. */
export async function readItems(list: string, archived = false): Promise<{ items: Item[] } | { why: string }> {
  const items: Item[] = [];
  let cursor = "";
  do {
    const answer = await callMethod("slackLists.items.list", { list_id: list, bare: "true", limit: String(PAGE), ...(archived ? { archived: "true" } : {}), ...(cursor ? { cursor } : {}) });
    if (!answer.ok) return { why: answer.error };
    items.push(...((answer.items as Item[] | null) ?? []));
    cursor = (answer.response_metadata as { next_cursor?: string } | undefined)?.next_cursor ?? "";
  } while (cursor);
  return { items };
}

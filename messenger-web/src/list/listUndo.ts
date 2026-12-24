// ⌘Z and ⇧⌘Z in a list: what the reader changed in it taken back, the last
// first, and done again, for as long as the list stays open — its cells, an
// item added, copied, moved, put away or deleted. What someone else changed
// since is never undone with it: a cell that no longer holds what the reader
// put there is left as it is now, and an item another person has written in
// isn't taken away. Each goes to the server as any change does, which holds it
// to the same.
import { useRef } from "react";

import { sayCant, sayDone } from "../act";
import type { Words } from "../words";
import { HOLDS, type Column, type Item } from "./model";
import type { CellChange, CellValue, ListEdits } from "./useListData";

// A cell's value: as it was drawn as the reader set it, and as the server keeps
// it, once it says so (a link with its parts, words as its blocks). What one
// change left is what the next was made over.
type Value = { is: unknown; drawn?: unknown };
type CellEdit = { item: string; column: Column; before: Value; after: Value };

// Where an item stands: after another ("" for first), at a place, in an item's subtasks.
type Place = { after: string; position: number; parent: string };

// A change that can be taken back. An item added, and one deleted, keep what
// they had as they went (items, with their subtasks), to be put back with.
type Step =
  | { did: "cells"; cells: CellEdit[] }
  | { did: "added"; id: string; items: Item[] }
  | { did: "deleted"; ids: string[]; items: Item[] }
  | { did: "archived"; ids: string[]; items: Item[] }
  | { did: "moved"; id: string; from: Place; to: Place };

// How many changes are kept to take back.
const KEPT = 100;

const same = (one: unknown, other: unknown) => JSON.stringify(one ?? null) === JSON.stringify(other ?? null);

const holds = (value: Value, now: unknown) => same(now, value.is) || (value.drawn !== undefined && same(now, value.drawn));

/** What a cell shows as a call gives it. */
function givenOf(column: Column, shown: unknown): CellValue {
  const holds = HOLDS[column.type]!;
  if (holds === "checkbox") return { checkbox: shown === true };
  if (holds === "message") return { message: ((shown as { value: string }[] | undefined) ?? []).map((one) => one.value) };
  return { [holds]: shown ?? [] };
}

/** Items and the subtasks under them. */
const withSubtasks = (items: Item[], ids: string[]) => items.filter((item) => ids.includes(item.id) || ids.includes(item.parent_record_id ?? ""));

function placeOf(items: Item[], id: string): Place | null {
  const at = items.findIndex((item) => item.id === id);
  return at < 0 ? null : { after: items[at - 1]?.id ?? "", position: items[at]!.position, parent: items[at]!.parent_record_id ?? "" };
}

type Changes = Pick<ListEdits, "setCells" | "addItem" | "move" | "remove" | "restore" | "archive">;

export function useListUndo(o: { t: Words; me: string; items: Item[]; columns: Column[]; edits: Changes; say: (text: string) => void }) {
  const latest = useRef(o);
  latest.current = o;
  const done = useRef<Step[]>([]);
  const undone = useRef<Step[]>([]);

  const actions = useRef(
    (() => {
      const drop = (from: typeof done, step: Step) => void (from.current = from.current.filter((one) => one !== step));
      const note = (step: Step) => {
        done.current = [...done.current, step].slice(-KEPT);
        undone.current = [];
      };
      // A change made: taken back once it is refused.
      const made = async (step: Step, change: Promise<boolean>) => {
        note(step);
        const kept = await change;
        if (!kept) drop(done, step);
        return kept;
      };

      // What a step does the one way or the other, drawn at once, and the step as
      // it can be turned back again; null where nothing of it can be done now.
      const turn = (step: Step, again: boolean): { step: Step; going: Promise<boolean> } | null => {
        const { items, columns, edits, me } = latest.current;
        if (step.did === "cells") {
          const known = new Map(items.map((item) => [item.id, item]));
          const cells = step.cells.filter((one) => {
            const item = known.get(one.item);
            return item && columns.some((column) => column.id === one.column.id && HOLDS[column.type] === HOLDS[one.column.type]) && holds(again ? one.before : one.after, item.cells[one.column.id]);
          });
          if (cells.length === 0) return null;
          const changes = cells.map((one) => {
            const [now, next] = again ? [one.before, one.after] : [one.after, one.before];
            return { item: known.get(one.item)!, column: one.column, given: givenOf(one.column, next.is), shown: next.is, was: () => now.is };
          });
          return { step: { did: "cells", cells }, going: edits.setCells(changes) };
        }
        if (step.did === "moved") {
          const [now, next] = again ? [step.from, step.to] : [step.to, step.from];
          const item = items.find((one) => one.id === step.id);
          if (!item || (item.parent_record_id ?? "") !== now.parent) return null;
          if (next.parent && !items.some((one) => one.id === next.parent)) return null;
          // After what it stood after, or, that gone, what stands before its place.
          const others = items.filter((one) => one.id !== item.id);
          const after = !next.after || others.some((one) => one.id === next.after) ? next.after : (others.filter((one) => one.position < next.position).at(-1)?.id ?? "");
          return { step, going: edits.move(item, after, next.parent === now.parent ? undefined : next.parent) };
        }
        const ids = step.did === "added" ? [step.id] : step.ids;
        const there = withSubtasks(items, ids);
        // An item goes: one added as that is taken back, one deleted or put away as that is done again.
        if ((step.did === "added") !== again) {
          if (!ids.some((id) => there.some((item) => item.id === id))) return null;
          if (step.did === "archived") return { step: { ...step, items: there }, going: edits.archive(ids, true) };
          // Only while nobody else has written in it: since the reader made it, or since it was put back.
          const before = new Map(step.items.map((item) => [item.id, item]));
          const own = (item: Item) => item.updated_by === me || (item.updated_by === before.get(item.id)?.updated_by && item.updated_timestamp === before.get(item.id)?.updated_timestamp);
          if (!there.every(own)) return null;
          return { step: { ...step, items: there }, going: edits.remove(ids) };
        }
        return { step, going: step.did === "archived" ? edits.archive(ids, false, step.items) : edits.restore(ids, step.items) };
      };

      // The last change one way, or the one asked for, taken the other way.
      const takeBack = (again: boolean, asked?: Step) => {
        const [from, to] = again ? [undone, done] : [done, undone];
        const step = asked ?? from.current.at(-1);
        if (!step || !from.current.includes(step)) return;
        drop(from, step);
        const { t, say } = latest.current;
        const turned = turn(step, again);
        if (!turned) return sayCant(t("listLeftAsItIs"));
        to.current = [...to.current, turned.step];
        say(t(again ? "listRedone" : "listUndone"));
        void turned.going.then((went) => {
          if (went) return;
          drop(to, turned.step);
          from.current = [...from.current, step];
        });
      };
      // Items gone from the list, said with the way to take that back.
      const went = async (step: Step & { ids: string[] }, change: Promise<boolean>) => {
        const kept = await made(step, change);
        if (kept) sayDone(latest.current.t(step.did === "deleted" ? "listItemsDeleted" : "listItemsArchived", { count: step.ids.length }), () => takeBack(false, step));
        return kept;
      };

      return {
        takeBack: (again: boolean) => takeBack(again),
        setCells: (changes: CellChange[]) => {
          const cells: CellEdit[] = [];
          const place = (item: string, column: string) => `${item}|${column}`;
          const left = new Map(done.current.flatMap((step) => (step.did === "cells" ? step.cells : [])).map((one) => [place(one.item, one.column.id), one.after]));
          const heard = changes.map((change) => {
            const { item, column, shown } = change;
            const now = item.cells[column.id];
            // A vote is the reader's own among others': pressed again, not taken back.
            if (!HOLDS[column.type] || HOLDS[column.type] === "vote" || same(now, shown)) return change;
            const last = left.get(place(item.id, column.id));
            const after: Value = { is: shown, drawn: shown };
            cells.push({ item: item.id, column, before: last && holds(last, now) ? last : { is: now }, after });
            return { ...change, kept: (value: unknown) => void (after.is = value) };
          });
          const going = latest.current.edits.setCells(heard);
          return cells.length ? made({ did: "cells", cells }, going) : going;
        },
        addItem: async (...given: Parameters<Changes["addItem"]>) => {
          const id = await latest.current.edits.addItem(...given);
          if (id) note({ did: "added", id, items: [] });
          return id;
        },
        move: (item: Item, after: string, parent?: string) => {
          const from = placeOf(latest.current.items, item.id);
          const going = latest.current.edits.move(item, after, parent);
          return from ? made({ did: "moved", id: item.id, from, to: { after, position: latest.current.items.find((one) => one.id === after)?.position ?? 0, parent: parent ?? from.parent } }, going) : going;
        },
        remove: (ids: string[]) => went({ did: "deleted", ids, items: withSubtasks(latest.current.items, ids) }, latest.current.edits.remove(ids)),
        archive: (ids: string[], archived: boolean) =>
          archived ? went({ did: "archived", ids, items: withSubtasks(latest.current.items, ids) }, latest.current.edits.archive(ids, true)) : latest.current.edits.archive(ids, false),
      };
    })(),
  );
  return actions.current;
}

import type { GraphOperation } from "@/contentGraph";

/**
 * The kept changes of a page that the server refused for naming a block the
 * page doesn't hold, and that no writer here awaits: kept out of their order,
 * they go again behind the page's others, whose blocks they may name
 * (2026-12-07: a closing window's keep of one part of a 30,000-line paste
 * went ahead of the parts after it, 1,000 lines gone). Once every change of
 * the page left has gone behind with none of the page's taken since, what
 * they name comes from none of them: the first of them is made again
 * (blockChangeRemade.ts), and the others, which may name what it makes, go
 * after it as they are. The last made again first, on a page not drawn here,
 * its line came ahead of the one it was typed after.
 */
export function createGraphChangesBehind() {
  const behind = new Map<string, Set<string>>();
  return {
    /** Whether a change of the page, refused now, goes behind the others: once since one of them was taken, and with others left (`later`) or behind already. */
    mayGo: (pageId: string, entryKey: string, later: () => boolean) => {
      const gone = behind.get(pageId);
      return !gone?.has(entryKey) && (Boolean(gone?.size) || later());
    },
    went(pageId: string, entryKey: string) {
      const gone = behind.get(pageId);
      if (gone) gone.add(entryKey);
      else behind.set(pageId, new Set([entryKey]));
    },
    /** A change of the page was answered: those behind it may find what they name now. */
    answered: (pageId: string) => void behind.delete(pageId),
  };
}

/** Whether something after `item` is still to go as `goes` tells: in this step's list, or maybe past it. */
export function goesOnAfter<Item extends { entry: { entryKey: string } }>(step: { items: readonly Item[]; nextAfterSeq: number | null }, item: Item,
  goes: (entry: Item["entry"]) => boolean): boolean {
  return step.nextAfterSeq !== null || step.items.slice(step.items.indexOf(item) + 1)
    .some(({ entry }) => entry.entryKey !== item.entry.entryKey && goes(entry));
}

/** Some of what the lane keeps, in its order, and where the rest goes on. */
type LaneList<Entry> = { items: readonly { entry: Entry }[]; nextAfterSeq: number | null };

const operationsOf = (kept: unknown): readonly GraphOperation[] => {
  const operations = kept && typeof kept === "object" ? Reflect.get(kept, "operations") as unknown : null;
  return Array.isArray(operations) ? operations as GraphOperation[] : [];
};

/**
 * Whether `refused`, kept as `item`, deletes a block that a change after it
 * makes again under its ID: a line cut and pasted back, or brought back by an
 * Undo, that someone else took away meanwhile. It stays in its place then,
 * made again without that deletion: behind the change that put the line back,
 * it took the line away again, its words with it (2026-12-30: two tabs that
 * lost the network, a line cut and pasted in each, was gone from both once
 * they were back). `kept` reads what an entry keeps, `next` the lane past
 * the list; past what can't be read, one may.
 */
export async function deletesWhatComesBack<Entry extends { entryKey: string }>(refused: unknown, list: LaneList<Entry>, item: { entry: Entry },
  kept: (entry: Entry) => unknown, next: (afterSeq: number) => Promise<LaneList<Entry>>): Promise<boolean> {
  const gone = new Set(operationsOf(refused).flatMap((operation) => operation.kind === "deleteBlock" ? [operation.deletion.blockId] : []));
  if (!gone.size) return false;
  const at = list.items.findIndex(({ entry }) => entry.entryKey === item.entry.entryKey);
  let items: LaneList<Entry>["items"] = list.items.slice(at + 1), afterSeq = list.nextAfterSeq;
  for (;;) {
    if (items.some(({ entry }) => operationsOf(kept(entry)).some((operation) => operation.kind === "upsertBlock" && gone.has(operation.block.id)))) return true;
    if (afterSeq === null) return false;
    const rest: LaneList<Entry> | null = await next(afterSeq).catch(() => null);
    if (!rest) return true;
    ({ items, nextAfterSeq: afterSeq } = rest);
  }
}

/** Whether a kept change deletes blocks and nothing else: refused as the page holds none of them, it is done, with nothing to tell. */
export const deletesAlone = (kept: unknown): boolean => {
  const operations = operationsOf(kept);
  return operations.length > 0 && operations.every(({ kind }) => kind === "deleteBlock");
};

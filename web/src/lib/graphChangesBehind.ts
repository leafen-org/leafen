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

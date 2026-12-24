import type { NativeGraphMutation } from "./nativePageLaneEntries";

/**
 * The pages' graph changes kept or sent from this tab and not yet answered,
 * each page's in the order made: what a change made as the page goes may not
 * overtake, and what a read of the page waits for ("own",
 * nativeContentGraphWriteCoordinator.ts).
 */
export function createOwnGraphChangesUnanswered() {
  const byPage = new Map<string, string[]>();
  // Those changes as made, by their IDs, and when this tab knew each to be in the store (performance.now()).
  const changes = new Map<string, NativeGraphMutation>();
  const storedAt = new Map<string, number>();

  const add = (input: NativeGraphMutation) => {
    const own = byPage.get(input.pageId) ?? [];
    if (!own.includes(input.mutationId)) own.push(input.mutationId);
    byPage.set(input.pageId, own);
    changes.set(input.mutationId, input);
  };
  return {
    add,
    /** The IDs of a page's, in the order made. */
    of: (pageId: string): readonly string[] => byPage.get(pageId) ?? [],
    change: (mutationId: string) => changes.get(mutationId),
    pages: () => [...byPage.keys()],
    ids: () => new Set([...byPage.values()].flat()),
    /** One was answered; whether it was among them. */
    remove({ mutationId, pageId }: Pick<NativeGraphMutation, "mutationId" | "pageId">): boolean {
      changes.delete(mutationId);
      storedAt.delete(mutationId);
      const own = byPage.get(pageId) ?? [], left = own.filter((id) => id !== mutationId);
      if (left.length) byPage.set(pageId, left);
      else byPage.delete(pageId);
      return left.length !== own.length;
    },
    /** One is in the store by now, where the lane finds it as it next reads what is kept. */
    inStore(mutationId: string) {
      if (changes.has(mutationId) && !storedAt.has(mutationId)) storedAt.set(mutationId, performance.now());
    },
    /** Those known to be in the store by now. */
    stored: () => [...changes.values()].filter(({ mutationId }) => storedAt.has(mutationId)),
    /**
     * The lane sent to its end what the store held at `listedAt`: those in
     * the store by then went, another tab having sent the ones this one heard
     * no answer of. Gives those made since, which stay. The lane sends what
     * it read for as long as that takes, seconds behind a busy server, and
     * people type on meanwhile: let go with the rest, a line made since was
     * no change of this tab's to wait for, and the page, read again then, was
     * drawn without it, the caret in it taken for one another person's change
     * took away, and what was typed next went nowhere.
     */
    drained(listedAt: number): NativeGraphMutation[] {
      const since = [...changes.values()].filter(({ mutationId }) => (storedAt.get(mutationId) ?? Infinity) >= listedAt);
      const staying = new Set(since.map(({ mutationId }) => mutationId));
      byPage.clear();
      changes.clear();
      for (const id of [...storedAt.keys()]) if (!staying.has(id)) storedAt.delete(id);
      for (const input of since) add(input);
      return since;
    },
  };
}

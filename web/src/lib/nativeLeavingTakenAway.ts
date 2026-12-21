import { pageLeaving } from "./pageLeaving";
import { serverScopedName } from "./serverOrigin";

/*
 * What lies past the leaving lists (nativeLeavingOverflow.ts) is taken away
 * once the store or the page's copy has it. The browser doesn't finish a
 * removal a page began just before it went, as it doesn't a write: the piece
 * stayed, named by no list, and the next page took it for what a killed tab
 * left, named it again ten seconds on and sent it once more — a page made
 * before its reload was asked to be made again. So the page going writes down
 * which removals it hadn't seen end, and whatever touches the store next
 * carries them out first. A tab killed writes nothing down: what it left is
 * named again as before, sent twice rather than lost.
 */

/** Every piece of the account's, taken away together. */
export const EVERY_PIECE = "*";

export interface LeavingTakenAway {
  /** Removals begun, till `ended`; written down now when the page is going already. */
  begun(ids: readonly string[]): void;
  /** They are done: nothing is left to carry out. */
  ended(ids: readonly string[]): void;
  /** `id` is written anew: a removal of what lay there before must not take it. */
  writtenAnew(id: string): void;
  /** Whether `id` is being taken away here. */
  going(id: string): boolean;
  /** What a page gone was still taking away: to be carried out now, ahead of anything else (begun). */
  leftOver(): string[];
}

export function leavingTakenAway(userId: string): LeavingTakenAway {
  const name = serverScopedName(`leafen:leaving-taken-away:${userId}`);
  const underWay = new Set<string>();
  let wroteDown = false;
  const read = (): string[] => {
    try {
      const ids: unknown = JSON.parse(localStorage.getItem(name) ?? "[]");
      return Array.isArray(ids) ? ids.filter((id) => typeof id === "string") : [];
    } catch {
      return [];
    }
  };
  const write = (ids: readonly string[]) => {
    try {
      if (ids.length) localStorage.setItem(name, JSON.stringify(ids));
      else localStorage.removeItem(name);
    } catch {
      // No room: what stays is named again, as a killed tab's is.
    }
  };
  const writeDown = () => {
    if (!underWay.size) return;
    wroteDown = true;
    write([...new Set([...read(), ...underWay])]);
  };
  if (typeof window !== "undefined") window.addEventListener("pagehide", writeDown);
  // Shown again from the back-forward cache, the page goes on with what it had written down.
  const takeBack = (gone: (id: string) => boolean) => {
    if (wroteDown) write(read().filter((id) => !gone(id)));
  };
  return {
    begun(ids) {
      for (const id of ids) underWay.add(id);
      if (pageLeaving()) writeDown();
    },
    ended(ids) {
      for (const id of ids) underWay.delete(id);
      takeBack((id) => ids.includes(id));
    },
    writtenAnew(id) {
      underWay.delete(id);
      underWay.delete(EVERY_PIECE);
      takeBack((other) => other === id || other === EVERY_PIECE);
    },
    going: (id) => underWay.has(id) || underWay.has(EVERY_PIECE),
    leftOver() {
      const ids = read();
      if (ids.length) write([]);
      return ids;
    },
  };
}

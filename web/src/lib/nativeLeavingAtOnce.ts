import type { ElsewhereLeavingChange, LeavingPageChange } from "./nativePageMutationLeaving";
import type { SealedLeavingChange } from "./leavingChangeRecord";
import { hasDesktopMenuBar } from "./desktopMenuCommands";
import { localEncryptionMode } from "./localLock";
import { madeNow } from "./nativeLeavingMadeOrder";
import { pageLeaving } from "./pageLeaving";
import { thisTab } from "./typedDrafts";

/*
 * A change is written down on this device as it is made, in the task that
 * made it, before the store takes it, and taken off once the store has it.
 * The store takes it only some steps later — its lock, its sealing, its
 * reads, each waiting for the page's thread — and a press's change waits
 * there while the page draws what the press did: a row copied with ⌘D took
 * 100–120 ms to reach the store on a slow device, and a browser killed
 * within that time left nothing of the copy (3 in 12, 2026-12-12). Written
 * here it is handed to the browser at once, which keeps it however busy the
 * page stays. A big change (a paste of many lines) needs it most: its task
 * goes on long after (the paste's words written, the editor let go of), and
 * the store takes it only once it ends, and a tab closed meanwhile, busy, went
 * without its going (2026-12-07: 30,000 lines pasted offline, the tab closed
 * 0.3 s after, no "pagehide", all of them gone; in the Windows app, the page
 * busy past the app's wait as it ended, the same). Written once that task
 * ended, they were still lost to a tab closed within it: the lines were made
 * 0.9 s after the paste and the task ended 3.3 s after, and a tab closed 1 s
 * after the paste left nothing, one closed at 3 s the last 1,000 lines and
 * all their words (2026-12-08). So each is written down at once: in the list
 * itself while small, a copy put past it too (nativeLeavingOverflow.ts) —
 * past it alone, named in the list, a page reloaded a moment after lost it,
 * Chromium not finishing what the page began there in its last tenth of a
 * second or so (2026-12-18) — and a big one past the list alone, where the
 * browser takes it as it is written, named in the list by a few words: whole
 * in it, each part of a paste wrote the whole list again. The part of the change
 * still collected to go with the words the paste writes after its lines
 * (nativeContentGraphWriteCoordinator.ts) is written so too, under the change
 * it goes as (`ahead`), and again with those words the moment they are
 * written (textBehindBlockChanges.ts), until that change, made, takes its
 * place. Each is taken off once the store has them all.
 * Not in the Mac app, which waits for its closing page to write what it holds
 * (pageLeaving.ts): WebKit stops a page's IndexedDB writes with it, and such a
 * copy lay there in pieces written in part (30,000 lines pasted, the tab
 * closed at once: 8,000 gone). Chromium keeps them; the Windows app's wait can
 * end first. Nor under the passphrase lock, which writes nothing down as it is;
 * under the device's own key it is written sealed (`seal`), once the tab has
 * its key.
 */

// The most characters a change written down at once lies in the list itself with; a larger one lies past it alone.
const IN_LIST_MOST = 16_000;

// `made`, when it was made: what no list names any more is named again in that order (nativeLeavingMadeOrder.ts).
type Written = (LeavingPageChange | SealedLeavingChange) & { tab?: string; made?: number };

/** The list of what a page's changes left written down, as the at-once copies change it (nativePageMutationLeaving.ts). */
export interface LeavingListAccess<Item> {
  /** Whose list it is: under that account's passphrase lock nothing is written down as it is. */
  userId: string;
  read(): readonly Item[];
  idOf(item: Item): string;
  /** Puts a record past the list now (nativeLeavingOverflow.ts); what names it in the list, or null when it couldn't be. */
  putElsewhere(record: Written, text: string): ElsewhereLeavingChange | null;
  /** Puts a copy of a record the list holds past it now, under its change; whether it could. */
  copy(mutationId: string, text: string): boolean;
  /** The record as it is written down (sealed under the device's own key); null when it can't be now. */
  seal(record: LeavingPageChange & { tab?: string; made?: number }): Written | null;
  /** Writes the whole list now; whether it could. */
  write(items: Item[]): boolean;
  /** Takes these off the list in one write; whether it could. */
  drop(ids: ReadonlySet<string>): boolean;
}

export function leavingAtOnce<Item>(list: LeavingListAccess<Item>) {
  // Written at once and not yet in the store; and those the store has, taken off together once it has them all.
  const written = new Set<string>();
  const dropped = new Set<string>();
  // What each holds as written; and those written ahead of the change they go as.
  const writtenAs = new Map<string, string>();
  const ahead = new Set<string>();
  // When each was first written down, which the change keeps however often it is written again.
  const madeAt = new Map<string, number>();
  const madeOf = (mutationId: string) => madeAt.get(mutationId) ?? madeAt.set(mutationId, madeNow()).get(mutationId)!;
  const here = () => !pageLeaving() && !hasDesktopMenuBar() && localEncryptionMode(list.userId) !== "passphrase";
  // Written down now, in place of what was before: in the list while small, a copy past it (`copied`, taken away with
  // it); a big one past the list, named in it, or in it whole where nothing can be put past it here. Whether it could.
  const writeNow = (record: Written | null, mutationId: string): boolean => {
    if (!record) return false;
    const text = JSON.stringify(record);
    const placed = (text.length > IN_LIST_MOST ? list.putElsewhere(record, text) ?? record
      : list.copy(mutationId, text) ? { ...record, copied: true as const } : record) as Item;
    const items = list.read();
    const at = items.findIndex((item) => list.idOf(item) === mutationId);
    return list.write(at < 0 ? [...items, placed] : items.map((item, place) => (place === at ? placed : item)));
  };
  // This tab's, while it lives: the other tabs leave it to this one. A part written ahead of its change, the change
  // made takes its place. One written as it stands already isn't written again: a change kept and then sent is on
  // its way at each.
  const writeOwn = (change: LeavingPageChange, isAhead: boolean) => {
    const { mutationId } = change.input;
    if (!here()) return;
    const record = { ...change, tab: thisTab(), made: madeOf(mutationId) };
    const text = JSON.stringify(record);
    if (writtenAs.get(mutationId) !== text && !writeNow(list.seal(record), mutationId)) return;
    written.add(mutationId);
    writtenAs.set(mutationId, text);
    if (isAhead) ahead.add(mutationId);
    else ahead.delete(mutationId);
  };
  // Off what was written at once: the store has it, or it is written down for itself.
  const forget = (mutationId: string) => {
    writtenAs.delete(mutationId);
    return written.delete(mutationId);
  };
  return {
    /** A change made, on its way to the store: written down now as this tab's. */
    onItsWay: (change: LeavingPageChange) => writeOwn(change, false),
    /** The part of a change still collected, as it stands, written down now under the change it goes as. */
    ahead: (change: LeavingPageChange) => writeOwn(change, true),
    /** Whether what is written for `mutationId` was written ahead of its change: the change, written, takes its place. */
    isAhead: (mutationId: string) => ahead.has(mutationId),
    /** The change itself, written down for itself (no longer this tab's alone): in place of what was written ahead of it. */
    replaceAhead(record: LeavingPageChange | SealedLeavingChange, mutationId: string): boolean {
      ahead.delete(mutationId);
      forget(mutationId);
      const made = madeOf(mutationId);
      madeAt.delete(mutationId);
      return writeNow({ ...record, made } as Written, mutationId);
    },
    /** One written at once now kept for itself (the store held elsewhere, the server out of reach): whether it was. */
    forItself: forget,
    /** The store has it: taken off with the rest once the store has them all. */
    taken(mutationId: string) {
      ahead.delete(mutationId);
      madeAt.delete(mutationId);
      if (forget(mutationId)) dropped.add(mutationId);
      if (dropped.size && !written.size && list.drop(new Set(dropped))) dropped.clear();
    },
  };
}

import { forgetYgoRecoveryPage } from "./ygoRecoveryLog";

// The pages deleted for good from this tab, by who deleted them.
const deletedHere = new Set<string>();
const name = (userId: string, pageId: string) => JSON.stringify([userId, pageId]);

/**
 * Notes that the person deleted a page for good from this tab: its copy here
 * goes with it. What they wrote in it a moment before, the server not yet
 * seen to hold it, is no text to give back (pageGoneNotice.ts).
 */
export function notePageDeletedHere(userId: string, pageId: string): void {
  deletedHere.add(name(userId, pageId));
  void forgetYgoRecoveryPage(userId, pageId).catch(() => undefined);
}

/** Whether the person deleted the page for good from this tab. */
export function pageDeletedHere(userId: string, pageId: string): boolean {
  return deletedHere.has(name(userId, pageId));
}

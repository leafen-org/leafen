import type { leavingOverflow } from "./nativeLeavingOverflow";
import { tabsAlive } from "./typedDrafts";

// What a page wrote down in IndexedDB as it went, named in a list that holds
// its place (nativeLeavingOverflow.ts): a page's changes
// (nativePageMutationLeaving.ts) and its text (pageTextLeaving.ts). The
// browser can end a closed tab before that write is done, and the list then
// names what is nowhere. The name tells which tab wrote it too, so once that
// tab is gone what isn't there whole never will be.

// How long it may take to read whole: not whole by then, it went with its page.
const SETTLES_MS = 60_000;
// And once the tab that wrote it is known to be gone.
const WRITER_GONE_MS = 2_000;

// Whether the tab that wrote it is gone. One a build before kept names none, and a browser without locks can't tell.
async function writerGone(tab: string | undefined, at: number): Promise<boolean> {
  if (!tab || typeof navigator === "undefined" || !navigator.locks || Date.now() - at < WRITER_GONE_MS) return false;
  return !(await tabsAlive()).has(tab);
}

/**
 * What was written down under `key` at `at` by `tab`: null for what never
 * came whole, undefined for what isn't whole yet; throws while it can't be read.
 */
export async function leavingKeptElsewhere(overflow: ReturnType<typeof leavingOverflow>, { key, at, tab }: { key: string; at: number; tab?: string }): Promise<string | null | undefined> {
  // Asked before it is read: what a tab gone by now wrote is there by the time it is.
  const gone = await writerGone(tab, at), text = await overflow.read(key);
  return text !== null || gone || Date.now() - at > SETTLES_MS ? text : undefined;
}

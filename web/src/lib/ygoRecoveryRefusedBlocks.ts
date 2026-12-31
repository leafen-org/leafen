import type { GraphOperation } from "@/contentGraph";
import { enterpriseDLPErrorCodes } from "@/enterpriseDLPWire.generated";
import { errorField } from "./errorField";
import { NATIVE_OFFLINE_YGO_STORE, withNativeOfflineLegacyDatabase } from "./nativeOfflineLegacySchema";
import { parsedYgoRecoveryMetadata, ygoRecoveryId, type YgoRecoveryMetadata } from "./ygoRecoveryLog";

// A line made while away goes to the server as its block, then its words. The
// block refused — its page in the trash, say — the words stay in the page's
// copy here, of a block no page holds: the page taking edits again, they went
// to the server with the rest of its text and showed nowhere, and nothing
// said so. The copy notes such blocks, and what was written in them is told of
// until it is copied (pageGoneNotice.ts).

// Whether the page has a copy here to note it in.
function changeNotes(userId: string, pageId: string, change: (stored: YgoRecoveryMetadata) => YgoRecoveryMetadata): Promise<boolean> {
  const id = ygoRecoveryId(userId, pageId);
  let noted = false;
  return withNativeOfflineLegacyDatabase((database) => new Promise<boolean>((resolve, reject) => {
    const transaction = database.transaction(NATIVE_OFFLINE_YGO_STORE, "readwrite"), store = transaction.objectStore(NATIVE_OFFLINE_YGO_STORE);
    const request = store.get(id);
    request.onsuccess = () => {
      const stored = parsedYgoRecoveryMetadata(request.result, id);
      if (stored) store.put(change(stored));
      noted = stored !== null;
    };
    transaction.oncomplete = () => resolve(noted);
    transaction.onerror = transaction.onabort = () => reject(transaction.error);
  }));
}

async function changeRefusedBlocks(userId: string, pageId: string, change: (kept: readonly string[]) => readonly string[]): Promise<void> {
  await changeNotes(userId, pageId, ({ refusedBlocks = [], ...rest }) => {
    const next = change(refusedBlocks);
    return { ...rest, ...(next.length ? { refusedBlocks: [...next] } : {}) };
  });
}

/**
 * Notes that a page made here was refused, its workspace moved to another
 * server: the server knows no such page, and what was written in it isn't told
 * of as a deleted page's, after a start over too (pageGoneNotice.ts), its
 * title with it. False with no copy here to note it in.
 */
export function noteMadeInMovedWorkspace(userId: string, pageId: string, title: string): Promise<boolean> {
  return changeNotes(userId, pageId, (stored) => ({ ...stored, movedAway: { title: title || stored.movedAway?.title || "" } }));
}

/**
 * Notes the blocks a refused change made or changed, if the page has a copy
 * here. One the organization's DLP policy refused stays on its page with its
 * words, which says so itself (dlpHeldText.ts).
 */
export function noteRefusedBlocks(userId: string, { error, pageId, written }: { error: unknown; pageId: string; written?: unknown }): void {
  const operations = (written as { operations?: unknown } | undefined)?.operations;
  if (!Array.isArray(operations) || errorField(error, "code") === enterpriseDLPErrorCodes.policyBlocked) return;
  const ids = (operations as GraphOperation[]).flatMap((operation) => operation?.kind === "upsertBlock" ? [operation.block.id] : []);
  if (ids.length) void changeRefusedBlocks(userId, pageId, (kept) => [...new Set([...kept, ...ids])]).catch(() => undefined);
}

/** Forgets blocks noted so: what was written in them was copied, or the page holds them. */
export function forgetRefusedBlocks(userId: string, pageId: string, ids: readonly string[]): Promise<void> {
  return changeRefusedBlocks(userId, pageId, (kept) => kept.filter((id) => !ids.includes(id)));
}

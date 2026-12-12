import { forgetDevicePageCopies } from "@/lib/deviceSignOutData";
import { countLegacyPageMutations } from "@/lib/nativePageMutationLegacy";
import { forgetYgoRecoveryPage, listYgoRecoveryLocalEdits, ygoRecoveryRange } from "@/lib/ygoRecoveryLog";
import { NATIVE_OFFLINE_YGO_STORE, withNativeOfflineLegacyDatabase } from "@/lib/nativeOfflineLegacySchema";
import { forgetWrittenDownPageText, keepWrittenDownPageTexts } from "@/lib/pageTextLeaving";
import { forgetPageAccessWrittenDown } from "@/lib/pageAccessWrittenDown";
import { localFirstProductCache as recordCache } from "@/lib/localFirstProductCache";
import { logProductError } from "@/lib/safeErrorLog";

// What this device keeps of an account once its sign-in ends: a sign-out by
// hand and one the server made — the device signed out from another, the
// sign-in expired — leave the device alike, through forgetAccountOnDevice.
// Only the second can ask neither the person nor the server what to keep:
// it keeps what may still have to be sent (endedSignInLeaves).

// The account's page copies here but those named, whose edits wait to be sent.
async function forgetPageCopiesBut(userId: string, kept: ReadonlySet<string>): Promise<void> {
  if (kept.size === 0) return forgetDevicePageCopies(userId);
  forgetWrittenDownPageText(userId);
  forgetPageAccessWrittenDown(userId);
  const ids = await withNativeOfflineLegacyDatabase((database) => new Promise<IDBValidKey[]>((resolve, reject) => {
    const request = database.transaction(NATIVE_OFFLINE_YGO_STORE).objectStore(NATIVE_OFFLINE_YGO_STORE).getAllKeys(ygoRecoveryRange(userId));
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  }));
  for (const id of ids) {
    const [, pageId] = JSON.parse(String(id)) as [string, string];
    if (!kept.has(pageId)) await forgetYgoRecoveryPage(userId, pageId);
  }
}

/**
 * Removes what this device keeps of the account, as a sign-out does: its
 * records and its page copies with the old page changes, but the copies of
 * the pages named, which hold edits still to send.
 */
export function forgetAccountOnDevice(userId: string, keptPages: ReadonlySet<string> = new Set()): void {
  void recordCache.clear(userId).catch(() => undefined);
  // A shared device keeps no copy of the signed-out account's pages.
  void forgetPageCopiesBut(userId, keptPages).catch((error) => {
    logProductError("warn", "outbox.persistence", error, { causeStage: "outbox.signOutForget" });
  });
}

// The outbox of each account an open app holds here, read through that app
// (useProductSignOut.ts): what a sign-in the server ended still has to send.
const outboxes = new Map<string, () => Promise<number>>();

/** Lets a sign-in of the account that ends read its outbox while the app holding it is open; returns the stop. */
export function countOutboxOf(userId: string, read: () => Promise<number>): () => void {
  outboxes.set(userId, read);
  return () => {
    if (outboxes.get(userId) === read) outboxes.delete(userId);
  };
}

// How long the sign-in screen waits for it: a store another tab holds that
// long keeps everything.
const LEAVES_READ_MS = 2_000;

/**
 * What a sign-in the server ended leaves of the account here, read on this
 * device alone, the server no longer taking it, while the app holding its
 * outbox is still open: everything when changes wait in the outbox, from
 * before it or in a template's drafts, as when the person waits for them at
 * a sign-out by hand, sent once they sign in again — and when none of that
 * can be read; else the copies of the pages whose text edited here the server
 * wasn't seen to take (keptPageTextSend.ts), sent alike. The returned step
 * removes the rest (forgetAccountOnDevice), taken once the app closed.
 */
export function endedSignInLeaves(userId: string): Promise<(() => void) | null> {
  return Promise.race([readLeaves(userId), new Promise<null>((resolve) => { window.setTimeout(() => resolve(null), LEAVES_READ_MS); })]);
}

async function readLeaves(userId: string): Promise<(() => void) | null> {
  const outbox = outboxes.get(userId);
  if (!outbox) return null;
  try {
    if (await outbox() > 0 || await countLegacyPageMutations() > 0) return null;
    const templates = await recordCache.templateDrafts.read(userId) as { drafts?: unknown } | undefined | null;
    if (Array.isArray(templates?.drafts) && templates.drafts.length > 0) return null;
    // Text written down as a page went goes into its page's copy first.
    await keepWrittenDownPageTexts(userId);
    const unsent = await listYgoRecoveryLocalEdits(userId, { unsent: true });
    const kept = new Set(unsent.filter((page) => page.updates.length > 0).map((page) => page.pageId));
    return () => forgetAccountOnDevice(userId, kept);
  } catch {
    return null;
  }
}

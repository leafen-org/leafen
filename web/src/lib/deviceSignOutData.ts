import * as Y from "yjs";
import { api } from "@/api";
import { LeafenApiError } from "@/apiTransport";
import { clearLegacyPageMutations, countLegacyPageMutations } from "@/lib/nativePageMutationLegacy";
import { forgetYgoRecovery, listYgoRecoveryLocalEdits } from "@/lib/ygoRecoveryLog";
import { forgetWrittenDownPageText, keepWrittenDownPageTexts } from "@/lib/pageTextLeaving";
import { forgetPageAccessWrittenDown } from "@/lib/pageAccessWrittenDown";
import { pageNotYetMade } from "@/lib/pagesNotYetMade";
import type { Session } from "@/types";

// What sign-out finds and removes on this device besides the outbox: page
// text edited here that the server may not have yet, page changes from
// before the outbox, and the offline copies of the pages this account opened.

function base64Bytes(value: string): Uint8Array {
  const binary = atob(value);
  return Uint8Array.from(binary, (character) => character.charCodeAt(0));
}

/** Where a page's copy edited here stands: the server holds it, lacks some of it, or can't be asked (a page this account no longer opens). */
export type PageCopyStanding = "held" | "unsent" | "unasked";

/**
 * Whether the server holds what this device's copy of a page has: a page
 * made here the server hasn't made has none of its text there, and isn't
 * asked about until it is made (apiTransport.ts); a page the server refuses
 * to be asked about — one this account no longer opens, or gone — is
 * "unasked"; any other failure to ask throws.
 */
export async function pageCopyStanding(session: Session, page: { pageId: string; updates: Uint8Array[] }): Promise<PageCopyStanding> {
  if (await pageNotYetMade(page.pageId)) return "unsent";
  let serverStateVector: Uint8Array;
  try {
    serverStateVector = base64Bytes((await api.collaborationStateVector(session, page.pageId)).stateVector);
  } catch (error) {
    if (error instanceof LeafenApiError && (error.status === 403 || error.status === 404)) return "unasked";
    throw error;
  }
  const missing = Y.decodeUpdate(Y.diffUpdate(Y.mergeUpdates(page.updates), serverStateVector));
  return missing.structs.length > 0 ? "unsent" : "held";
}

/**
 * Counts the pages whose text edits the server does not have yet, and the
 * page changes from before the outbox. A page the server cannot be asked
 * about counts, so it is never read as nothing. With `unseenOnly`,
 * a page the server was seen to hold since its last edit here is not asked
 * about again (ygoRecoveryLog.ts listYgoRecoveryLocalEdits).
 */
export async function readUnsyncedDeviceChangeCount(session: Session, { unseenOnly = false } = {}): Promise<number> {
  let count = await countLegacyPageMutations();
  // Text written down as a page went is counted with its page's copy.
  await keepWrittenDownPageTexts(session.user.id);
  for (const page of await listYgoRecoveryLocalEdits(session.user.id, { unsent: unseenOnly })) {
    if (page.updates.length === 0) continue;
    // A page this account can no longer open keeps its edits here only, and
    // one the server can't be asked about may too (2026-11-05: offline, the
    // count failed and sign-out could only say it could not tell).
    const standing = await pageCopyStanding(session, page).catch(() => "unasked" as const);
    if (standing !== "held") count += 1;
  }
  return count;
}

/** Removes the account's page copies and old page changes from this device. */
export async function forgetDevicePageCopies(userId: string): Promise<void> {
  forgetWrittenDownPageText(userId);
  forgetPageAccessWrittenDown(userId);
  await Promise.all([forgetYgoRecovery(userId), clearLegacyPageMutations()]);
}

import * as Y from "yjs";
import { LeafenApiError } from "@/apiTransport";
import { clearLegacyPageMutations, countLegacyPageMutations } from "@/lib/nativePageMutationLegacy";
import { localLockOnlineOnly } from "@/lib/localLock";
import type { NativePageMutationBrowser } from "@/lib/nativePageMutationBrowser";
import { countFilesToSend, forgetFilesToSend } from "@/lib/filesToSendStore";
import { forgetYgoRecovery, listYgoRecoveryLocalEdits, listYgoRecoveryUnsentPages } from "@/lib/ygoRecoveryLog";
import { forgetWrittenDownPageText, keepWrittenDownPageTexts, pageTextWrittenDown } from "@/lib/pageTextLeaving";
import { forgetPageAccessWrittenDown } from "@/lib/pageAccessWrittenDown";
import { pageNotYetMade } from "@/lib/pagesNotYetMade";
import { serverLacks } from "@/lib/serverTextLacks";
import { countKeptTemplateDrafts, templateDraftsLockedAway } from "@/lib/templateDraftsKept";
import type { Session } from "@/types";
import { within } from "../../../shared-web/src/withinTime";
import { diskWaitsFor } from "../../../shared-web/src/writtenHere";

// What sign-out finds and removes on this device besides the outbox: page
// text edited here that the server may not have yet, the files put in a page
// it doesn't have, page changes from before the outbox, a database template's
// changes kept here, and the offline copies of the pages this account opened.

/** What only this device holds of an account's changes: the pages with some, by ID, and how many other changes. */
export type ChangesLeavingDevice = { pages: string[]; others: number };

/** Where a page's copy edited here stands: the server holds it, lacks some of it, or can't be asked (a page this account no longer opens). */
export type PageCopyStanding = "held" | "unsent" | "unasked";

/**
 * Whether the server holds what this device's copy of a page has, its text
 * and what was deleted in it (serverTextLacks.ts): a page
 * made here the server hasn't made has none of its text there, and isn't
 * asked about until it is made (apiTransport.ts); a page the server refuses
 * to be asked about — one this account no longer opens, or gone — is
 * "unasked"; any other failure to ask throws.
 */
export async function pageCopyStanding(session: Session, page: { pageId: string; updates: Uint8Array[] }): Promise<PageCopyStanding> {
  if (await pageNotYetMade(page.pageId)) return "unsent";
  try {
    return await serverLacks(session, page.pageId, Y.mergeUpdates(page.updates)) ? "unsent" : "held";
  } catch (error) {
    if (error instanceof LeafenApiError && (error.status === 403 || error.status === 404)) return "unasked";
    throw error;
  }
}

// What this device keeps is read in milliseconds; a browser whose disk
// answers nothing, or a tab's lock never let go of, would keep whoever counts
// waiting for good — someone signing out before all. Past the wait it is
// unknown, which is never read as none.
const READ_AT_LEAST_MS = 1_000;
const readHere = <T>(reading: Promise<T>): Promise<T> => (
  within(reading, Math.max(READ_AT_LEAST_MS, diskWaitsFor()), "What this device keeps couldn't be read in time."));

// How many pages the server is asked about at once.
const PAGES_ASKED_AT_ONCE = 4;

/**
 * Counts the pages whose text edits the server does not have yet, the files
 * put in a page it doesn't have (filesToSendStore.ts), the page changes from
 * before the outbox, and the database templates with changes kept here
 * (templateDraftsKept.ts). A page the server cannot be asked
 * about counts, so it is never read as nothing. With `unseenOnly`,
 * a page the server was seen to hold since its last edit here is not asked
 * about again (ygoRecoveryLog.ts listYgoRecoveryLocalEdits). Throws where the
 * device doesn't say what it keeps in time.
 */
export async function readUnsyncedDeviceChangeCount(session: Session, { unseenOnly = false } = {}): Promise<number> {
  const { others, pages } = await readUnsyncedDeviceChanges(session, unseenOnly);
  return others + pages.length;
}

// Those changes: the pages, and how many there are beside them.
async function readUnsyncedDeviceChanges(session: Session, unseenOnly: boolean): Promise<ChangesLeavingDevice> {
  const { others, pages, refused } = await readHere(readKeptChanges(session.user.id, unseenOnly));
  const unsynced = [...refused].filter((pageId) => !pages.some((page) => page.pageId === pageId));
  for (let at = 0; at < pages.length; at += PAGES_ASKED_AT_ONCE) {
    // A page this account can no longer open keeps its edits here only, and
    // one the server can't be asked about may too (2026-11-05: offline, the
    // count failed and sign-out could only say it could not tell).
    const standings = await Promise.all(pages.slice(at, at + PAGES_ASKED_AT_ONCE)
      .map((page) => refused.has(page.pageId) ? "unsent" as const : pageCopyStanding(session, page).catch(() => "unasked" as const)));
    unsynced.push(...standings.flatMap((standing, index) => standing === "held" ? [] : [pages[at + index].pageId]));
  }
  return { others, pages: unsynced };
}

// What of the account's changes this device keeps beside the outbox, none of it asked about yet.
async function readKeptChanges(userId: string, unseenOnly: boolean) {
  const others = await countLegacyPageMutations() + await countKeptTemplateDrafts(userId) + await countFilesToSend(userId);
  // Text written down as a page went is counted with its page's copy.
  await keepWrittenDownPageTexts(userId);
  const pages = (await listYgoRecoveryLocalEdits(userId, { unsent: unseenOnly })).filter((page) => page.updates.length > 0);
  // Lines whose blocks the server refused are in the page's copy here alone, whatever the server holds of its text (ygoRecoveryRefusedBlocks.ts).
  const refused = new Set((await listYgoRecoveryUnsentPages(userId)).flatMap((page) => page.refusedBlocks ? [page.pageId] : []));
  return { others, pages, refused };
}

/**
 * Whether page text, a template's changes or files the server may lack lie
 * here behind the passphrase lock, which this tab goes on without (online
 * only): text written down as its page went, or in a copy the server wasn't
 * seen to hold since its last edit here, the templates' changes, as their
 * notes say, and the files put in a page — what is locked itself can't be
 * opened to ask.
 */
export async function lockedChangesMayWait(userId: string): Promise<boolean> {
  return localLockOnlineOnly(userId)
    && (pageTextWrittenDown(userId) || templateDraftsLockedAway(userId) || (await listYgoRecoveryUnsentPages(userId)).length > 0
      || await countFilesToSend(userId) > 0);
}

/**
 * The changes of the account only this device holds, counted before they are
 * let go with it — it signs out, or the server's data is taken anew: queued
 * changes, page text the server doesn't have yet, page changes from before
 * the queue, and database templates' changes. Throws when there may be some that can't be told, which
 * is never read as none: those behind a lock this tab goes on without
 * (2026-12-13: such a tab signed out without asking, and text written away
 * from the server, locked, was gone).
 */
export async function countChangesLeavingDevice(session: Session, outbox: Pick<NativePageMutationBrowser<unknown>, "readHeldCount">): Promise<number> {
  const queued = await readHere(outbox.readHeldCount());
  if (await readHere(lockedChangesMayWait(session.user.id))) throw new Error("Changes kept here are locked away from this tab.");
  return queued + await readUnsyncedDeviceChangeCount(session);
}

/**
 * Those changes by the page they are in, for a person to be told which: a page
 * with queued changes, or with text the server doesn't have — sent or not, as
 * a server put back to a backup lacks what it once took. Throws as the count
 * does, and where the queue doesn't say whose its changes are.
 */
export async function readChangesLeavingDevice(
  session: Session, outbox: Pick<NativePageMutationBrowser<unknown>, "readHeldCount" | "pagesWithKeptChanges">,
): Promise<ChangesLeavingDevice> {
  const queued = await readHere(outbox.readHeldCount());
  const queuedPages = queued ? await readHere(outbox.pagesWithKeptChanges()) : new Set<string>();
  if (queuedPages === "every" || await readHere(lockedChangesMayWait(session.user.id))) throw new Error("Changes kept here can't be read from this tab.");
  const unsynced = await readUnsyncedDeviceChanges(session, false);
  return { pages: [...new Set([...queuedPages, ...unsynced.pages])], others: unsynced.others + (queuedPages.size ? 0 : queued) };
}

/** Removes the account's page copies and old page changes from this device, and with `files` the files put in a page that wait for the server. */
export async function forgetDevicePageCopies(userId: string, files: boolean): Promise<void> {
  forgetWrittenDownPageText(userId);
  forgetPageAccessWrittenDown(userId);
  await Promise.all([forgetYgoRecovery(userId), clearLegacyPageMutations(), files && forgetFilesToSend(userId)]);
}

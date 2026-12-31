import { forgetDevicePageCopies, lockedChangesMayWait } from "@/lib/deviceSignOutData";
import { localLockOnlineOnly } from "@/lib/localLock";
import { countLegacyPageMutations } from "@/lib/nativePageMutationLegacy";
import { forgetYgoRecoveryPage, listYgoRecoveryUnsentPages, ygoRecoveryRange } from "@/lib/ygoRecoveryLog";
import { NATIVE_OFFLINE_YGO_STORE, withNativeOfflineLegacyDatabase } from "@/lib/nativeOfflineLegacySchema";
import { forgetWrittenDownPageText, keepWrittenDownPageTexts, pageTextWrittenDown } from "@/lib/pageTextLeaving";
import { forgetPageAccessWrittenDown } from "@/lib/pageAccessWrittenDown";
import { localFirstProductCache as recordCache } from "@/lib/localFirstProductCache";
import { logProductError } from "@/lib/safeErrorLog";
import { countKeptTemplateDrafts, forgetTemplateDrafts, templateDraftsLockedAway } from "@/lib/templateDraftsKept";
import { loadSession, otherSessions, signInsUnread } from "@/lib/authSessionStore";
import { forgetKeptTeamspaces } from "@/lib/workspaceTeamspaces";
import { forgetKeptByServices, letGoOfEndedSignIns } from "../../../shared-web/src/keptByServices";
import { accountsLeftHere, letAccountGo } from "../../../shared-web/src/leavingAccounts";
import { forgetHtmlKept } from "@/lib/htmlFrameKept";
import { forgetInTabs } from "@/lib/windowTab";
import { changesLetGo } from "../../../shared-web/src/changesLetGo";
import { OUTBOX_DATABASE_BOUNDS, unopenedOutbox } from "@/lib/outboxUnopened";
import { serverScopedName } from "@/lib/serverOrigin";
import { openTypedDrafts } from "@/lib/typedDrafts";
import { openFilesToSend } from "@/lib/filesToSendStore";

// What this device keeps of an account once its sign-in ends: a sign-out by
// hand and one the server made — the device signed out from another, the
// sign-in expired — leave the device alike, through forgetAccountOnDevice.
// Only the second can ask neither the person nor the server what to keep:
// it keeps what may still have to be sent (endedSignInLeaves). What the
// services beside the pages keep here goes the same two ways, by the one list
// of it every app shares (shared-web/src/keptByServices.ts).

// The account's page copies here but those named, whose edits wait to be sent; with a sign-out by hand (none named, not
// even as an empty set) the files put in a page that wait for the server go too, and what HTML files keep, which is no
// copy of anything: a server restored takes its pages' copies off, and leaves that.
async function forgetPageCopiesBut(userId: string, kept?: ReadonlySet<string>): Promise<void> {
  if (!kept) {
    await Promise.all([forgetDevicePageCopies(userId, true), forgetHtmlKept(userId)]);
    return;
  }
  if (!kept.size) return forgetDevicePageCopies(userId, false);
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
 * Removes what this device keeps of the account, as a sign-out by hand or
 * its deletion does: its records, the teamspaces it read, its page copies with the old page changes
 * and what the services keep of it. With `keptPages`, as a sign-in the
 * server ended does: the copies of the pages named, which hold edits still to
 * send, stay, as do the files put in a page that wait for the server, sent
 * once they sign in again, and the services' go as that sign-in's do
 * (letGoOfEndedSignInsInServices). Done once all of it has gone; what a
 * browser that doesn't answer keeps after a sign-out by hand goes as the next
 * page starts (forgetCopiesLeftHere).
 */
export function forgetAccountOnDevice(userId: string, keptPages?: ReadonlySet<string>): Promise<void> {
  const services = keptPages ? Promise.resolve() : forgetKeptByServices(userId).catch((error) => {
    logProductError("warn", "outbox.persistence", error, { causeStage: "outbox.signOutForgetServices" });
  });
  // By hand, or the account deleted: what its tabs in the app's window keep goes too, which stays after any other end.
  if (!keptPages) void forgetInTabs(userId).catch((error) => {
    logProductError("warn", "outbox.persistence", error, { causeStage: "outbox.signOutForgetServices" });
  });
  forgetTemplateDrafts(userId);
  forgetKeptTeamspaces(userId);
  const copies = keptPages ? forgetCopies(userId, keptPages).then(() => undefined) : letAccountGo(userId, "pages", () => forgetCopies(userId));
  return Promise.all([services, copies]).then(() => undefined);
}

// Its records and its page copies: whether they went.
async function forgetCopies(userId: string, keptPages?: ReadonlySet<string>): Promise<boolean> {
  const gone = await Promise.all([
    recordCache.clear(userId).then(() => true, () => false),
    // A shared device keeps no copy of the signed-out account's pages.
    forgetPageCopiesBut(userId, keptPages).then(() => true, (error: unknown) => {
      logProductError("warn", "outbox.persistence", error, { causeStage: "outbox.signOutForget" });
      return false;
    }),
  ]);
  return gone.every(Boolean);
}

/** Tries again, as the app starts, what sign-outs by hand left here of the pages of accounts not signed in now (shared-web leavingAccounts.ts). */
export function forgetCopiesLeftHere(): void {
  takeOffChangesLetGo();
  // Who is signed in isn't known yet: the next start tries.
  if (signInsUnread()) return;
  for (const userId of accountsLeftHere("pages", accountsSignedIn())) void letAccountGo(userId, "pages", () => forgetCopies(userId));
}

// Opens, as the app starts, the stores that still have what someone let go of as they signed out, which take it off as
// they open (shared-web changesLetGo.ts): an account's own stores are opened by nothing else till it signs in again.
function takeOffChangesLetGo(): void {
  const here = serverScopedName(""), failed = (error: unknown) => logProductError("warn", "outbox.persistence", error, { causeStage: "outbox.signOutDiscard" });
  for (const { user, upTo, scope } of changesLetGo("changes")) {
    if (scope === here) void unopenedOutbox({ bounds: OUTBOX_DATABASE_BOUNDS, scope, userId: user }).clear(upTo).catch(failed);
  }
  for (const { user, scope } of changesLetGo("typed")) if (scope === here) openTypedDrafts(user).openAhead();
  if (changesLetGo("text").length || changesLetGo("older").length) void withNativeOfflineLegacyDatabase(async () => undefined).catch(failed);
  if (changesLetGo("files").length) void openFilesToSend().catch(failed);
}

const accountsSignedIn = () => [loadSession(), ...otherSessions()].flatMap((held) => held ? [held.user.id] : []);

/**
 * Lets go of what the services keep here of accounts no longer signed in in
 * this browser, but what they changed and haven't sent: asked as the app
 * opens and as who is signed in changes, so a sign-in that ended while a
 * service's screen was the one open counts too.
 */
export function letGoOfEndedSignInsInServices(): void {
  void letGoOfEndedSignIns(accountsSignedIn()).catch((error) => {
    logProductError("warn", "outbox.persistence", error, { causeStage: "outbox.endedSignInServices" });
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

/**
 * Whether changes of the account lie here behind the passphrase lock this
 * tab goes on without (online only): it can neither send them nor take them
 * along to another address. What can't be told counts as some.
 */
export async function changesLockedAway(userId: string): Promise<boolean> {
  if (!localLockOnlineOnly(userId)) return false;
  // The outbox says it keeps some by not being told (NativePageMutationBrowser.readHeldCount).
  const queued = outboxes.get(userId)?.().then((count) => count > 0, () => true) ?? false;
  return await lockedChangesMayWait(userId).catch(() => true) || await queued;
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
export function endedSignInLeaves(userId: string): Promise<(() => Promise<void>) | null> {
  return Promise.race([readLeaves(userId), new Promise<null>((resolve) => { window.setTimeout(() => resolve(null), LEAVES_READ_MS); })]);
}

/**
 * What this address keeps of an account whose tab went on at the server's
 * new address (addressCarry.ts), once all it held was sent there: its copies
 * go as a sign-in the server ended leaves them, but the pages whose text the
 * server wasn't seen to take, and everything when any of it can't be read.
 * The sign-in stays, for a return to this address. Done once all of it has
 * gone: the tab leaves the address right after.
 */
export async function forgetCopiesLeftBehind(userId: string): Promise<void> {
  const leave = await endedSignInLeaves(userId);
  if (leave) await leave();
}

async function readLeaves(userId: string): Promise<(() => Promise<void>) | null> {
  const outbox = outboxes.get(userId);
  if (!outbox) return null;
  try {
    if (await outbox() > 0 || await countLegacyPageMutations() > 0 || await countKeptTemplateDrafts(userId) > 0) return null;
    // Text written down as a page went goes into its page's copy first.
    await keepWrittenDownPageTexts(userId);
    // Locked away from this tab (online only), it stays written down, and everything with it.
    if (localLockOnlineOnly(userId) && pageTextWrittenDown(userId) || templateDraftsLockedAway(userId)) return null;
    const kept = new Set((await listYgoRecoveryUnsentPages(userId)).map((page) => page.pageId));
    return () => forgetAccountOnDevice(userId, kept);
  } catch {
    return null;
  }
}

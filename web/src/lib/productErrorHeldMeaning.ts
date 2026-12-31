import i18next from "i18next";
import { administratorErrorCodes } from "@/administratorWire.generated";
import { databaseRowPageErrorCodes } from "@/databaseRowPageWire.generated";
import { graphWireErrorCodes } from "@/contentGraphWire.generated";
import { errorField } from "@/lib/errorField";
import { heldBackRefusal, isPageBusyRefusal, movedAwayRefusal, pageBusyNoticeKey } from "@/lib/pageBusy";
import type { ProductErrorMeaning } from "@/lib/productErrorMeaningCatalog";
import { productErrorText } from "@/lib/productErrorText";
import { workspaceMembershipErrorCodes } from "@/workspaceMembershipWire.generated";
import { workspaceSearchErrorCodes } from "@/workspaceSearchWire.generated";

// A change refused until someone acts on what it changes — restores it from
// the trash, or unlocks it — or on this device's copies, said as that and
// what to do, by the refusal's code, at both places product error words are
// made: the product's error presentation and the line of a screen that says
// a failure itself (lib/settingsErrors.ts). The codes: a page in the trash or
// under one (LEAFEN_PAGE_IN_TRASH); a database item itself in the trash — its
// values, lock, sharing, details, body or files (LEAFEN_DATABASE_ROW_PAGE_IN_TRASH,
// 2026-11-30: read as a conflict, "a newer state prevented it", it never said
// to restore the item); a page's lock; a database's, which tells whoever
// can't unlock it who can, so they know whom to ask (the server's
// lock_refusal.go); and a server restored since this device's copies, which
// takes no write of this device's until its person reloads from the server
// (lib/dataEpoch.ts) — refused here before it goes or by the server, on every
// screen it leads there, never as a failure to wait out (2026-12-02: a join
// by an invite link refused so lost its card for "try again in a moment",
// which never helped). And a page's lock, archive, move or trash kept on this
// device that came after someone changed the same elsewhere
// (pageStateMade.ts): the later change stands, and this one goes, said so —
// as a database view's settings changed or the view deleted elsewhere since
// its screen read it (the server's view merge), whose screen reads it again,
// and a database item deleted for good elsewhere, or closed to the person,
// since its screen read it (LEAFEN_DATABASE_ROW_PAGE_NOT_FOUND): a change of
// it isn't what makes it again (the server's content_graph_row_place.go).
// And a block turned into another kind that would lose what it holds — a
// synced block's copies, a file, a database — which this app offers nowhere
// (blockTurnRule.ts), asked by an earlier one or kept on the device from then
// (the server's content_graph_block_turns.go).
// And a change in a workspace moved to another server, or on its way there
// (the server's workspace_moved_answer.go), which takes it there.
// And a change of a database property, or a button's step that uses one, whose
// values the person may not see or change (the server's database_property_access.go).
// Any other code is the caller's.
export type HeldRefusalClass =
  | "page-in-trash"
  | "database-item-in-trash"
  | "page-lock-changed"
  | "page-archive-changed"
  | "page-place-changed"
  | "page-trash-changed"
  | "view-changed"
  | "database-item-gone"
  | "page-locked"
  | "database-locked"
  | "database-locked-not-unlockable"
  | "server-restored"
  | "workspace-moved"
  | "workspace-moving"
  | "block-kind-kept"
  | "property-closed";

const CODES: Record<string, HeldRefusalClass> = {
  LEAFEN_PAGE_IN_TRASH: "page-in-trash",
  [databaseRowPageErrorCodes.inTrash]: "database-item-in-trash",
  [workspaceSearchErrorCodes.pageLockChanged]: "page-lock-changed",
  [workspaceSearchErrorCodes.pageArchiveChanged]: "page-archive-changed",
  [workspaceSearchErrorCodes.pagePlaceChanged]: "page-place-changed",
  [workspaceSearchErrorCodes.pageTrashChanged]: "page-trash-changed",
  [graphWireErrorCodes.viewConflict]: "view-changed",
  [databaseRowPageErrorCodes.notFound]: "database-item-gone",
  LEAFEN_PAGE_LOCKED: "page-locked",
  LEAFEN_DATABASE_LOCKED: "database-locked",
  LEAFEN_DATABASE_LOCKED_NOT_UNLOCKABLE: "database-locked-not-unlockable",
  [workspaceMembershipErrorCodes.dataEpochChanged]: "server-restored",
  LEAFEN_WORKSPACE_MOVED: "workspace-moved",
  LEAFEN_WORKSPACE_MOVING: "workspace-moving",
  [graphWireErrorCodes.blockKindKept]: "block-kind-kept",
  [graphWireErrorCodes.propertyAccessDenied]: "property-closed",
};

export function heldRefusalClass(code: string): HeldRefusalClass | null {
  return CODES[code] ?? null;
}

// Each reason's cause, what to do, and when trying again helps — and, for
// a restored server, what became of the change: kept here, unsent.
const MEANINGS: Record<HeldRefusalClass, readonly [string, string, string, string?]> = {
  "page-in-trash": ["pageInTrashCantChange", "restorePageThenTryAgain", "tryAgainOnceRestored"],
  "database-item-in-trash": ["databaseItemInTrashCantChange", "restoreDatabaseItemThenTryAgain", "tryAgainOnceDatabaseItemRestored"],
  "page-lock-changed": ["lockChangedSince", "changeAgainAsItStands", "tryAgainAsItStands"],
  "page-archive-changed": ["archiveChangedSince", "changeAgainAsItStands", "tryAgainAsItStands"],
  "page-place-changed": ["placeChangedSince", "changeAgainAsItStands", "tryAgainAsItStands"],
  "page-trash-changed": ["trashChangedSince", "changeAgainAsItStands", "tryAgainAsItStands"],
  "view-changed": ["viewChangedSince", "changeAgainAsItStands", "tryAgainAsItStands"],
  "database-item-gone": ["databaseItemGoneSince", "changeAgainAsItStands", "tryAgainAsItStands"],
  "page-locked": ["pageIsLocked", "unlockPageThenTryAgain", "safeToRetryAfterUnlocking"],
  "database-locked": ["databaseIsLocked", "unlockDatabaseThenTryAgain", "safeToRetryAfterDatabaseUnlocked"],
  "database-locked-not-unlockable": ["databaseIsLocked", "databaseEditorsCanUnlock", "safeToRetryAfterDatabaseUnlocked"],
  "server-restored": ["serverRestoredSinceDeviceCopies", "takeServerContentAnew", "retryAfterTakingContentAnew", "changeKeptOnThisDeviceOnly"],
  "workspace-moved": ["workspaceMovedElsewhere", "doItOnNewServer", "serverDataMovedNoRetry"],
  "workspace-moving": ["workspaceMovingElsewhere", "doItOnceWorkspaceMoved", "serverDataMovedNoRetry"],
  "block-kind-kept": ["blockKindKept", "addBlockBelowInstead", "sameTurnIsRefusedAgain", "pageKeepsWhatItHadBefore"],
  "property-closed": ["propertyClosedToYou", "askForPropertyAccess", "tryAgainOncePropertyOpened"],
};

export function heldRefusalMeaning(
  classification: string,
  operation: string,
  deniedEffect: string,
): ProductErrorMeaning | null {
  const keys = MEANINGS[classification as HeldRefusalClass];
  if (!keys) return null;
  const [cause, nextAction, retry, effect] = keys;
  const say = (key: string) => productErrorText(`meanings.${key}`);
  return {
    cause: say(cause), effect: effect ? say(effect) : deniedEffect, known: true, nextAction: say(nextAction), operation, retry: say(retry),
    retryDisposition: "safe-after-action",
  };
}

// A change the server takes none of now (changesElsewhere.ts): why, and where
// or when to make it.
const ELSEWHERE: Record<string, readonly [string, string]> = {
  [administratorErrorCodes.serverMoved]: ["serverDataMovedElsewhere", "doItOnNewServer"],
  [administratorErrorCodes.serverStandby]: ["serverIsStandby", "doItOnPrimary"],
  [administratorErrorCodes.serverPaused]: ["serverTakesNoChangesNow", "waitMomentBeforeTryingAgain"],
};

/** What a trash, lock or restored server refusal's code means, or a server's that takes no changes here, as a screen's own failure line says it (lib/settingsErrors.ts), or null for any other code. */
export function heldRefusalText(code: unknown): string | null {
  const elsewhere = typeof code === "string" ? ELSEWHERE[code] : undefined;
  if (elsewhere) return elsewhere.map((key) => productErrorText(`meanings.${key}`)).join(" ");
  const meaning = typeof code === "string" ? heldRefusalMeaning(CODES[code] ?? "", "", "") : null;
  return meaning ? `${meaning.cause} ${meaning.nextAction}` : null;
}

/** What is said of a change refused because the same was changed elsewhere after it was made (pageStateMade.ts), or "" for any other failure. */
export function laterChangeStandsText(error: unknown): string {
  const code = errorField(error, "code"), held = typeof code === "string" ? CODES[code] : undefined;
  return held?.endsWith("-changed") ? heldRefusalText(code) ?? "" : "";
}

/**
 * Why a change was refused on a page a move stuck on its way back holds
 * (lib/pageBusy.ts heldBackRefusal) — why, that nothing is lost, and what frees
 * it —, or "" for any other failure. Unlike any other hold it lasts for hours,
 * so every screen that says its own failure says this instead. So does a page
 * whose workspace moved to another server, for good.
 */
export function heldBackText(error: unknown): string {
  const reason = heldBackRefusal(error) ?? (isPageBusyRefusal(error) && movedAwayRefusal(error) ? "workspaceMoved" : null);
  return reason ? i18next.t(pageBusyNoticeKey(reason)) : "";
}

/**
 * Why a change was refused till what it changes is restored or unlocked, or
 * a move stuck on its way back lets its page go (heldBackText), or
 * this device's copies taken anew from a restored server, or since the server
 * takes none (it moved, is a standby, or waits) — by its code, or a
 * 423 that isn't a page an operation holds for a while (a lock's,
 * lib/pageBusy.ts) — or "" for any other failure: a screen that says its own
 * failure (a database item's values, lock or look) says this instead.
 */
export function heldRefusalReason(error: unknown): string {
  const said = heldBackText(error) || heldRefusalText(errorField(error, "code"));
  if (said) return said;
  return errorField(error, "status") === 423 && !isPageBusyRefusal(error) ? heldRefusalText("LEAFEN_PAGE_LOCKED") ?? "" : "";
}

/**
 * Whether a failure is one of the refusals heldRefusalReason says: foreseen,
 * and said to its person as what to do, it is no fault of the product's
 * (productErrorPresentation logs it as a warning, not an error).
 */
export function isHeldRefusal(error: unknown): boolean {
  if (heldBackText(error)) return true;
  const code = errorField(error, "code");
  if (typeof code === "string" && (Object.hasOwn(CODES, code) || Object.hasOwn(ELSEWHERE, code))) return true;
  return errorField(error, "status") === 423 && !isPageBusyRefusal(error);
}

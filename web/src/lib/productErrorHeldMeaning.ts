import { databaseRowPageErrorCodes } from "@/databaseRowPageWire.generated";
import { errorField } from "@/lib/errorField";
import { isPageBusyRefusal } from "@/lib/pageBusy";
import type { ProductErrorMeaning } from "@/lib/productErrorMeaningCatalog";
import { productErrorText } from "@/lib/productErrorText";
import { workspaceMembershipErrorCodes } from "@/workspaceMembershipWire.generated";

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
// which never helped). Any other code is the caller's.
export type HeldRefusalClass =
  | "page-in-trash"
  | "database-item-in-trash"
  | "page-locked"
  | "database-locked"
  | "database-locked-not-unlockable"
  | "server-restored";

const CODES: Record<string, HeldRefusalClass> = {
  LEAFEN_PAGE_IN_TRASH: "page-in-trash",
  [databaseRowPageErrorCodes.inTrash]: "database-item-in-trash",
  LEAFEN_PAGE_LOCKED: "page-locked",
  LEAFEN_DATABASE_LOCKED: "database-locked",
  LEAFEN_DATABASE_LOCKED_NOT_UNLOCKABLE: "database-locked-not-unlockable",
  [workspaceMembershipErrorCodes.dataEpochChanged]: "server-restored",
};

export function heldRefusalClass(code: string): HeldRefusalClass | null {
  return CODES[code] ?? null;
}

// Each reason's cause, what to do, and when trying again helps — and, for
// a restored server, what became of the change: kept here, unsent.
const MEANINGS: Record<HeldRefusalClass, readonly [string, string, string, string?]> = {
  "page-in-trash": ["pageInTrashCantChange", "restorePageThenTryAgain", "tryAgainOnceRestored"],
  "database-item-in-trash": ["databaseItemInTrashCantChange", "restoreDatabaseItemThenTryAgain", "tryAgainOnceDatabaseItemRestored"],
  "page-locked": ["pageIsLocked", "unlockPageThenTryAgain", "safeToRetryAfterUnlocking"],
  "database-locked": ["databaseIsLocked", "unlockDatabaseThenTryAgain", "safeToRetryAfterDatabaseUnlocked"],
  "database-locked-not-unlockable": ["databaseIsLocked", "databaseEditorsCanUnlock", "safeToRetryAfterDatabaseUnlocked"],
  "server-restored": ["serverRestoredSinceDeviceCopies", "takeServerContentAnew", "retryAfterTakingContentAnew", "changeKeptOnThisDeviceOnly"],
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

/** What a trash, lock or restored server refusal's code means, as a screen's own failure line says it (lib/settingsErrors.ts), or null for any other code. */
export function heldRefusalText(code: unknown): string | null {
  const meaning = typeof code === "string" ? heldRefusalMeaning(CODES[code] ?? "", "", "") : null;
  return meaning ? `${meaning.cause} ${meaning.nextAction}` : null;
}

/**
 * Why a change was refused till what it changes is restored or unlocked, or
 * this device's copies taken anew from a restored server — by its code, or a
 * 423 that isn't a page an operation holds for a while (a lock's,
 * lib/pageBusy.ts) — or "" for any other failure: a screen that says its own
 * failure (a database item's values, lock or look) says this instead.
 */
export function heldRefusalReason(error: unknown): string {
  const said = heldRefusalText(errorField(error, "code"));
  if (said) return said;
  return errorField(error, "status") === 423 && !isPageBusyRefusal(error) ? heldRefusalText("LEAFEN_PAGE_LOCKED") ?? "" : "";
}

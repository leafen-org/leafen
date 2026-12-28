import { blockMoveErrorCodes } from "@/blockMoveWire.generated";
import { databaseRowPageErrorCodes } from "@/databaseRowPageWire.generated";
import type { ProductErrorMeaning } from "@/lib/productErrorMeaningCatalog";
import { productErrorText } from "@/lib/productErrorText";

// Why a move was refused, said by its reason: a page goes into a database,
// and a database's page out of it or into another, only for someone with
// full access to it who edits where it goes — and no value in it they may not
// edit; nothing moves into, or links to, another workspace — a
// row into its database, a page under its page, a relation, a linked view —
// but a whole page, by Move to's workspace choice (2026-11-26, the server's
// LEAFEN_OTHER_WORKSPACE, other_workspace_refusal.go); nothing goes to a page,
// or into a database, the person may only view or comment on — blocks moved
// or copied there, pages and database items moved under it or into it — said
// as that, on every screen that sends something there (the server's
// destination_read_only_refusal.go), not as the general "no permission".
export type MoveRefusalClass = "row-move-denied" | "row-move-uneditable" | "other-workspace" | "destination-read-only";

export const otherWorkspaceRefusalCode = "LEAFEN_OTHER_WORKSPACE";

export function moveRefusalClass(code: string): MoveRefusalClass | null {
  if (code === databaseRowPageErrorCodes.moveDenied) return "row-move-denied";
  if (code === databaseRowPageErrorCodes.moveUneditable) return "row-move-uneditable";
  if (code === otherWorkspaceRefusalCode) return "other-workspace";
  if (code === blockMoveErrorCodes.destinationReadOnly) return "destination-read-only";
  return null;
}

// Each reason's cause, what to do, and when trying again helps.
const MEANINGS: Record<MoveRefusalClass, readonly [string, string, string]> = {
  "row-move-denied": ["rowMoveNeedsFullAccess", "askFullAccessHolderToMoveIt", "rowMoveRefusedUntilAccess"],
  "row-move-uneditable": ["rowMoveHoldsUneditable", "askForPropertyAccess", "tryAgainOncePropertyOpened"],
  "other-workspace": ["otherWorkspaceCantMoveOrLink", "makeItAnewInThatWorkspace", "otherWorkspaceRefusedAgain"],
  "destination-read-only": ["destinationReadOnly", "chooseEditablePlaceOrAskEdit", "destinationReadOnlyRefusedAgain"],
};

export function moveRefusalMeaning(
  classification: string,
  operation: string,
  deniedEffect: string,
): ProductErrorMeaning | null {
  const keys = MEANINGS[classification as MoveRefusalClass];
  if (!keys) return null;
  const [cause, nextAction, retry] = keys.map((key) => productErrorText(`meanings.${key}`));
  return {
    cause, effect: deniedEffect, known: true, nextAction, operation, retry,
    retryDisposition: "safe-after-action",
  };
}

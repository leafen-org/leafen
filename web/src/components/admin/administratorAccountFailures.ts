import { LeafenApiError } from "../../apiTransport";
import { administratorErrorCodes } from "../../administratorWire.generated";
import { authErrorCodes } from "@/authWire.generated";
import { i18next } from "@/i18n";
import { errorField } from "@/lib/errorField";
import { userFailureText } from "@/lib/settingsErrors";

// A refused or unreachable request reads as the failed action, with the
// diagnostic reference only of a failure no one foresaw. A device code an
// account's organization doesn't allow says so from the administrator's
// side, with the way that works (it read "couldn't complete the action").
export function accountError(cause: unknown, fallback: string, referenceLabel: string) {
  if (errorField(cause, "code") === authErrorCodes.deviceSignInRestricted) return i18next.t("serverConsole:users.deviceCodeRestricted");
  return userFailureText(cause, fallback, referenceLabel);
}

/**
 * The server refused a change made to an account as this screen last read
 * it: another administrator, an agent or a step it left changed the account
 * meanwhile. The screen reads the list again and says so,
 * rather than that the action failed.
 */
export function accountChangedMeanwhile(cause: unknown) {
  return cause instanceof LeafenApiError && cause.code === administratorErrorCodes.administratorAccountRevisionConflict;
}

// Who is an administrator, and the owner's own account, are the server
// owner's (internal/app/administrator_account_role.go): a refusal for it
// says so, and tells the screen that who the owner is may have changed.
const serverOwnerRefusals = new Set<string>([
  administratorErrorCodes.administratorServerOwnerOnly,
  administratorErrorCodes.administratorAccountServerOwner,
  administratorErrorCodes.administratorServerOwnerNeedsAdministrator,
]);

export function serverOwnerRefusal(cause: unknown) {
  return cause instanceof LeafenApiError && serverOwnerRefusals.has(String(cause.code));
}

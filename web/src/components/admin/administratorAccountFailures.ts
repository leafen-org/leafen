import { LeafenApiError } from "../../apiTransport";
import { administratorErrorCodes } from "../../administratorWire.generated";
import { authErrorCodes } from "@/authWire.generated";
import { i18next } from "@/i18n";
import { errorField } from "@/lib/errorField";
import { userFailureText } from "@/lib/settingsErrors";
import type { useProductToast } from "@/lib/productToast";
import { keepingServiceName, keptAccountPlace, keptAccountWords, refusalKeeping } from "@/lib/accountKeepingWords";

// A refused or unreachable request reads as the failed action, with the
// diagnostic reference only of a failure no one foresaw. A device code an
// account's organization doesn't allow says so from the administrator's
// side, with the way that works (it read "couldn't complete the action").
export function accountError(cause: unknown, fallback: string, referenceLabel: string) {
  if (errorField(cause, "code") === authErrorCodes.deviceSignInRestricted) return i18next.t("serverConsole:users.deviceCodeRestricted");
  // An account a service keeps: which one, why, and what it says (internal/app/service_account_deletion.go).
  const keeping = refusalKeeping(cause);
  if (keeping) return keptAccountWords(keeping);
  return userFailureText(cause, fallback, referenceLabel);
}

/**
 * An account deletion a service keeps from going ahead, said with a way to
 * where the service hands on what keeps it, when it names one: whether it
 * was said so. Any other failure is said by its words alone (accountError).
 */
export function noticeKeptAccount(cause: unknown, notify: ReturnType<typeof useProductToast>["notify"]) {
  const keeping = refusalKeeping(cause), place = keeping ? keptAccountPlace(keeping) : "";
  if (!keeping || !place) return false;
  notify(keptAccountWords(keeping), "error", {
    label: i18next.t("serverConsole:users.deleteKeptOpen", { service: keepingServiceName(keeping) }),
    icon: "none",
    onClick: () => window.location.assign(place),
  });
  return true;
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

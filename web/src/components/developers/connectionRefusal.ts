import type { TFunction } from "i18next";
import { eventWebhookErrorCodes } from "@/eventWebhookWire.generated";
import { errorField } from "@/lib/errorField";
import { serverComputerContext } from "@/lib/serverComputer";
import { settingsErrorMessage } from "@/lib/settingsErrors";

// Why a connection's change was refused, by the cause the server names
// (notion_internal_connection_requests.go): text that is no key, pasted as a
// signing key, read "couldn't change the app" (2026-12-23).
const CAUSES: Record<string, string> = {
  signingKeyUnreadable: "developerTools.internal.refused.signingKeyUnreadable",
  signingKeyPrivate: "developerTools.internal.refused.signingKeyPrivate",
  signingKeyKind: "developerTools.internal.refused.signingKeyKind",
  signingKeyAdded: "developerTools.internal.refused.signingKeyAdded",
  signingKeyRevoked: "developerTools.internal.refused.signingKeyRevoked",
  signingKeyIDUsed: "developerTools.internal.refused.signingKeyIDUsed",
  signingKeysFull: "developerTools.internal.refused.signingKeysFull",
  connectionsFull: "developerTools.internal.refused.connectionsFull",
  ownersFull: "developerTools.internal.refused.ownersFull",
  webhooksFull: "developerTools.internal.refused.webhooksFull",
};

/** A connection's refused or failed change in the reader's words: its reason, else what settings say of it. */
export function connectionErrorMessage(failure: unknown, t: TFunction<["workspaceSettingsDialog", "common"]>, readsAgain = false): string {
  const cause = errorField(failure, "causeKey"), code = errorField(failure, "code");
  if (typeof cause === "string" && Object.hasOwn(CAUSES, cause)) return t(CAUSES[cause] as "appFailed");
  if (code === eventWebhookErrorCodes.addressNotPublic) return t("webhookAddressNotPublic", { context: serverComputerContext() });
  if (code === eventWebhookErrorCodes.addressInvalid) return t("webhookAddressInvalid");
  return settingsErrorMessage(failure, t("appFailed"), readsAgain);
}

import { i18next } from "@/i18n";
import { enterpriseDLPErrorCodes } from "@/enterpriseDLPWire.generated";
import { organizationErrorCodes } from "@/organizationWire.generated";
import { dlpWriteRefusal } from "@/lib/settingsErrors";
import { isRefusedForNow } from "@/lib/serverBusy";
import { serverDiskRefusalText } from "@/lib/serverDiskRefusal";
import { errorField } from "@/lib/errorField";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";

/** The server's refusal of a request past its limit for now (request_limits.go, form_respondent_pace.go). */
const RATE_LIMITED_CODE = "LEAFEN_RATE_LIMITED";

/**
 * Why the server refused an upload, in the person's words, when it said why:
 * the organization's storage limit is reached, its usage is being counted
 * again, its DLP policy blocks the file, the server's disk is too full or
 * too small for it (lib/serverDiskRefusal.ts), the server was too busy for
 * it, asked again long enough (lib/serverBusy.ts), it came past the
 * server's limit of requests for now (a form's files too, 2026-12-05: a
 * public form's photo refused so read only "couldn't upload"), or what it goes to is in
 * the trash or locked, or the server restored since this device's copies
 * (productErrorHeldMeaning.ts) — or null for any other failure,
 * which keeps the place's own message (2026-10-16: an upload past the
 * organization's storage limit read only "couldn't upload").
 */
export function uploadRefusalReason(error: unknown): string | null {
  const code = errorField(error, "code");
  if (code === organizationErrorCodes.storageLimitExceeded) return i18next.t("settingsErrors:backend.organizationStorageLimitExceeded");
  if (code === organizationErrorCodes.storageReconciliationPending) return i18next.t("settingsErrors:backend.organizationStorageRecounting");
  if (code === enterpriseDLPErrorCodes.policyBlocked) return dlpWriteRefusal(error);
  const disk = serverDiskRefusalText(error);
  if (disk !== null) return disk;
  if (isRefusedForNow(error)) return i18next.t("common:serverBusy");
  if (code === RATE_LIMITED_CODE || errorField(error, "status") === 429) return i18next.t("settingsErrors:rateLimited");
  return heldRefusalReason(error) || null;
}

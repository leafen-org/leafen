import type { AccountDeletionBlocker, AccountDeletionKeeping } from "@/authWire.generated";
import { i18next } from "@/i18n";
import { errorField } from "@/lib/errorField";
import { joinSentences } from "@/lib/sentenceGap";

// An account a service beside the pages keeps from being deleted, in the
// words of whoever deletes it: the service by name, why — a seat the person
// holds there, items they own there, or a hold that names them — and where
// the service hands those items on, as the server says it in the deletion's
// preview and in the refusal's body (internal/app/service_account_deletion.go).
// One an administrator turned off is said to be off, for what keeps the
// account is handed on once it is on; one that couldn't say what it keeps
// is said so.

/**
 * The service as the screens name it: its own name in the person's language
 * where they have one, else as the server calls it.
 */
export function keepingServiceName(keeping: AccountDeletionKeeping) {
  return i18next.t(`serverConsole:serviceData.names.${keeping.service}`, { defaultValue: keeping.serviceName || keeping.service });
}

/** What a preview says keeps the account, read from its blocker where a service gave no more. */
export function previewKeeping(preview: { blocker: AccountDeletionBlocker; blockingService?: string; keeping?: AccountDeletionKeeping }) {
  return preview.keeping ?? { service: preview.blockingService ?? "", serviceName: "", blocker: preview.blocker };
}

/** Why a service keeps the person's own account, as their deletion window says it. */
export function ownKeptAccountWords(keeping: AccountDeletionKeeping) {
  const service = keepingServiceName(keeping);
  // A hold is said alike whether its service is on or off: the organization that keeps it sees to it.
  if (keeping.blocker === "service_legal_hold") return i18next.t("workspaceSettingsDialog:accountDeletionServiceLegalHold", { service });
  if (keeping.blocker === "service_unread") return i18next.t("workspaceSettingsDialog:accountDeletionServiceUnread", { service });
  const kept = keeping.count ? i18next.t("workspaceSettingsDialog:accountDeletionServiceItems", { service, count: keeping.count })
    : i18next.t("workspaceSettingsDialog:accountDeletionServiceOwnership", { service });
  return keeping.off ? joinSentences([kept, i18next.t("workspaceSettingsDialog:accountDeletionServiceOff", { service })]) : kept;
}

/** Why a service keeps someone else's account, as an administrator reads it: the server's or their organization's. */
export function keptAccountWords(keeping: AccountDeletionKeeping) {
  const service = keepingServiceName(keeping);
  if (keeping.blocker === "service_unread") return i18next.t(keeping.off ? "serverConsole:users.deleteKeptUnreadOff" : "serverConsole:users.deleteKeptUnread", { service });
  const kept = keeping.blocker === "service_legal_hold" ? i18next.t("serverConsole:users.deleteKeptLegalHold", { service })
    : keeping.count ? i18next.t("serverConsole:users.deleteKeptItems", { service, count: keeping.count })
      : i18next.t("serverConsole:users.deleteKeptByService", { service });
  return keeping.off ? joinSentences([kept, i18next.t("serverConsole:users.deleteKeptOff", { service })]) : kept;
}

/** Where the service hands on what keeps the account: an address of this server's own, "" for none. */
export function keptAccountPlace(keeping: AccountDeletionKeeping) {
  const where = keeping.where ?? "";
  return where.startsWith("/") && !where.startsWith("//") ? where : "";
}

/** The service a refusal says keeps an account, none for any other refusal. */
export function refusalKeeping(cause: unknown): AccountDeletionKeeping | undefined {
  const keeping = errorField(cause, "keeping");
  return typeof keeping === "object" && keeping !== null && typeof errorField(keeping, "service") === "string"
    ? keeping as AccountDeletionKeeping
    : undefined;
}

/**
 * Why someone else's account can't be deleted, by what keeps it, as an
 * administrator reads it — in the words Server admin's users says the same
 * refusal: a service by keptAccountWords, the server's owner and a legal
 * hold (on a workspace of theirs or on the person) as that page's refusals
 * read, the server's only administrator in the same voice, and an
 * organization holding other people's workspaces as a managed person's
 * deletion leaves it to the server's administrator.
 */
export function keptAccountBlockerWords(preview: { blocker: AccountDeletionBlocker; blockingService?: string; keeping?: AccountDeletionKeeping }) {
  switch (preview.blocker) {
    case "service_ownership":
    case "service_legal_hold":
      return keptAccountWords(previewKeeping(preview));
    case "server_owner":
      return i18next.t("settingsErrors:backend.serverOwnerAccount");
    case "legal_hold":
    case "legal_hold_custodian":
      return i18next.t("settingsErrors:backend.legalHoldKeeps");
    case "last_administrator":
      return i18next.t("serverConsole:users.deleteKeptLastAdministrator");
    default:
      return i18next.t("workspaceSettingsDialog:managedUserDeleteBlocked");
  }
}

import type { TFunction } from "i18next";
import { i18next } from "@/i18n";
import { logProductError } from "@/lib/safeErrorLog";
import { enterpriseDLPErrorCodes } from "@/enterpriseDLPWire.generated";
import { enterpriseSAMLErrorCodes } from "@/enterpriseSAMLWire.generated";
import { nativeNotionImportErrorCodes } from "@/notionImportWire.generated";
import { databaseAutomationErrorCodes } from "@/databaseAutomationWire.generated";
import { organizationErrorCodes } from "@/organizationWire.generated";
import { organizationDiscoveryErrorCodes } from "@/organizationDiscoveryWire.generated";
import { accessRequestErrorCodes } from "@/accessRequestWire.generated";
import { pageHistoryErrorCodes } from "@/pageHistoryWire.generated";
import { workspaceMembershipErrorCodes } from "@/workspaceMembershipWire.generated";
import { limitWithWait } from "./retryWait";
import { isRefusedForNow } from "./serverBusy";
import { isUncertainWrite } from "./uncertainWrites";
import { isDiagnosticReference, messageWithDiagnosticReference } from "./diagnosticTrace";
import { isSignedOutResponse } from "@/lib/signedOutResponse";
import { isPageBusyRefusal, pageBusyNoticeKey } from "./pageBusy";
import { optionRefusalText } from "./productErrorOptionMeaning";
import { databaseSourcesRefusalText } from "./databaseSourcesRefusal";
import { heldRefusalText } from "./productErrorHeldMeaning";
import { serverDiskRefusalText } from "./serverDiskRefusal";
import { errorField } from "./errorField";
import { dlpRuleRefusal } from "./dlpRuleRefusal";
import { joinSentences } from "./sentenceGap";

// Well-known backend error messages (thrown as plain Errors by
// backend/functions/workspace-mutation.ts and collaboration-mutation.ts)
// mapped to a localized-copy key. The map keys are the backend's own English
// wording and are used only for data-matching, so they stay literal.
const KNOWN_BACKEND_ERROR_KEYS: Record<string, string> = {
  "Workspace admin access required.": "workspaceAdminRequired",
  "Workspace owner access required.": "workspaceOwnerRequired",
  "Only workspace owners can assign admin.": "onlyOwnersAssignAdmin",
  "Only workspace owners can manage admins.": "onlyOwnersManageAdmins",
  "Only workspace owners can remove admins.": "onlyOwnersRemoveAdmins",
  "Workspace owners cannot be changed from member management.": "ownersCannotChangeRole",
  "Workspace owners cannot be removed.": "ownersCannotBeRemoved",
  "You cannot change your own workspace role.": "cannotChangeOwnRole",
  "You cannot remove yourself from the workspace.": "cannotRemoveSelf",
  "Only admin, member, and guest roles can be assigned.": "onlyAssignableRoles",
  "Workspace member was not found.": "memberNotFound",
  "Workspace invitation was not found.": "invitationNotFound",
  "Workspace owner transfer target must be another member.": "transferTargetMustBeMember",
  "Email is required.": "emailRequired",
  "Email is invalid.": "emailInvalid",
  "External guest invitations are disabled by organization policy.": "externalGuestDisabled",
  "Verified organization domain is required for organization members.": "verifiedDomainRequired",
  "Workspace URL is already in use.": "workspaceUrlInUse",
};

// Error codes whose reason the reader should see in their own words: a key of
// settingsErrors:backend, or another catalog's with its name before ":".
const KNOWN_BACKEND_ERROR_CODES: Record<string, string> = {
  LEAFEN_MCP_CONNECTION_CAPACITY: "mcpConnectionsFull",
  // The page is the version's already: said, not that the restore failed.
  [pageHistoryErrorCodes.restoredInPart]: "updatesPanel:versions.restoredInPart",
  // An organization group's name another of its groups has, a SCIM one too, and a workspace group's another of its groups has.
  LEAFEN_ORGANIZATION_SETTINGS_GROUP_CONFLICT: "groupNameTaken",
  LEAFEN_WORKSPACE_GROUP_NAME_TAKEN: "groupNameTaken",
  LEAFEN_WORKSPACE_GROUP_COMPANY_KEPT: "groupCompanyKept",
  // An organization that asks for a password and 2-step verification makes no device code: said, not "couldn't finish".
  LEAFEN_DEVICE_SIGN_IN_RESTRICTED: "deviceSignInRestricted",
  LEAFEN_MCP_CONNECTION_CODE_CAPACITY: "mcpConnectionCodesFull",
  LEAFEN_MCP_CONNECTION_HTTPS_REQUIRED: "mcpConnectionHttpsRequired",
  // A refusal of the organization's DLP policy says so, wherever it comes
  // from (2026-10-16: a refused comment read "try again").
  [enterpriseDLPErrorCodes.policyBlocked]: "dlpPolicyBlocked",
  LEAFEN_ORGANIZATION_STORAGE_LIMIT_EXCEEDED: "organizationStorageLimitExceeded",
  LEAFEN_LEGAL_HOLD_PREVENTS_PERMANENT_DELETE: "legalHoldKeeps",
  // A browser an agent logged in sends nothing outside for a day after the agent read what came from outside.
  LEAFEN_AGENT_WAY_OUTSIDE: "agentWayOutside",
  [organizationDiscoveryErrorCodes.tooLarge]: "workspaceSettingsDialog:enterpriseDiscoveryTooLarge",
  [organizationDiscoveryErrorCodes.sourceChanged]: "workspaceSettingsDialog:enterpriseDiscoveryWorkspaceGone",
  // Why someone wasn't invited, added or asked for, wherever that is done —
  // the add window, the share window, "@"'s invite, an invitation by name, a
  // request approved in the inbox or settings, joining by a link —: each
  // read "couldn't add the member" or "couldn't invite", with the reason the
  // server gave dropped.
  [workspaceMembershipErrorCodes.memberDeactivated]: "memberDeactivated",
  [workspaceMembershipErrorCodes.memberInvitationsFull]: "invitationsFull",
  [workspaceMembershipErrorCodes.memberAddInvalid]: "memberAddInvalid",
  [workspaceMembershipErrorCodes.memberAddDisabled]: "workspaceSettingsDialog:memberAddDisabledNotice",
  LEAFEN_EXTERNAL_WORKSPACES_DISABLED: "externalWorkspacesDisabled",
  LEAFEN_USER_NOT_FOUND: "accountGone",
  [accessRequestErrorCodes.alreadyMember]: "alreadyMember",
  [accessRequestErrorCodes.notAllowed]: "requestNotTaken",
  [accessRequestErrorCodes.guestInviteRequiresApproval]: "topBar:guestInviteNeedsApproval",
  [organizationErrorCodes.sharingSecurityBlocked]: "topBar:sharingSecurityBlocked",
  LEAFEN_ORGANIZATION_STORAGE_RECONCILIATION_PENDING: "organizationStorageRecounting",
  // Which version, and that another will do (2026-11-04: it read "couldn't change the app").
  // What an app did, undone meanwhile from another window or by someone else.
  LEAFEN_APP_RUN_TAKEN_BACK: "common:appHost.did.takenBack",
  LEAFEN_APP_REVOKED: "appVersionRevoked",
  // Someone put the app in the trash while its review stood open.
  LEAFEN_APP_IN_TRASH: "appInTrash",
  LEAFEN_APP_IN_TRASH_ASK_ADMINISTRATOR: "appInTrashAskAdministrator",
  // Which SAML setting to fix (2026-10-16: an http sign-in URL read only "check the settings").
  LEAFEN_SAML_FIELDS_REQUIRED: "samlFieldsRequired",
  LEAFEN_SAML_REQUIRED: "samlRequiredPerson",
  LEAFEN_SAML_LINKED_WORKSPACE_INVALID: "samlLinkedWorkspaceInvalid",
  LEAFEN_SAML_ISSUER_INVALID: "samlIssuerInvalid",
  LEAFEN_SAML_LOGIN_URL_NOT_HTTPS: "samlLoginUrlNotHttps",
  LEAFEN_SAML_CERTIFICATE_INVALID: "samlCertificateInvalid",
  LEAFEN_SAML_ENFORCEMENT_NEEDS_SSO: "samlEnforcementNeedsSso",
  // Which of an SSO connection's OIDC settings to fix, and who may change one that takes anyone.
  LEAFEN_ADMINISTRATOR_OIDC_ISSUER_INVALID: "serverConsole:providers.issuerRequired",
  LEAFEN_ADMINISTRATOR_OIDC_CLIENT_ID_REQUIRED: "serverConsole:providers.oidcClientIdRequired",
  LEAFEN_ADMINISTRATOR_OIDC_SECRET_REQUIRED: "serverConsole:providers.oidcSecretRequired",
  LEAFEN_ADMINISTRATOR_OIDC_SCOPES_INVALID: "serverConsole:providers.oidcScopesRequired",
  LEAFEN_AUTH_PROVIDER_UNAVAILABLE: "serverConsole:providers.issuerUnusable",
  LEAFEN_AUTH_PROVIDER_RESPONSE_INVALID: "serverConsole:providers.issuerUnusable",
  LEAFEN_SSO_OIDC_ANYONE_ADMINISTRATORS_ONLY: "workspaceSettingsDialog:ssoOidc.administratorsOnly",
  LEAFEN_SSO_OIDC_ISSUER_ADMINISTRATORS_ONLY: "workspaceSettingsDialog:ssoOidc.issuerAdministratorsOnly",
  // A change refused for the person's access says so, not that it failed
  // (2026-11-26: a refusal with its cause read "couldn't save the changes").
  LEAFEN_PERMISSION_DENIED: "permissionDenied",
  // A Notion move of what a move already brought says to run that one again,
  // not that it failed (2026-11-26: a second move made every page twice).
  [nativeNotionImportErrorCodes.migrationMovedBefore]: "notionMigrationMovedBefore",
  // A domain add that changed nothing says why: the organization has it already, or it is no domain name.
  [organizationErrorCodes.settingsDomainConflict]: "organizationDomainAdded",
  // A change made on settings another administrator, or another window, has changed since they were read. Its screen shows
  // what is saved now, and the next press is taken.
  [organizationErrorCodes.settingsConflict]: "changedElsewhere",
  [organizationErrorCodes.sharingSecurityConflict]: "changedElsewhere",
  [organizationErrorCodes.storagePolicyConflict]: "changedElsewhere",
  [workspaceMembershipErrorCodes.settingsRevisionConflict]: "changedElsewhere",
  [organizationErrorCodes.settingsDomainInvalid]: "organizationDomainInvalid",
  // So does the server's own list of them, in the words the workspace's allowed domains are asked in.
  [enterpriseSAMLErrorCodes.domainInvalid]: "workspaceSettingsDialog:allowedEmailDomainInvalid",
  [enterpriseSAMLErrorCodes.domainTaken]: "workspaceSettingsDialog:serverSSO.domainListed",
  [enterpriseSAMLErrorCodes.domainNotFound]: "workspaceSettingsDialog:serverSSO.domainGone",
  // An automation with an email step on a server whose mail isn't set up says what to do, not that it failed.
  [databaseAutomationErrorCodes.emailOff]: "automationEmailOff",
  // One that would read or set, as whoever saves it or turns it on, a property closed to them.
  [databaseAutomationErrorCodes.propertyHidden]: "databaseView:automationUsesClosed",
  // Who is an administrator, and the owner's own account, are the server owner's (internal/app/administrator_account_role.go).
  LEAFEN_ADMINISTRATOR_SERVER_OWNER_ONLY: "serverOwnerOnly",
  LEAFEN_ADMINISTRATOR_WORKSPACE_NOT_FOUND: "serviceWorkspaceGone",
  LEAFEN_ADMINISTRATOR_WORKSPACE_HEIR_REFUSED: "serviceWorkspaceHeir",
  LEAFEN_ADMINISTRATOR_WORKSPACE_OTHER_HEIRS: "serviceWorkspaceOthers",
  LEAFEN_REAUTH_REQUIRED: "reauthRequired",
  LEAFEN_ADMINISTRATOR_ACCOUNT_SERVER_OWNER: "serverOwnerAccount",
  LEAFEN_ADMINISTRATOR_SERVER_OWNER_NEEDS_ADMINISTRATOR: "serverOwnerNeedsAdministrator",
};

// A failure's fields are read as the product's error presentation reads them
// (lib/errorField.ts): one whose fields throw reads as saying nothing.
function statusCode(error: unknown) {
  const status = errorField(error, "status") ?? errorField(error, "code");
  return typeof status === "number" ? status : undefined;
}

function messageText(error: unknown) {
  if (typeof error === "string") return error;
  const message = errorField(error, "message");
  return typeof message === "string" ? message : "";
}

function isRateLimitError(error: unknown) {
  if (statusCode(error) === 429) return true;
  return /\b429\b|too many requests|rate limit/i.test(messageText(error));
}

/** An error whose message was written for the person reading it, in their language. */
export class LocalizedError extends Error {
  constructor(message: string, options?: ErrorOptions) {
    super(message, options);
    this.name = "LocalizedError";
  }
}

/** Whether the server didn't answer the request at all. */
export function isServerUnreachable(error: unknown) {
  return errorField(error, "code") === "LEAFEN_TRANSPORT_UNAVAILABLE";
}

/**
 * A failure as a person reads it: one line in their language. An error's own
 * message is the transport's English with a reference ("Leafen request
 * failed (409).", the reference going to the log where it was made) or a
 * script's, so it shows only when it was written for them (LocalizedError);
 * else the caller's line for what failed. A change the server didn't answer
 * promises to show what it holds once connected only where the caller's
 * screen reads it again then (`readsAgain`, settingsNoAnswerText); else it
 * says to try again once connected.
 */
export function userErrorText(error: unknown, fallback: string, readsAgain = false) {
  const known = knownErrorText(error, readsAgain);
  if (known !== null) return known;
  const code = errorField(error, "code");
  if (!(typeof code === "string" && code.startsWith("LEAFEN_")) && messageText(error).trim()) {
    logProductError("warn", "settings.unlocalized-backend-error", error);
  }
  return fallback || i18next.t("settingsErrors:requestFailed");
}

/** What the failure was, when it is one known to say in the reader's words. */
function knownErrorText(error: unknown, readsAgain = false): string | null {
  if (error instanceof LocalizedError) return error.message;
  const noAnswer = settingsNoAnswerText(error, i18next.t, readsAgain);
  if (noAnswer !== null) return noAnswer;
  // Refused for now — busy, short of memory — once asked again long enough: no limit of the reader's (lib/serverBusy.ts).
  if (isRefusedForNow(error)) return i18next.t("common:serverBusy");
  // A page an operation holds for a while says which, and that it takes changes once that's done (the server's page_held_refusal.go).
  if (isPageBusyRefusal(error)) {
    const holder = errorField(error, "causeKey");
    return i18next.t(pageBusyNoticeKey(typeof holder === "string" ? holder : "other"));
  }
  if (isRateLimitError(error)) {
    // A limit that named a longer wait says it, not "a moment" (lib/retryWait.ts).
    const limited = limitWithWait(errorField(error, "retryAfter"));
    return limited ? `${limited.cause} ${limited.wait}` : i18next.t("settingsErrors:rateLimited");
  }
  const code = errorField(error, "code");
  // A refused change of a column's options says why, as the product's errors say it.
  const optionRefusal = optionRefusalText(code);
  if (optionRefusal) return optionRefusal;
  // A source moved to a database that takes none of its own says where it can go instead.
  const sources = databaseSourcesRefusalText(code);
  if (sources) return sources;
  // What it changes is in the trash or locked: restore or unlock it, then try again (productErrorHeldMeaning.ts).
  const held = heldRefusalText(code);
  if (held) return held;
  // A refusal for the server's disk says which — too full or too small — and what to do, to whoever asked.
  const disk = serverDiskRefusalText(error);
  if (disk !== null) return disk;
  const dlpRule = dlpRuleRefusal(error);
  if (dlpRule) return dlpRule;
  const codeKey = typeof code === "string" ? KNOWN_BACKEND_ERROR_CODES[code] : undefined;
  if (codeKey) return i18next.t(codeKey.includes(":") ? codeKey : `settingsErrors:backend.${codeKey}`);
  const knownKey = KNOWN_BACKEND_ERROR_KEYS[messageText(error).trim()];
  return knownKey ? i18next.t(`settingsErrors:backend.${knownKey}`) : null;
}

/** What the settings window says of a request the server didn't answer. */
export type SettingsNoAnswer = { text: string; write: boolean };

const noAnswerListeners = new Set<(said: SettingsNoAnswer) => void>();

/** The settings window, while open, says what its sections' requests got no answer to. */
export function onSettingsNoAnswer(listener: (said: SettingsNoAnswer) => void) {
  noAnswerListeners.add(listener);
  return () => {
    noAnswerListeners.delete(listener);
  };
}

/**
 * A request the server didn't answer, as every settings section says it
 * (2026-11-07: five sections said it four ways, two asked to reload a list
 * or "the audit log", one line stayed after the server came back, and a
 * line put above the rows moved the switch under the pointer). While the
 * settings window is open, a change (a write that went out) is said once by
 * the window, in a notice that pushes no row, and the section shows nothing
 * (its control what the server last said); a read is said in place of what
 * it would have shown. The window reads the section again once the server
 * answers, and the words say so. Without the window, the caller says it as
 * before, and a change's words promise that read only where the caller's
 * screen does it (`readsAgain`): one that doesn't — a first setup's restore,
 * the account's first steps, and most screens outside the settings window
 * (its apps, developer and import pages, the share window's guest links and
 * page rules, a teamspace's settings) — says to try again once connected, as
 * a read's does (2026-11-30: the setup's restore promised a read it never
 * made, and most screens outside the window that say a change's failure
 * read nothing again once the server answers, so none promises it unless it
 * says it does). Null for any other failure.
 */
export function settingsNoAnswerText(error: unknown, t: TFunction = i18next.t, readsAgain = false): string | null {
  const write = isUncertainWrite(error);
  if (!write && !isServerUnreachable(error)) return null;
  if (noAnswerListeners.size === 0) {
    if (!write) return String(t("settingsErrors:serverUnreachable"));
    return String(t(readsAgain ? "settingsErrors:writeUncertain" : "settingsErrors:writeUncertainTryAgain"));
  }
  const text = String(t(write ? "settingsErrors:writeUncertain" : "settingsErrors:readUnanswered"));
  for (const listener of [...noAnswerListeners]) listener({ text, write });
  return write ? "" : text;
}

/**
 * userErrorText with the diagnostic reference only for a failure no one
 * foresaw: a server fault, a refusal with no known reason. A refusal the
 * server answered with one (a policy, a right, a value) reads as that reason
 * alone, as the product's error presentation does (2026-11-05), and so does a
 * request that never reached the server, whose log holds nothing to look up
 * by it (2026-12-22: the teamspaces' settings alone said one), and one the
 * server was too busy for (lib/serverBusy.ts), which the toasts then said twice.
 */
export function userFailureText(
  error: unknown,
  fallback: string,
  referenceLabel = i18next.t("productErrors:labels.reference"),
  readsAgain = false,
) {
  const text = userErrorText(error, fallback, readsAgain);
  // A change the settings window says has nothing here (settingsNoAnswerText).
  if (!text) return text;
  const reference = errorField(error, "reference");
  const status = statusCode(error);
  // A change whose outcome isn't known is no failure to look up: it says so
  // in the secondary colour, which only its own words carry (2026-11-06: a
  // teamspace's said it in red with a reference).
  const foreseen = isUncertainWrite(error) || isServerUnreachable(error) || isRefusedForNow(error) || (status !== undefined && status < 500 && knownErrorText(error) !== null);
  if (!isDiagnosticReference(reference) || foreseen) return text;
  return messageWithDiagnosticReference(text, reference, referenceLabel);
}

/**
 * A failure for a toast, or null when the server didn't answer: the page's
 * connection bar says so once, rather than a toast for each request.
 */
/**
 * Why the organization's DLP policy refused a write (a comment, a file, an
 * item sent), in the words the page title's refusal uses: a sensitive term,
 * and what to do about it. Settings, exports and publishing keep the general
 * sentence (dlpPolicyBlocked), where nothing was written (2026-11-05: a
 * refused comment said only that the policy blocks it).
 */
export function dlpWriteRefusal(error: unknown): string | null {
  if (errorField(error, "code") !== enterpriseDLPErrorCodes.policyBlocked) return null;
  return dlpRuleRefusal(error)
    ?? joinSentences([i18next.t("productErrors:meanings.organizationDlpBlocksOperation"), i18next.t("productErrors:meanings.takeOutTermOrAskAboutDlp")]);
}


/** userErrorText for a refused write: a DLP refusal says what dlpWriteRefusal does. */
export function writeRefusalText(error: unknown, fallback: string, readsAgain = false) {
  return dlpWriteRefusal(error) ?? userErrorText(error, fallback, readsAgain);
}

export function userErrorToast(error: unknown, fallback: string) {
  // A request answered as signed out ends the sign-in (App shows the sign-in
  // screen); what it was loading isn't said as a failure as well.
  if (isSignedOutResponse(errorField(error, "status"), errorField(error, "code"))) return null;
  return isServerUnreachable(error) ? null : userErrorText(error, fallback);
}

export function settingsErrorMessage(error: unknown, fallback: string, readsAgain = false) {
  return userErrorText(error, fallback, readsAgain);
}

/**
 * Marks a message that says a change's outcome isn't known rather than that
 * it failed: it shows in the secondary colour, not as a failure's red
 * (red only for what failed; app/globals.css).
 */
export function writeUncertainMark(text: string | null | undefined) {
  return isWriteUncertainText(text) ? { "data-write-uncertain": "" } : {};
}

/** Whether words shown are those of a change whose outcome isn't known. */
export function isWriteUncertainText(text: string | null | undefined) {
  return Boolean(text) && (text === i18next.t("settingsErrors:writeUncertain") || text === i18next.t("settingsErrors:writeUncertainTryAgain"));
}

/**
 * Whether words shown promise the screen reads again once the server answers
 * (`readsAgain`): when that read lands they are kept, and the screen shows
 * what it read in their place. A refusal's reason, or the words asking to try
 * again, are no promise and stay.
 */
export function promisesReadAgain(text: string | null | undefined) {
  return Boolean(text) && text === i18next.t("settingsErrors:writeUncertain");
}

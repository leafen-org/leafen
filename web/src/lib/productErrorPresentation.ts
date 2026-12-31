import { administratorErrorCodes } from "@/administratorWire.generated";
import { authErrorCodes } from "@/authWire.generated";
import { isSignedOutResponse } from "@/lib/signedOutResponse";
import { graphWireErrorCodes } from "@/contentGraphWire.generated";
import { databaseDataSourceErrorCodes } from "@/databaseDataSourceWire.generated";
import { enterpriseDLPErrorCodes } from "@/enterpriseDLPWire.generated";
import { fileLifecycleErrorCodes } from "@/fileLifecycleWire.generated";
import { fileTransferErrorCodes } from "@/fileTransferWire.generated";
import { formErrorCodes } from "@/formWire.generated";
import { organizationErrorCodes } from "@/organizationWire.generated";
import { workspaceExportErrorCodes } from "@/workspaceExportWire.generated";
import { workspaceImportErrorCodes } from "@/workspaceImportWire.generated";
import { isDiagnosticReference, messageWithDiagnosticReference } from "@/lib/diagnosticTrace";
import { dlpRuleRefusal } from "@/lib/dlpRuleRefusal";
import type { TFunction } from "i18next";
import { productErrorText, productErrorWords, productErrorsIn } from "@/lib/productErrorText";
import { limitWithWait } from "@/lib/retryWait";
import { LocalizedError, settingsNoAnswerText } from "@/lib/settingsErrors";
import { readerWordsPresentation } from "@/lib/productErrorReaderWords";
import {
  PRODUCT_ERROR_CONTEXTS,
  type ProductErrorContext as ProductErrorContextKey,
  type ProductErrorText as LocalizedText,
} from "@/lib/productErrorContextCatalog";
import { administratorErrorMeaning, type ProductErrorRetryDisposition } from "@/lib/productErrorMeaningCatalog";
import { withServerDiskWords } from "@/lib/serverDiskRefusal";
import { errorField } from "@/lib/errorField";
import {
  persistentWriteStorageFailureClass,
  type ProductErrorRecovery,
} from "@/lib/productErrorStorageMeaning";
import { moveRefusalClass, type MoveRefusalClass } from "@/lib/productErrorMoveMeaning";
import { optionRefusalClass, type OptionRefusalClass } from "@/lib/productErrorOptionMeaning";
import { heldBackText, heldRefusalClass, isHeldRefusal, type HeldRefusalClass } from "@/lib/productErrorHeldMeaning";
import { samlRefusalClass, type SAMLRefusalClass } from "@/lib/productErrorSAMLClass";
import { meaningFor } from "@/lib/productErrorClassMeaning";
import { isPageBusyRefusal } from "@/lib/pageBusy";
import { isRefusedForNow } from "@/lib/serverBusy";
import { ADDRESS_NOT_LEAFEN_CODE } from "@/lib/addressNotLeafen";
import { logProductError } from "@/lib/safeErrorLog";

export type ProductErrorContext = ProductErrorContextKey;
export type { ProductErrorRetryDisposition } from "@/lib/productErrorMeaningCatalog";
export type ProductErrorPresentation = {
  cause: string;
  effect: string;
  known: boolean;
  message: string;
  nextAction: string;
  operation: string;
  reference: string;
  /** The screen shows the reference, under what happened: only for a failure no one foresaw (presentationWithReference). */
  referenceShown: boolean;
  referenceLabel: string;
  retry: string;
  retryDisposition: ProductErrorRetryDisposition;
};

// The classes a failure is told by: failureClass picks one, and
// productErrorClassMeaning says each.
export type FailureClass =
  | "account-exists"
  // The account is signed in on as many devices as it may be.
  | "auth-session-capacity"
  | "auth-database-busy"
  | "auth-session-request-id-reused"
  | "auth-storage-unavailable"
  | "conflict"
  | "current-password-invalid"
  | "property-in-use"
  // An operation holds the page for a while (lib/pageBusy.ts): it takes edits again once done.
  | "page-busy"
  // In the trash or locked (productErrorHeldMeaning.ts): a page or a
  // database item restored, a page or a database unlocked, takes it.
  | MoveRefusalClass | OptionRefusalClass | HeldRefusalClass | SAMLRefusalClass
  | "content-graph-database-busy"
  | "content-graph-structure-recovered"
  | "content-graph-change-too-large"
  | "content-graph-request-too-large"
  | "content-graph-reference-invalid" | "content-graph-refused"
  | "content-graph-storage-unavailable"
  | "denied"
  | "dlp-database-busy"
  | "dlp-storage-unavailable"
  | "email-delivery"
  | "expired-auth"
  | "signed-out"
  | "file-database-busy"
  | "file-resumable-required"
  | "file-storage-unavailable"
  | "form-database-busy"
  | "form-storage-unavailable"
  | "invalid-credentials"
  | "account-deactivated"
  | "mfa-code-invalid"
  // The server's settings key doesn't open the 2-step code's secret.
  | "mfa-secret-unreadable"
  | "sign-in-request-ended"
  | "email-not-verified"
  | "registration-failed"
  | "device-code-invalid"
  // The person's organization signs them in another way than a device code.
  | "organization-sso-required" | "organization-password-two-step"
  | "agent-way-outside"
  | "setup-code-invalid" | "setup-code-required"
  | "recovery-code-invalid"
  | "invalid-request"
  | "not-found"
  | "organization-policy-blocked"
  | "organization-dlp-blocked"
  | "organization-storage-limit-exceeded"
  | "organization-storage-reconciliation-pending"
  | "organization-storage-state-invalid"
  // The server's disk is under the room it keeps (data_disk_floor.go), whatever was refused.
  | "server-disk-low"
  // A step of long work ended the server again and again (jobs_window_marks.go).
  | "server-stopped-in-work"
  | "persistent-write-database-busy"
  | "persistent-write-storage-unavailable"
  | "provider-unavailable"
  | "rate-limited"
  | "resource-unavailable"
  | "server-moved"
  | "server-paused"
  | "server-standby"
  | "service-failure"
  | "source-changed"
  | "transport-unavailable"
  // Something other than Leafen answered at this address (addressNotLeafen.ts).
  | "address-not-leafen"
  | "workspace-export-database-busy"
  | "workspace-import-resumable-required"
  | "workspace-import-target-not-fresh"
  | "workspace-import-page-in-trash"
  | "workspace-import-page-deleted"
  | "workspace-import-file-refused"
  | "workspace-import-file-newer"
  | "workspace-import-file-gone"
  | "workspace-move-too-large"
  | "workspace-export-storage-unavailable"
  | "workspace-export-page-too-large"
  | "workspace-export-print-too-large"
  | "unknown";

export type { ProductErrorRecovery } from "@/lib/productErrorStorageMeaning";

const PROVIDER_ERROR_CODES = new Set<string>([
  authErrorCodes.providerNotFound,
  authErrorCodes.providerUnavailable,
  authErrorCodes.providerResponseInvalid,
  authErrorCodes.providerStateInvalid,
  authErrorCodes.providerClaimsInvalid,
  authErrorCodes.providerExchangeInvalid,
  authErrorCodes.providerExchangeConsumed,
  authErrorCodes.providerAccountFailed,
]);

const EXPIRED_AUTH_CODES = new Set<string>([
  authErrorCodes.authTokenInvalid,
  authErrorCodes.authTokenConsumed,
  authErrorCodes.emailVerificationFailed,
  authErrorCodes.passwordResetFailed,
]);

function local(text: LocalizedText): string {
  return productErrorText(text.key);
}

function errorIdentity(error: unknown) {
  const candidateCode = errorField(error, "code");
  const candidateStatus = errorField(error, "status");
  return {
    code: typeof candidateCode === "string" && /^(?:LEAFEN|ORGANIZATION)_[A-Z0-9_]{1,58}$/.test(candidateCode)
      ? candidateCode
      : "",
    reference: errorField(error, "reference"),
    status: typeof candidateStatus === "number" && Number.isInteger(candidateStatus)
      && candidateStatus >= 400 && candidateStatus <= 599
      ? candidateStatus
      : null,
  };
}

function failureClass(
  code: string,
  status: number | null,
  contextKey: ProductErrorContext,
): FailureClass {
  if (code === ADDRESS_NOT_LEAFEN_CODE) return "address-not-leafen";
  const persistentWriteClass = persistentWriteStorageFailureClass(code, contextKey);
  if (persistentWriteClass) return persistentWriteClass;
  if (code === databaseDataSourceErrorCodes.propertyInUse) return "property-in-use";
  if (code === workspaceExportErrorCodes.sourceChanged) return "source-changed";
  if (code === workspaceExportErrorCodes.databaseBusy) {
    return "workspace-export-database-busy";
  }
  if (code === workspaceExportErrorCodes.storageUnavailable) {
    return "workspace-export-storage-unavailable";
  }
  if (code === workspaceExportErrorCodes.documentTooLarge) return "workspace-export-page-too-large";
  if (code === workspaceExportErrorCodes.printTooLarge) return "workspace-export-print-too-large";
  if (code === workspaceImportErrorCodes.fileGone) return "workspace-import-file-gone";
  if (code === workspaceImportErrorCodes.targetNotFresh) return "workspace-import-target-not-fresh";
  if (code === "LEAFEN_WORKSPACE_MOVE_TOO_LARGE") return "workspace-move-too-large";
  // The page an import adds to went to the trash or was deleted for good
  // (the server's workspace_import_target_gone.go).
  if (contextKey.startsWith("workspaceImport.") && code === "LEAFEN_PAGE_IN_TRASH") return "workspace-import-page-in-trash";
  if (contextKey.startsWith("workspaceImport.") && code === "LEAFEN_PAGE_NOT_FOUND") return "workspace-import-page-deleted";
  // A page in the trash or under one, or a database item itself, takes no
  // change until it is restored, a locked one until it is unlocked, a server
  // restored since this device's copies none of the device's until they are
  // taken anew (productErrorHeldMeaning.ts): said so, not as a conflict to reload.
  const held = heldRefusalClass(code);
  if (held) return held;
  // A file an import can't read is the file's to fix, not the service's.
  if (code === workspaceImportErrorCodes.invalid && contextKey === "workspaceImport.job") return "workspace-import-file-refused";
  if (code === workspaceImportErrorCodes.archiveNewer) return "workspace-import-file-newer";
  if (code === workspaceImportErrorCodes.archiveResumableRequired
    && contextKey === "workspaceImport.start") {
    return "workspace-import-resumable-required";
  }
  if (code === graphWireErrorCodes.databaseBusy
    && contextKey === "contentGraph.update") {
    return "content-graph-database-busy";
  }
  if (code === graphWireErrorCodes.storageUnavailable
    && contextKey === "contentGraph.update") {
    return "content-graph-storage-unavailable";
  }
  if (code === graphWireErrorCodes.structureRecovered
    && contextKey === "contentGraph.update") {
    return "content-graph-structure-recovered";
  }
  if (code === graphWireErrorCodes.changeTooLarge) return "content-graph-change-too-large";
  // The server, or what stands before it, took no request that long: its size, said without another's bound.
  if (status === 413 && contextKey === "contentGraph.update") return "content-graph-request-too-large";
  // A link the server won't keep says so, and so does a change the page doesn't take, not "the input" (2026-11-03, 2026-12-27).
  if (contextKey === "contentGraph.update" && code === graphWireErrorCodes.referenceInvalid) return "content-graph-reference-invalid";
  if (contextKey === "contentGraph.update" && code === graphWireErrorCodes.invalid) return "content-graph-refused";
  if (code === formErrorCodes.databaseBusy
    && contextKey.startsWith("publicForm.")) {
    return "form-database-busy";
  }
  if (code === formErrorCodes.storageUnavailable
    && contextKey.startsWith("publicForm.")) {
    return "form-storage-unavailable";
  }
  if (code === authErrorCodes.invalidCredentials) {
    return contextKey === "auth.signIn" ? "invalid-credentials" : "current-password-invalid";
  }
  // An administrator turned the account off: said as a sentence, not the
  // server's English (2026-10-19: "This account is deactivated." in Korean).
  if (code === administratorErrorCodes.administratorAccountDisabled) return "account-deactivated";
  if (code === authErrorCodes.mfaCodeInvalid) return "mfa-code-invalid";
  if (code === authErrorCodes.mfaSecretUnreadable) return "mfa-secret-unreadable";
  if (code === authErrorCodes.mfaChallengeInvalid) return "sign-in-request-ended";
  // Said as what happened, not as a missing permission or a changed state.
  if (code === authErrorCodes.emailVerificationRequired) return "email-not-verified";
  if (code === authErrorCodes.registrationFailed) return "registration-failed";
  if (code === authErrorCodes.deviceCodeInvalid) return "device-code-invalid";
  const saml = samlRefusalClass(code, contextKey);
  if (saml) return saml;
  if (code === authErrorCodes.deviceSignInRestricted) return "organization-password-two-step";
  if (code === "LEAFEN_AGENT_WAY_OUTSIDE") return "agent-way-outside";
  if (code === administratorErrorCodes.setupCodeInvalid || code === administratorErrorCodes.setupCodeRequired) return code === administratorErrorCodes.setupCodeRequired ? "setup-code-required" : "setup-code-invalid";
  if (code === authErrorCodes.mfaRecoveryCodeInvalid) return "recovery-code-invalid";
  if (code === authErrorCodes.authStorageUnavailable) return "auth-storage-unavailable";
  if (code === authErrorCodes.authDatabaseBusy) return "auth-database-busy";
  if (code === authErrorCodes.sessionRequestIdReused) return "auth-session-request-id-reused";
  if (code === authErrorCodes.accountExists) return "account-exists";
  if (code === authErrorCodes.sessionCapacity) return "auth-session-capacity";
  if (code === "LEAFEN_RATE_LIMITED" || code === "LEAFEN_SERVER_BUSY" || status === 429) return "rate-limited";
  if (code === "LEAFEN_MEMORY_SENSOR_UNAVAILABLE") return "resource-unavailable";
  if (code === administratorErrorCodes.serverMoved) return "server-moved";
  if (code === administratorErrorCodes.serverPaused) return "server-paused";
  if (code === administratorErrorCodes.serverStandby) return "server-standby";
  if (code === enterpriseDLPErrorCodes.databaseBusy
    && contextKey === "enterpriseDlp.policyUpdate") {
    return "dlp-database-busy";
  }
  if (code === enterpriseDLPErrorCodes.storageUnavailable
    && contextKey === "enterpriseDlp.policyUpdate") {
    return "dlp-storage-unavailable";
  }
  // A setting of the organization — its sharing security or DLP policy —
  // refuses the operation, whoever asks.
  if (code === enterpriseDLPErrorCodes.policyBlocked) return "organization-dlp-blocked";
  if (code === organizationErrorCodes.sharingSecurityBlocked) {
    return "organization-policy-blocked";
  }
  if (code === organizationErrorCodes.storageLimitExceeded) {
    return "organization-storage-limit-exceeded";
  }
  if (code === organizationErrorCodes.storageReconciliationPending) {
    return "organization-storage-reconciliation-pending";
  }
  if (code === organizationErrorCodes.storageStateInvalid) {
    return "organization-storage-state-invalid";
  }
  if (code === fileTransferErrorCodes.serverDiskLow) return "server-disk-low";
  if (code === "LEAFEN_JOB_SERVER_STOPPED") return "server-stopped-in-work";
  if ((code === fileTransferErrorCodes.uploadDatabaseBusy
    || code === fileLifecycleErrorCodes.deleteDatabaseBusy)
    && contextKey.startsWith("file.")) {
    return "file-database-busy";
  }
  if ((code === fileTransferErrorCodes.uploadStorageUnavailable
    || code === fileLifecycleErrorCodes.deleteStorageUnavailable)
    && contextKey.startsWith("file.")) {
    return "file-storage-unavailable";
  }
  if (code === fileTransferErrorCodes.uploadResumableRequired
    && contextKey === "file.upload") {
    return "file-resumable-required";
  }
  if (PROVIDER_ERROR_CODES.has(code)) return "provider-unavailable";
  if (code === authErrorCodes.emailDeliveryFailed) return "email-delivery";
  if (EXPIRED_AUTH_CODES.has(code)) return "expired-auth";
  if (isSignedOutResponse(status, code)) return "signed-out";
  const moveRefusal = moveRefusalClass(code) ?? optionRefusalClass(code);
  if (moveRefusal) return moveRefusal;
  // An import refused at its page ends with the refusal's code alone, its
  // status the job's (workspace_import_errors.go).
  if (code === "LEAFEN_UNAUTHORIZED" || code === "LEAFEN_FORBIDDEN" || code === "LEAFEN_PERMISSION_DENIED"
    || status === 401 || status === 403) return "denied";
  if (code === "LEAFEN_TRANSPORT_UNAVAILABLE") return "transport-unavailable";
  if (status === 400 || status === 422) return "invalid-request";
  if (status === 404) return "not-found";
  // A 423 is parted by its code in one place (isPageBusyRefusal): any other is a lock's.
  if (isPageBusyRefusal({ code, status })) return "page-busy";
  if (status === 423) return "page-locked";
  if (status === 409) return "conflict";
  if (status !== null && status >= 500) return "service-failure";
  return "unknown";
}

// What someone can put right themselves reads as a sentence or two, not as a
// diagnosis with a reference (2026-10-16: a mistyped code read "현재 계정에는
// 이 작업을 수행할 권한이 없습니다", a wrong current password as a failed
// sign-in, a used reset link and a wrong password as a five-line diagnosis).
// A setting of the organization says so and whom to ask (2026-11-04: a blocked
// export told them to correct what they had entered), as does a server
// whose disk is almost full (2026-11-21: an import refused for it read as a
// service failure, with a reference).
const CORRECTABLE = new Set<FailureClass>([
  "organization-policy-blocked", "organization-dlp-blocked", "workspace-export-page-too-large", "workspace-export-print-too-large", "workspace-import-file-refused", "workspace-import-file-newer", "workspace-import-file-gone", "workspace-import-target-not-fresh",
  "workspace-import-page-in-trash", "workspace-import-page-deleted", "page-in-trash", "database-item-in-trash", "page-lock-changed", "page-archive-changed", "page-place-changed", "page-trash-changed", "view-changed", "database-item-gone", "workspace-moved", "workspace-moving", "server-disk-low", "server-stopped-in-work", "address-not-leafen",
  "invalid-credentials", "current-password-invalid", "mfa-code-invalid", "mfa-secret-unreadable", "recovery-code-invalid", "expired-auth", "account-deactivated", "sign-in-request-ended", "email-not-verified",
  "device-code-invalid", "setup-code-invalid", "setup-code-required", "organization-sso-required", "organization-password-two-step", "agent-way-outside", "auth-session-capacity",
  "saml-provider-not-found", "saml-configuration-invalid", "login-ended",
]);

function correctable(classification: FailureClass, contextKey: ProductErrorContext) {
  return CORRECTABLE.has(classification) || classification === "invalid-request"
    && (contextKey.startsWith("auth.") || contextKey.startsWith("accountSecurity."));
}

// What the settings window's sections do: the account's, the server's, the
// workspace's and the organization's settings.
const SETTINGS_CONTEXT = /^(account|administrator|workspace\.settings|organization|enterprise)/;

function presentationWithReference(
  error: unknown,
  contextKey: ProductErrorContext,
  reference: string,
  recovery: ProductErrorRecovery = {},
): ProductErrorPresentation {
  // Words written for the reader (LocalizedError) are said as written (productErrorReaderWords.ts).
  if (error instanceof LocalizedError) return readerWordsPresentation(error.message, contextKey, reference);
  const identity = errorIdentity(error);
  const spec = PRODUCT_ERROR_CONTEXTS[contextKey];
  // The settings say a request the server didn't answer one way in every
  // section, with nothing to reload by hand (settingsNoAnswerText): a change's
  // is the settings window's to say, and the section shows nothing. Outside
  // the window, a change promises a read again only where its screen makes one.
  const noAnswer = SETTINGS_CONTEXT.test(contextKey) ? settingsNoAnswerText(error, productErrorWords(), recovery.readsAgain === true) : null;
  if (noAnswer !== null) {
    const meaning = meaningFor("transport-unavailable", spec);
    return { ...meaning, message: noAnswer, reference, referenceShown: false, referenceLabel: local({ key: "labels.reference" }) };
  }
  // Refused for now, still so once asked again long enough: the server was busy, no limit of the reader's (lib/serverBusy.ts).
  if (isRefusedForNow(error)) {
    return { ...meaningFor("rate-limited", spec), message: String(productErrorWords()("common:serverBusy")),
      reference, referenceShown: false, referenceLabel: local({ key: "labels.reference" }) };
  }
  const administrator = administratorErrorMeaning(identity.code, contextKey, {
    deniedEffect: local(spec.deniedEffect),
    operation: local(spec.operation),
    stateCheckAction: local(spec.stateCheckAction),
    uncertainEffect: local(spec.uncertainEffect),
  });
  const classification = failureClass(identity.code, identity.status, contextKey);
  const found = administrator ?? meaningFor(classification, spec, recovery);
  // A limit says the wait its refusal named, not "a moment" (lib/retryWait.ts); the disk, too full or too small,
  // what the server said of it to whoever asked (lib/serverDiskRefusal.ts).
  const limited = classification === "rate-limited" ? limitWithWait(errorField(error, "retryAfter"), productErrorWords(), identity.code === authErrorCodes.personCheckWait) : null;
  const meaning = limited ? { ...found, cause: limited.cause, nextAction: limited.wait } : withServerDiskWords(found, error);
  // No screen shows the diagnosis: what went wrong and what to do, the
  // reference under it (the sign-in screen 2026-10-28, every screen 2026-11-04)
  // only when no one foresaw the failure — no answer, a server fault, a cause
  // not known. A refusal the server explained reads as its reason alone
  // (2026-11-05: a policy refusal carried "참조: LF-…").
  const plain = `${meaning.cause} ${meaning.nextAction}`;
  const foreseen = (!administrator && correctable(classification, contextKey))
    || (meaning.known && identity.status !== null && identity.status < 500);
  return {
    ...meaning,
    message: foreseen ? plain
      : messageWithDiagnosticReference(plain, reference, local({ key: "labels.reference" })),
    reference,
    referenceShown: !foreseen,
    referenceLabel: local({ key: "labels.reference" }),
  };
}

export function productErrorPresentation(
  error: unknown,
  contextKey: ProductErrorContext,
  recovery: ProductErrorRecovery = {},
): ProductErrorPresentation {
  // Words written for the reader are foreseen: nothing is logged, as userErrorText logs none.
  if (error instanceof LocalizedError) return readerWordsPresentation(error.message, contextKey, "");
  const spec = PRODUCT_ERROR_CONTEXTS[contextKey];
  const identity = errorIdentity(error);
  // A refusal held till its person acts — restores, unlocks, takes the
  // server's copy, or lets a later change elsewhere stand — is said to them
  // as that: a warning, whatever its context logs a failure as. So is a
  // sign-in the server ended (logged out from another device, expired): the
  // app goes to the sign-in screen, and the reads out then all come back so.
  const foreseen = isHeldRefusal(error) || isSignedOutResponse(identity.status, identity.code);
  const reference = logProductError(foreseen ? "warn" : spec.level, spec.logOperation, error, {
    ...(identity.code ? { errorCode: identity.code, causeCode: identity.code } : {}),
    ...(identity.status === null ? {} : { status: identity.status }),
    causeStage: contextKey,
  });
  return presentationWithReference(error, contextKey, reference, recovery);
}

/** A failure said again under the reference it was logged with, not logged again (lib/authLine.ts): in t's language where its screen reads in one of its own (the language step), else the page's now. */
export function productErrorRetold(error: unknown, contextKey: ProductErrorContext, reference: string, t?: TFunction, recovery: ProductErrorRecovery = {}): string {
  return productErrorsIn(t, () => presentationWithReference(error, contextKey, reference, recovery).message);
}

export function productErrorReceiptPresentation(
  error: unknown,
  contextKey: ProductErrorContext,
  recovery: ProductErrorRecovery = {},
): ProductErrorPresentation {
  const identity = errorIdentity(error);
  if (isDiagnosticReference(identity.reference)) {
    return presentationWithReference(error, contextKey, identity.reference, recovery);
  }
  return productErrorPresentation(error, contextKey, recovery);
}

/**
 * What a failure code meant, as its screen said it, without logging it again:
 * a past sign-in's reason in the sign-in history and the audit log (2026-10-26:
 * the histories fell back to the server's code).
 */
export function productErrorCause(code: string, contextKey: ProductErrorContext, status: number | null = null): string {
  const spec = PRODUCT_ERROR_CONTEXTS[contextKey];
  const administrator = administratorErrorMeaning(code, contextKey, {
    deniedEffect: local(spec.deniedEffect),
    operation: local(spec.operation),
    stateCheckAction: local(spec.stateCheckAction),
    uncertainEffect: local(spec.uncertainEffect),
  });
  return (administrator ?? meaningFor(failureClass(code, status, contextKey), spec)).cause;
}

/** The same, or nothing when no cause is known of the code: "cause unknown" tells no one anything. */
export function productErrorKnownCause(code: string, contextKey: ProductErrorContext): string {
  const spec = PRODUCT_ERROR_CONTEXTS[contextKey];
  const meaning = meaningFor(failureClass(code, null, contextKey), spec);
  return meaning.known ? meaning.cause : "";
}

// Refusals whose reason a person acts on: where a screen names its own
// failure, it says these instead (a move's, 2026-11-10), a restored server's too.
const REFUSAL_REASONS = new Set<FailureClass>([
  "row-move-denied", "row-move-uneditable", "page-locked", "page-busy", "database-locked", "database-locked-not-unlockable", "denied",
  "page-in-trash", "database-item-in-trash", "page-lock-changed", "page-archive-changed", "page-place-changed", "page-trash-changed", "view-changed", "database-item-gone", "other-workspace", "destination-read-only", "option-name-comma", "option-name-taken",
  "options-in-use", "server-restored", "workspace-moved", "workspace-moving",
]);

/** Why the server refused, as its screens say it, or "" when it named no reason to act on. */
export function productRefusalReason(error: unknown, contextKey: ProductErrorContext): string {
  const heldBack = heldBackText(error);
  if (heldBack) return heldBack;
  const { code, status } = errorIdentity(error);
  const classification = failureClass(code, status, contextKey);
  if (!REFUSAL_REASONS.has(classification)) return "";
  const meaning = meaningFor(classification, PRODUCT_ERROR_CONTEXTS[contextKey]);
  return `${meaning.cause} ${meaning.nextAction}`;
}

const LOCK_REFUSALS = new Set<FailureClass>(["page-locked", "database-locked", "database-locked-not-unlockable"]);

/** Why a page's or a database's lock refused a change, or "" for any other failure: a screen that says its own failure says this instead. */
export function productLockRefusalReason(error: unknown): string {
  const { code, status } = errorIdentity(error);
  return LOCK_REFUSALS.has(failureClass(code, status, "contentGraph.update")) ? productRefusalReason(error, "contentGraph.update") : "";
}

// A DLP refusal that names its rule, or the line of a term, says that (lib/dlpRuleRefusal.ts).
export function productErrorMessage(error: unknown, contextKey: ProductErrorContext): string {
  return dlpRuleRefusal(error) ?? (heldBackText(error) || productErrorPresentation(error, contextKey).message);
}

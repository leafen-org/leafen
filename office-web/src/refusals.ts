// What the office's screens say when something went wrong, in one place and in the screens'
// language, as the drive's do (drive-web refusals.ts). The drive's API answers as the Drive
// API does, its words in English and for a program, with a reason beside them: here the
// reason, else the status, becomes words the person reads. An error of the browser's or of a
// screen's own says only that it couldn't be done, its English the log having only what kind
// it is and where (shared-web failureLog).
import { logFailure } from "@leafen/shared-web/failureLog";
import { t, type MessageKey } from "./i18n";
import type { ErrorBody } from "./errorsWire.generated";

/** A refusal the drive answered: its status, its reason, and its English for a log. */
export class Refusal extends Error {
  constructor(
    readonly status: number,
    readonly reason: string,
    readonly english: string,
  ) {
    super(t(byReason[reason] ?? byStatus[status] ?? (status >= 500 ? "refused.server" : "refused.unknown")));
    this.name = "Refusal";
  }
}

/** An error whose words are already the screens' own, as a dialog wrote them. */
export class Said extends Error {}

const byReason: Record<string, MessageKey> = {
  network: "refused.network",
  notFound: "refused.notFound",
  previewPending: "refused.previewPending",
  previewUnavailable: "refused.previewUnavailable",
  insufficientFilePermissions: "refused.permission",
  insufficientPermissions: "refused.permission",
  forbidden: "refused.permission",
  fileNotEditable: "refused.permission",
  savedForDistribution: "refused.distribution",
  required: "refused.signIn",
  authError: "refused.signIn",
  domainPolicy: "refused.policy",
  fileCreationDisabled: "refused.making",
  rateLimitExceeded: "refused.tooMany",
  userRateLimitExceeded: "refused.tooMany",
  conflict: "refused.conflict",
  invalid: "refused.invalid",
  invalidParameter: "refused.invalid",
  badRequest: "refused.invalid",
  failedPrecondition: "refused.notNow",
  storageQuotaExceeded: "refused.storage",
  uploadTooLarge: "refused.tooLarge",
  cannotDownloadFile: "refused.download",
  fileNotDownloadable: "refused.download",
  cannotCopyFile: "refused.copy",
  fileNotExportable: "refused.export",
  exportSizeLimitExceeded: "refused.exportTooLarge",
  revisionsNotSupported: "refused.noVersions",
  revisionKeepForeverLimitReached: "refused.keptVersions",
  cannotDeleteHeadRevision: "refused.lastVersion",
  publishOutNotPermitted: "refused.publishOut",
  publishedUnshown: "refused.publishedUnshown",
  publishedNothing: "refused.publishedNothing",
  publishedPending: "refused.publishedPending",
  sensitiveContentBlocked: "refused.sensitive",
  sharingNotSupported: "refused.sharing",
  backendError: "refused.server",
};

/** What a status says where the answer named no reason above. */
const byStatus: Record<number, MessageKey> = {
  400: "refused.invalid", 401: "refused.signIn", 403: "refused.permission", 404: "refused.notFound", 409: "refused.conflict",
  413: "refused.tooLarge", 429: "refused.tooMany", 502: "refused.network", 504: "refused.network", 507: "refused.storage",
};

/** The refusal an answer that isn't ok is; `doing` says for a log what was asked. */
export async function refusalOf(response: Response, doing = ""): Promise<Refusal> {
  const body = (await response.json().catch(() => null)) as { error?: Partial<ErrorBody> } | null;
  const english = body?.error?.message ?? response.statusText;
  return new Refusal(response.status, body?.error?.errors?.[0]?.reason ?? "", doing ? `${doing}: ${english}` : english);
}

/** What to show of an error, whatever it is. */
export function saidOf(error: unknown): string {
  if (error instanceof Refusal || error instanceof Said) return error.message;
  // A version of the open file shut by another password than it is now, or one saved for distribution (read.ts).
  if (error instanceof Error && error.name === "FileShut") return t((error as { why?: string }).why === "distribution" ? "sealed.distribution" : "sealed.other");
  if (error instanceof DOMException && error.name === "AbortError") return t("refused.aborted");
  if (error instanceof TypeError && /fetch|network|load failed/iu.test(error.message)) return t("refused.network");
  // Any other is the browser's or a screen's own: the log has what kind it is and where, not its words, which may name a file.
  logFailure("office", { error });
  return t("refused.unknown");
}

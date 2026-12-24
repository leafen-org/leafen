// What the screens say when the drive refuses something, in one place: the API
// answers as the Drive API does, its words in English and for a program, with a
// reason beside them. Here the reason becomes words in the screens' language.
// The API's own words never show: a reason not named here says what its status
// says, and they stay in the error's `english` for a log.
//
// A request's answer that isn't ok becomes an error by `refusalOf`, whose
// message is already those words; `saidOf` is what to show of any error, and
// takes a screen's own words for a reason that means one thing there:
//
//   saidOf(error, { failedPrecondition: "admin.unit.notEmpty" })
import { apiAnswered } from "@leafen/shared-web/apiAnswered";
import { logFailure } from "@leafen/shared-web/failureLog";
import { readShowingFileNames } from "@leafen/shared-web/fileNames";
import type { ErrorBody } from "./errorsWire.generated";
import { t, type MessageKey } from "./i18n";
import { listed } from "./i18n/joined";

/** A refusal the API answered, in the Drive API's error shape. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly reason: string,
    /** The API's words, for a program or a log. */
    readonly english: string,
    /** Whom the refusal is about: the addresses it names. */
    readonly about: string[] = [],
    /** Not found as it was deleted forever, told to someone who saw it. */
    readonly gone = false,
  ) {
    super();
    this.name = "ApiError";
    // Said as it is shown: one that came before the screens' words did is in their language too.
    Object.defineProperty(this, "message", { get: () => words(status, reason, about), configurable: true });
  }
}

/** An installed app that says who sees its file, as the drive tells someone who may use it and wasn't given the file. */
export type DecidingApp = { path: string; name: string };
export const decidingApp = (error: unknown): DecidingApp | undefined =>
  error instanceof ApiError && error.reason === "appDecides" ? { path: error.about[0] ?? "", name: error.about[1] ?? "" } : undefined;

const byReason: Record<string, MessageKey> = {
  appDecides: "refused.notFound",
  appManagesFile: "refused.appManages",
  network: "refused.network",
  aborted: "refused.aborted",
  backendError: "refused.server",
  notFound: "refused.notFound",
  insufficientFilePermissions: "refused.permission",
  insufficientPermissions: "refused.permission",
  forbidden: "refused.permission",
  reauth_required: "admin.reauth.needed",
  reauth_required_final: "admin.reauth.finalNeeded",
  required: "refused.signIn",
  authError: "refused.signIn",
  signInChanged: "refused.signInChanged",
  domainPolicy: "refused.policy",
  fileCreationDisabled: "refused.making",
  matterNotOpen: "vault.notOpen",
  labelHeldByRule: "refused.labelHeld",
  labelInRule: "refused.labelInRule",
  labelInRetention: "refused.labelInRetention",
  rateLimitExceeded: "refused.tooMany",
  userRateLimitExceeded: "refused.tooMany",
  conflict: "refused.conflict",
  duplicate: "refused.duplicate",
  restoreUnderWay: "refused.restoring",
  invalid: "refused.invalid",
  invalidParameter: "refused.invalid",
  badRequest: "refused.invalid",
  failedPrecondition: "refused.notNow",
  storageQuotaExceeded: "refused.storage",
  numChildrenInNonRootLimitExceeded: "refused.folderFull",
  activeItemCreationLimitExceeded: "refused.accountFull",
  teamDriveFileLimitExceeded: "refused.driveFull",
  uploadTooLarge: "refused.tooLarge",
  teamDriveHierarchyTooDeep: "refused.tooDeep",
  myDriveHierarchyDepthLimitExceeded: "refused.tooDeep",
  shareOutNotPermitted: "refused.shareOut",
  shareOutWarning: "refused.shareOut",
  publishOutNotPermitted: "refused.publish",
  sensitiveContentBlocked: "refused.sensitive",
  sensitiveContentWarning: "share.sensitiveTitle",
  sharingNotSupported: "refused.sharing",
  sharingLimitExceeded: "refused.sharedWithMost",
  invalidSharingRequest: "refused.sharing",
  cannotDowngradeInheritedPermission: "refused.inheritedRole",
  cannotModifyInheritedPermission: "refused.inherited",
  cannotDeletePermission: "refused.inherited",
  cannotChangeOwnerRole: "refused.ownerRole",
  reviewerNeedsAccess: "refused.reviewer",
  signaturesAwaited: "refused.signaturesAwaited",
  notASigner: "refused.notASigner",
  pdfProtected: "refused.pdfProtected",
  pdfUnreadable: "refused.pdfUnreadable",
  signingUnavailable: "refused.signingUnavailable",
  cannotDownloadFile: "refused.download",
  archiveTooLarge: "refused.archiveTooLarge",
  previewProtected: "refused.protected",
  previewPending: "refused.previewPending",
  fileNotDownloadable: "refused.download",
  cannotCopyFile: "refused.copy",
  fileNotExportable: "refused.export",
  exportSizeLimitExceeded: "refused.exportTooLarge",
  cannotAddParent: "refused.move",
  outOfDrive: "refused.outOfDrive",
  folderIntoDrive: "refused.folderIntoDrive",
  addsNothing: "refused.addsNothing",
  cannotMoveRootFolder: "refused.rootFolder",
  cannotModifyRootItem: "refused.rootFolder",
  cannotDeleteDrive: "refused.driveNotEmpty",
  cannotDeleteHeadRevision: "refused.lastVersion",
  revisionsNotSupported: "refused.noVersions",
  revisionKeepForeverLimitReached: "refused.keptVersions",
  fileNotEditable: "refused.permission",
  workspaceFull: "refused.workspaceFull",
  captionTooLarge: "refused.captionLarge",
  captionLettersUnknown: "refused.captionLetters",
  captionUnreadable: "refused.captionFormat",
};

/** What an answer's status says where its reason isn't named above. */
const byStatus: Record<number, MessageKey> = {
  0: "refused.network", 400: "refused.invalid", 401: "refused.signIn", 403: "refused.permission", 404: "refused.notFound", 409: "refused.conflict",
  413: "refused.tooLarge", 429: "refused.tooMany", 507: "refused.storage",
};

function words(status: number, reason: string, about: string[]): string {
  const key = byReason[reason] ?? byStatus[status] ?? (status >= 500 ? "refused.server" : "refused.unknown");
  const said = t(key);
  return about.length && reason !== "appDecides" ? t("refused.about", { said, who: listed(about) }) : said;
}

/** The error an answer is that came from something on the way and not from the server: it wasn't reached. */
const notReached = (response: Response) => new ApiError(0, "network", `Something answered ${response.status} in the server's place.`);

/** The error an answer that isn't ok is: the Drive API's error shape, or the server's own. */
export async function refusalOf(response: Response): Promise<ApiError> {
  // A refusal no one of the server's made says nothing of what the person may do; a fault says it is one, whoever's.
  if (response.status < 500 && !(await apiAnswered(response))) return notReached(response);
  const body = (await response.json().catch(() => null)) as { error?: Partial<ErrorBody> } | null;
  const error = body?.error;
  const about = (error?.errors ?? []).flatMap((each) => each.location ?? []);
  const reason = error?.errors?.[0]?.reason ?? "";
  // A proof refused for what can't be undone, not for opening the console, says so.
  const said = reason === "reauth_required" && error?.leafenReauthAction ? "reauth_required_final" : reason;
  return new ApiError(response.status, said, error?.message ?? response.statusText, about, error?.leafenDeletedForever === true);
}

/** What to show of an error, whatever it is; `own` are a screen's words for a reason. */
export function saidOf(error: unknown, own: Partial<Record<string, MessageKey>> = {}): string {
  if (error instanceof ApiError) {
    const key = own[error.reason];
    return key ? t(key, { who: listed(error.about) }) : error.message;
  }
  // A request that never reached the server is the browser's own error, and so is a fault of the screen's: neither shows its words.
  if (error instanceof DOMException && error.name === "AbortError") return t("refused.aborted");
  if (error instanceof TypeError) return t(/fetch|network|load failed/iu.test(error.message) ? "refused.network" : "refused.unknown");
  // Any other is the screens' own or the browser's, its words in English for a program: the log has its kind and place.
  logFailure("drive", { error });
  return t("refused.unknown");
}

/** A call's answer, or the refusal it is. */
export async function answer<T>(response: Response): Promise<T> {
  if (response.status === 204) return undefined as T;
  if (!response.ok) throw await refusalOf(response);
  if (!(await apiAnswered(response))) throw notReached(response);
  const text = await response.text();
  return (text ? readDriveAnswer(text) : {}) as T;
}

/**
 * An answer's JSON, each item it tells of — any object with a name and a
 * MIME type: a file, a folder, a version, an activity's item — named as its
 * name shows (readShowingFileNames): a name kept before the rule every file
 * name is kept by is shown and said by it too, wherever a screen takes it
 * from.
 */
export function readDriveAnswer(text: string): unknown {
  return readShowingFileNames(text, (one) => typeof one.mimeType === "string", DRIVE_FILE_NAMES);
}
const DRIVE_FILE_NAMES = ["name", "title", "originalFilename"] as const;

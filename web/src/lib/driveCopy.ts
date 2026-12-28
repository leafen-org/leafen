import { fileNameInLine } from "../../../shared-web/src/fileNames";
import i18next from "i18next";
import type { Session } from "@/types";
import { enterpriseDLPErrorCodes } from "@/enterpriseDLPWire.generated";
import { fileTransferErrorCodes, fileTransferOperations, type FileDriveCopy, type FileDriveCopyInput } from "@/fileTransferWire.generated";
import { API_ROOT, fetchSignedIn } from "../../../shared-web/src/signedInRequests";
import { randomUUID } from "./browserCrypto";
import { errorField } from "./errorField";
import { appToastStack } from "./productToast";
import { serverDiskRefusalText } from "./serverDiskRefusal";
import { serverPath } from "./serverOrigin";

// "Drive에 사본 저장": a page's file put into the person's own drive as a
// copy of their own, for anyone who may download it — a reader of the page
// too. The server makes the copy from the file it keeps (POST
// /files/{id}/drive-copy): the screen sends one request and holds none of
// the file's bytes, however large, and what would refuse the copy — the
// room in the person's drive or on the server's disk, the organization's
// rule on files going out — answers at once with its reason. The file on the
// page stays as it is. Pressed, a notice says the copy is on its way at
// once, and then that it is in My Drive, with the way to open it there.

/** A page's file to copy: its id, and its name as the notices say it. */
export type DriveCopySource = { session: Session; fileId: string; name: string };

/** The server's refusal of a copy: its code, and the cause it names. */
class DriveCopyRefusal extends Error {
  constructor(readonly code: unknown, readonly causeKey: unknown) {
    super("The server refused the copy to the drive.");
    this.name = "DriveCopyRefusal";
  }
}

export function saveFileCopyToDrive(source: DriveCopySource) {
  const stack = appToastStack();
  const saving = i18next.t("blockItem:file.savingCopyToDrive", { name: fileNameInLine(source.name) });
  stack?.notify(saving, "default", undefined, "progress", undefined, undefined, true);
  void copy(source).then((made) => {
    stack?.dismissMessage(saving);
    // The drive gives its whole address; the page opens it on its own server.
    const opened = new URL(made.webViewLink, window.location.origin);
    stack?.notify(i18next.t("blockItem:file.savedCopyToDrive"), "success", {
      icon: "open", label: i18next.t("blockItem:file.openInDrive"),
      onClick: () => { window.open(serverPath(`${opened.pathname}${opened.search}`), "_blank", "noopener,noreferrer"); },
    });
  }, (cause: unknown) => {
    stack?.dismissMessage(saving);
    stack?.notify(refusalText(cause), "error");
  });
}

/**
 * The requests not answered with their copy yet, by file: one's answer may be
 * lost with the copy made, and the next press asks for that same one.
 */
const unanswered = new Map<string, string>();

// It goes as the drive's own requests go, with no answer deadline: a copy
// of gigabytes is made while the request waits, as an upload is.
async function copy(source: DriveCopySource): Promise<FileDriveCopy> {
  const operation = fileTransferOperations.driveCopy;
  const of = `${source.session.user.id}/${source.fileId}`, requestId = unanswered.get(of) ?? randomUUID();
  unanswered.set(of, requestId);
  const answer = await fetchSignedIn(`${API_ROOT}${operation.path.replace("{id}", encodeURIComponent(source.fileId))}`,
    { method: operation.method, headers: { "content-type": "application/json" }, body: JSON.stringify({ requestId } satisfies FileDriveCopyInput) }, source.session);
  const body: unknown = await answer.json().catch(() => null);
  if (answer.ok && body) unanswered.delete(of);
  if (!answer.ok) {
    const refused = errorField(body, "error");
    throw new DriveCopyRefusal(errorField(refused, "code"), errorField(refused, "cause"));
  }
  return body as FileDriveCopy;
}

/** Why a copy wasn't made, in the person's words. */
function refusalText(cause: unknown): string {
  const code = errorField(cause, "code");
  if (code === enterpriseDLPErrorCodes.policyBlocked) return i18next.t("blockItem:file.downloadBlocked");
  if (code === fileTransferErrorCodes.driveCopyNoRoom) return i18next.t("blockItem:file.copyToDriveNoRoom");
  return serverDiskRefusalText(cause) ?? i18next.t("blockItem:file.copyToDriveFailed");
}

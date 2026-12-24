// Files on their way up: the Drive API's resumable upload, in pieces whose
// progress is told as their bytes arrive.
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { lookAtServerStandingNow } from "@leafen/shared-web/serverStanding";
import { fetchSignedIn, keepRenewedSignIn, signRequest } from "@leafen/shared-web/signedInRequests";
import { signInOf } from "./asPerson";
import { FILE_FIELDS, type DriveFile } from "./driveTypes";
import { answer, ApiError } from "./refusals";
import type { FileChange } from "./filesWire.generated";

/**
 * Uploads a file by the Drive API's resumable upload, into a folder, telling its progress as bytes
 * arrive. The session's address comes back from the first request; the content goes in pieces after
 * it, all of it as the person whose it is (asPerson.ts).
 */
export function upload(
  person: string,
  file: File,
  parent: string,
  onProgress: (sent: number) => void,
  signal: AbortSignal,
  name = file.name,
  /** What it has from the start besides; an ID, where it has one before it is there (shared-web offlineMade.ts). */
  more: Pick<FileChange, "id" | "appProperties"> = {},
): Promise<DriveFile> {
  return resumable(person, file, `/drive/upload/v3/files`, "POST", { ...more, name, parents: [parent] }, onProgress, signal);
}

/** A resumable upload: a new file's (POST) or a file's new version (PATCH). */
export async function resumable(
  person: string,
  file: File,
  path: string,
  method: "POST" | "PATCH",
  metadata: FileChange,
  onProgress: (sent: number) => void,
  signal: AbortSignal,
): Promise<DriveFile> {
  const start = await fetchSignedIn(`${path}?uploadType=resumable`, {
    method,
    headers: {
      "Content-Type": "application/json",
      "X-Upload-Content-Type": file.type || "application/octet-stream",
      "X-Upload-Content-Length": String(file.size),
    },
    body: JSON.stringify(metadata),
    signal,
  }, signInOf(person));
  if (!start.ok) await answer(start);
  const given = start.headers.get("Location");
  // The server always gives one: a network's page in its place doesn't.
  if (!given) throw new ApiError(0, "network", "No upload address");
  // The session's address comes in full, as the Drive API gives it; the screens keep its path, on their
  // own server.
  const parsed = new URL(given, window.location.origin);
  const location = parsed.pathname + parsed.search;
  // The content goes in pieces of 8 MiB, each a request of its own, as the
  // Drive API's clients send a resumable upload: one request holds no more than
  // the server takes in one, and a piece it took stays taken.
  const piece = 8 << 20;
  let at = 0;
  for (;;) {
    const end = Math.min(file.size, at + piece);
    const sent = at;
    const result = await sendPiece(person, location, file.slice(at, end), at, end, file.size, (loaded) => onProgress(sent + loaded), signal);
    if (result) return result;
    at = end;
  }
}

/** Sends one piece of a resumable upload: the item when it was the last, null while the server wants more. */
async function sendPiece(person: string, location: string, body: Blob, start: number, end: number, total: number, onProgress: (loaded: number) => void,
  signal: AbortSignal): Promise<DriveFile | null> {
  const sent = await putPiece(person, `${location}&fields=${encodeURIComponent(FILE_FIELDS)}`, body, start, end, total, onProgress, signal);
  if (sent.status === 308) return null;
  // Only the file made says it is in the drive: whoever has the one copy of it lets go of that at this answer.
  const made = await answer<DriveFile | undefined>(sent.response);
  if (!made?.id) throw new ApiError(0, "network", "No file in the answer to its last piece");
  return made;
}

/**
 * Sends one piece of a content going up in pieces, telling its progress, and
 * gives the server's answer: 308 while it wants more, with how much of the
 * content it has.
 */
export async function putPiece(person: string, path: string, body: Blob, start: number, end: number, total: number, onProgress: (loaded: number) => void,
  signal: AbortSignal): Promise<{ status: number; received: number; response: Response }> {
  const session = signInOf(person);
  return new Promise((resolve, reject) => {
    const request = new XMLHttpRequest();
    request.open("PUT", serverPath(path));
    const headers = new Headers();
    signRequest(headers, session);
    headers.forEach((value, name) => request.setRequestHeader(name, value));
    if (total > 0) request.setRequestHeader("Content-Range", `bytes ${start}-${end - 1}/${total}`);
    request.upload.onprogress = (event) => onProgress(event.loaded);
    request.onload = () => {
      // Refused as the server takes no changes here: its band comes at once.
      if (request.status === 503) lookAtServerStandingNow();
      const response = new Response(request.status === 308 ? null : request.responseText, {
        status: request.status,
        headers: { "content-type": request.getResponseHeader("content-type") ?? "", "x-leafen-session-token": request.getResponseHeader("x-leafen-session-token") ?? "" },
      });
      void keepRenewedSignIn(response, session);
      const range = /-(\d+)$/u.exec(request.getResponseHeader("Range") ?? "");
      resolve({ status: request.status, received: range ? Number(range[1]) + 1 : end, response });
    };
    request.onerror = () => reject(new ApiError(0, "network", "The upload stopped."));
    request.onabort = () => reject(new ApiError(0, "aborted", "The upload was canceled."));
    signal.addEventListener("abort", () => request.abort(), { once: true });
    request.send(body);
  });
}

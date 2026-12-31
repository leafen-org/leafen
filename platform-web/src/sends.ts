// A file on its way up from this page in pieces: to an app
// (internal/platform/file_sends.go), or into the person's drive by the Drive
// API's own resumable upload. A piece whose answer doesn't come — the network
// went, the server started again — is asked after, and goes on from what the
// server has, for as long as the page stands.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { answeredByItsServer, reachesItsServer } from "@leafen/shared-web/serverHere";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn, keepRenewedSignIn, signRequest } from "@leafen/shared-web/signedInRequests";

/** As much as goes in one request: what a proxy before the server lets through. */
const piece = 8 << 20;
/** How long the tries at going on wait, in milliseconds, and how many in a row come to nothing before it is given up. */
const rests = [500, 1000, 2000, 4000, 8000, 15_000, 30_000, 30_000, 60_000, 60_000];
/** How long a line that takes nothing is left: it is gone then. */
const silentFor = 60_000;
/** How long all of a file may be there with its file still to be made, on a slow disk, and how soon it is asked after again. */
const madeWithin = 6 * 60 * 60_000, askedAgain = 1000;

export class NotSent extends Error {
  constructor(readonly code: string) {
    super(code);
  }
}

type Sending = {
  session: Session;
  blob: Blob;
  /** Where its pieces go. */
  address: string;
  signal?: AbortSignal;
  /** How long its last answer may take, where the server makes the file before it says anything. */
  answersIn?: number;
  /** Told how much of it is up. */
  progress?: (sent: number) => void;
};

export type Answer = { status: number; range: string; body: Record<string, unknown> };

/** Sends one request of a file's: its bytes from `at` on, or with `asks` none of them, to hear what there is. */
async function put({ session, address, signal, blob, progress, answersIn = silentFor }: Sending, at: number, asks: boolean): Promise<Answer> {
  if (!await reachesItsServer(session.token)) throw new NotSent("unreachable");
  const end = asks ? at : Math.min(blob.size, at + piece);
  return new Promise((resolve, reject) => {
    const request = new XMLHttpRequest();
    request.open("PUT", serverPath(address));
    const headers = new Headers();
    signRequest(headers, session);
    headers.forEach((value, name) => request.setRequestHeader(name, value));
    request.setRequestHeader("Content-Range", end > at ? `bytes ${at}-${end - 1}/${blob.size}` : `bytes */${blob.size}`);
    let last = Date.now();
    const stop = () => request.abort();
    let up = end === at;
    request.upload.onload = () => { up = true; };
    const watch = window.setInterval(() => { if (Date.now() - last > (up && end === blob.size ? answersIn : silentFor)) stop(); }, 5000);
    const over = () => {
      window.clearInterval(watch);
      signal?.removeEventListener("abort", stop);
    };
    request.upload.onprogress = (event) => {
      last = Date.now();
      progress?.(at + event.loaded);
    };
    request.onload = () => {
      over();
      const read = (name: string) => request.getResponseHeader(name) ?? "";
      const said = new Response(request.status === 204 || request.status === 308 ? null : request.responseText, { status: request.status,
        headers: ["x-leafen-session-token", "x-leafen-server"].flatMap((name): [string, string][] => (read(name) ? [[name, read(name)]] : [])) });
      let body: Record<string, unknown> = {};
      try {
        body = JSON.parse(request.responseText || "{}") as Record<string, unknown>;
      } catch {
        // A proxy's own page: its status says enough.
      }
      // Another server's answer, at the address for now, is none to this file (shared-web serverHere.ts).
      void answeredByItsServer(session.token, said).then((its) => {
        if (!its) return reject(new NotSent("unreachable"));
        void keepRenewedSignIn(said, session);
        resolve({ status: request.status, range: read("Range"), body });
      });
    };
    request.onerror = request.onabort = () => {
      over();
      reject(new NotSent(signal?.aborted ? "aborted" : "unreachable"));
    };
    signal?.addEventListener("abort", stop, { once: true });
    request.send(end > at ? blob.slice(at, end) : null);
  });
}

/**
 * Sends all of a file, and gives the answer to its last piece, or the server's
 * no. `has` reads of an answer how much the server has of it, undefined for the last.
 */
export async function sendPieces(sending: Sending, has: (answer: Answer) => number | undefined): Promise<Answer> {
  const { blob, signal, progress } = sending;
  for (let at = 0, asks = false, failed = 0, whole = 0; ;) {
    if (signal?.aborted) throw new NotSent("aborted");
    let answer: Answer | undefined;
    try {
      answer = await put(sending, at, asks);
    } catch (why) {
      if (why instanceof NotSent && why.code === "aborted") throw why;
    }
    const passes = !answer || answer.status >= 500 && answer.status !== 507 || answer.status === 408 || answer.status === 429;
    if (answer && !passes) {
      const there = answer.status < 400 ? has(answer) : undefined;
      if (there === undefined) return answer;
      // The rest goes on from there; all of it there, its file is still to be made, and is asked after.
      if (there > at) failed = 0;
      at = there;
      progress?.(at);
      asks = at >= blob.size;
      if (!asks && failed === 0) continue;
      if (asks) {
        // Being made, however long a slow disk takes it: the server says so each time, and that is no failure.
        whole ||= Date.now();
        if (Date.now() - whole > madeWithin) throw new NotSent("unreachable");
        failed = 0;
        await new Promise((go) => { window.setTimeout(go, askedAgain); });
        continue;
      }
    }
    if (failed >= rests.length) throw new NotSent("unreachable");
    const rest = rests[failed];
    failed += 1;
    await new Promise((go) => { window.setTimeout(go, rest); });
    if (passes) asks = true;
  }
}

/** Sends a file into the person's drive by the drive's own upload; whether there was room for it. */
export async function sendWhole(session: Session, blob: Blob, path: string, metadata: object): Promise<boolean> {
  const began = await fetchSignedIn(`${path}?uploadType=resumable`, { method: "POST",
    headers: { "Content-Type": "application/json", "X-Upload-Content-Type": "application/octet-stream", "X-Upload-Content-Length": String(blob.size) },
    body: JSON.stringify(metadata) }, session);
  const given = began.headers.get("Location");
  if (began.status === 403) return false;
  if (!began.ok || !given) throw new NotSent("failed");
  // Given in full; its path is this server's, wherever the page is read from.
  const at = new URL(given, window.location.origin);
  const answer = await sendPieces({ session, blob, address: at.pathname + at.search, answersIn: 10 * silentFor },
    ({ status, range }) => (status === 308 ? Number(/-(\d+)$/u.exec(range)?.[1] ?? -1) + 1 : undefined));
  if (answer.status === 403) return false;
  if (answer.status >= 300) throw new NotSent("failed");
  return true;
}

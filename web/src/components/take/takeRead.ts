import { useCallback, useEffect, useState } from "react";
import { bringInOperations } from "../../../../shared-web/src/bringInWire.generated";
import type { About } from "../../../../shared-web/src/takeLinkAsks";
import { API_ROOT } from "../../../../shared-web/src/signedInRequests";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { serverUrl } from "@/lib/serverOrigin";

const at = ({ path }: { path: string }, token: string, asked: Record<string, string> = {}) =>
  serverUrl(`${API_ROOT}${path.replace("{token}", encodeURIComponent(token))}${Object.keys(asked).length ? `?${new URLSearchParams(asked)}` : ""}`);

/** The address the file a link gives is downloaded from: the one shown, by its fingerprint. */
export const takeFile = (token: string, file: string) => at(bringInOperations.takeFile, token, file ? { sha256: file } : {});
/** The link itself, as it is handed on. */
export const takeLink = (token: string) => serverUrl(`/take/${encodeURIComponent(token)}`);

/**
 * What a link says of what it gives: read, with its file's fingerprint; on its way, `packing` where the server makes the
 * file of it first; gone — turned off, stopped, or what it gave deleted —; or not read.
 */
export type TakeRead = { is: "coming"; packing?: boolean } | { is: "there"; about: About; file: string } | { is: "gone" } | { is: "unread" };

/** How long the server says to wait before asking again. */
const waitMs = (answer: Response) => Math.min(Math.max(Number(answer.headers.get("Retry-After")) || 2, 1), 60) * 1_000;
/** A making that goes on past this is no longer waited for. */
const packsForMs = 15 * 60_000;

/** One reading of a link, asked again by itself while its file is made: from when it was first asked, so that what is changed on and on can be had. */
async function readTake(token: string, signal: AbortSignal, waiting: () => void): Promise<TakeRead> {
  const began = Date.now();
  let first: Record<string, string> = {};
  for (;;) {
    const answer = await fetch(at(bringInOperations.readTake, token, first), { signal, credentials: "omit", referrerPolicy: "no-referrer", cache: "no-store" });
    if (answer.status === 404 || answer.status === 410) return { is: "gone" };
    if (answer.status !== 503 || Date.now() - began > packsForMs) {
      const about = answer.ok ? await answer.json() as About : null;
      return about && Array.isArray(about.parts) ? { is: "there", about, file: (answer.headers.get("ETag") ?? "").replace(/^W\/|"/gu, "") } : { is: "unread" };
    }
    const asked = answer.headers.get("Leafen-Take-Asked");
    if (asked) first = { asked };
    waiting();
    await new Promise((done) => window.setTimeout(done, waitMs(answer)));
    signal.throwIfAborted();
  }
}

/** Reads what a link gives, for anyone who has it, signed in or not; again by itself once a server that didn't answer may. */
export function useTakeRead(token: string): { read: TakeRead; again: () => void } {
  const [read, setRead] = useState<TakeRead>({ is: "coming" });
  const [turn, setTurn] = useState(0);
  const again = useCallback(() => setTurn((now) => now + 1), []);
  useEffect(() => {
    const stop = new AbortController();
    // What is shown stands till what it is now comes.
    setRead((now) => (now.is === "there" ? now : { is: "coming" }));
    readTake(token, stop.signal, () => setRead((now) => (now.is === "there" ? now : { is: "coming", packing: true })))
      .catch((): TakeRead => ({ is: "unread" })).then((now) => stop.signal.aborted || setRead(now));
    return () => stop.abort();
  }, [token, turn]);
  useEffect(() => (read.is === "unread" ? retryWhenServerMayAnswer(again) : undefined), [read.is, again]);
  return { read, again };
}

/** Whether the file shown can still be downloaded: "changed" once what the link gives is something else and the one shown is no longer kept. */
export async function fileStands(address: string): Promise<"stands" | "changed" | "not"> {
  try {
    const answer = await fetch(address, { headers: { Range: "bytes=0-0" }, credentials: "omit", referrerPolicy: "no-referrer", cache: "no-store" });
    void answer.body?.cancel();
    return answer.ok ? "stands" : answer.status === 412 || answer.status === 404 || answer.status === 410 ? "changed" : "not";
  } catch {
    return "not";
  }
}

/** The link that lets other Leafens take the published page shown (`pageId`), by its address; "" while there is none. */
export function useTakeAt(pageId: string): string {
  const [token, setToken] = useState("");
  useEffect(() => {
    setToken("");
    if (!pageId) return undefined;
    const stop = new AbortController(), { origin, pathname } = window.location;
    void fetch(at(bringInOperations.takeAt, "", { address: `${origin}${pathname}` }), { signal: stop.signal, credentials: "omit" })
      .then(async (answer) => (answer.ok ? (await answer.json() as { token?: string }).token ?? "" : ""))
      .catch(() => "").then((found) => stop.signal.aborted || setToken(found));
    return () => stop.abort();
  }, [pageId]);
  return token;
}

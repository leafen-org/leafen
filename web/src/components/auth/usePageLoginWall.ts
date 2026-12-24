import { useEffect, useState } from "react";
import { routeInfoFromPath } from "@/lib/router";
import { serverPath } from "@/lib/serverOrigin";
import { afterPageMade } from "@/lib/pagesNotYetMade";

/** The workspace a page is in, its icon, and where its app opens when it is an app's own (workspaceApp.ts). */
export type PageWorkspace = { name: string; icon?: string; appSlug?: string; appPlatform?: boolean };

/**
 * A read of a page's workspace the server didn't answer about the page: it
 * turned the read away for now (too many requests, its memory settling), it
 * failed, or it couldn't be reached. Nothing is known of the page then, so
 * it is asked again, after the wait the server named when it named one.
 */
class PageWorkspaceUnread extends Error {
  constructor(readonly waitMs?: number) {
    super("The page's workspace wasn't read.");
  }
}

// What the server answers someone signed out about a page's address
// (page_login_wall.go): its status, the wait it named, and its body —
// undefined where the body wasn't JSON.
type WallAnswer = { status: number; waitMs?: number; body: unknown };

// A start at a page's address signed out asks it twice — whether there is
// such a page at all (App.tsx) and, as the sign-in screen opens, the page's
// workspace — a moment apart, the second as the first was answered
// (2026-12-22: 110–140 ms apart on a NAS-class server). One answer serves
// both: read once, it is taken by whoever asks for it while it is out and
// for a while after, as the start read it a moment ago (the gates' standing
// read, AuthenticatedAccountGates.tsx). An answer that says nothing of the
// page — turned away, failed, unreadable — isn't kept.
const WALL_READ_WITHIN_MS = 15_000;
const wallReads = new Map<string, { at: number; answer: Promise<WallAnswer> }>();

function answersOfPage(read: WallAnswer): boolean {
  return read.status === 404 || (read.status >= 200 && read.status < 300 && read.body !== undefined);
}

async function askWall(pageId: string): Promise<WallAnswer> {
  const response = await fetch(serverPath(`/api/leafen/v1/page-login-wall/${encodeURIComponent(pageId)}`));
  const seconds = Number(response.headers.get("Retry-After"));
  const body: unknown = await response.json().catch(() => undefined);
  return { status: response.status, ...(Number.isFinite(seconds) && seconds > 0 ? { waitMs: seconds * 1000 } : {}), body };
}

// The page's answer, read for every asker of this start at once; an asker
// that stops stops only its own wait.
function readLoginWall(pageId: string, signal?: AbortSignal | null): Promise<WallAnswer> {
  let kept = wallReads.get(pageId);
  if (!kept || Date.now() - kept.at >= WALL_READ_WITHIN_MS) {
    const asked = { at: Date.now(), answer: askWall(pageId) };
    const drop = () => { if (wallReads.get(pageId) === asked) wallReads.delete(pageId); };
    asked.answer.then((read) => { if (!answersOfPage(read)) drop(); }, drop);
    wallReads.set(pageId, asked);
    kept = asked;
  }
  const { answer } = kept;
  if (!signal) return answer;
  return new Promise<WallAnswer>((resolve, reject) => {
    const stop = () => reject(signal.reason ?? new DOMException("Aborted", "AbortError"));
    if (signal.aborted) return stop();
    signal.addEventListener("abort", stop, { once: true });
    void answer.then(resolve, reject).finally(() => signal.removeEventListener("abort", stop));
  });
}

// A page made on this device is asked about once the server made it
// (pagesNotYetMade). Only the server's answer about the address says the page
// isn't there; a read turned away or failed says nothing of it (2026-12-06: a
// guest on a busy server was told an existing page couldn't be found).
async function readPageWorkspace(pageId: string, signal: AbortSignal): Promise<PageWorkspace> {
  await afterPageMade(pageId, signal);
  const read = await readLoginWall(pageId, signal).catch((error: unknown) => {
    if (signal.aborted) throw error;
    throw new PageWorkspaceUnread();
  });
  if (read.status === 408 || read.status === 425 || read.status === 429 || read.status >= 500) throw new PageWorkspaceUnread(read.waitMs);
  const ok = read.status >= 200 && read.status < 300;
  if (ok && read.body === undefined) throw new PageWorkspaceUnread();
  const answer = ok ? read.body as LoginWallAnswer : null;
  return { ...workspaceOf(answer), ...(answer?.appSlug ? { appSlug: answer.appSlug, ...(answer.appPlatform === true ? { appPlatform: true } : {}) } : {}) };
}

// How long a read that wasn't answered waits before it is asked again: the
// server's own wait when it named one, else twice the last, from 1 s to 16 s.
function readAgainAfter(error: unknown, tries: number): number {
  const named = error instanceof PageWorkspaceUnread ? error.waitMs : undefined;
  return Math.min(named ?? 1000 * 2 ** tries, named ? 60_000 : 16_000);
}

type LoginWallAnswer = { workspaceName?: string; workspaceIcon?: string; appSlug?: string; appPlatform?: boolean } | null;

function workspaceOf(answer: LoginWallAnswer): PageWorkspace {
  return { name: answer?.workspaceName ?? "", ...(answer?.workspaceIcon ? { icon: answer.workspaceIcon } : {}) };
}

/**
 * A page's workspace, undefined until read, its name empty for a page the
 * server doesn't have. A read the server didn't answer is asked again, and
 * the page stays unread till one is answered.
 */
export function usePageWorkspace(pageId: string) {
  const [read, setRead] = useState<{ pageId: string; workspace: PageWorkspace } | null>(null);
  useEffect(() => {
    const controller = new AbortController();
    let timer: number | undefined;
    const ask = (tries: number) => {
      void readPageWorkspace(pageId, controller.signal)
        .then(workspace => setRead({ pageId, workspace }))
        .catch((error: unknown) => {
          if (!controller.signal.aborted) timer = window.setTimeout(() => ask(tries + 1), readAgainAfter(error, tries));
        });
    };
    ask(0);
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [pageId]);
  return read?.pageId === pageId ? read.workspace : undefined;
}

// A members' form's link names its workspace as a page's address does (page_login_wall.go); any other form none.
export async function readFormWorkspace(token: string, signal: AbortSignal): Promise<PageWorkspace> {
  const response = await fetch(serverPath(`/api/leafen/v1/form-login-wall/${encodeURIComponent(token)}`), { signal });
  return workspaceOf(response.ok ? await response.json() as LoginWallAnswer : null);
}

/**
 * The workspace a page waits in, for the sign-in screen at that page's
 * address to name and head with its icon — a
 * members' form's link's too. None anywhere else, or for a
 * page or form the server doesn't know.
 */
export function usePageLoginWall(enabled = true): PageWorkspace | null {
  const [workspace, setWorkspace] = useState<PageWorkspace | null>(null);
  useEffect(() => {
    if (!enabled) return undefined;
    const route = routeInfoFromPath(window.location.pathname);
    if (route.kind !== "page" && route.kind !== "form") return undefined;
    const controller = new AbortController();
    void (route.kind === "page" ? readPageWorkspace(route.pageId, controller.signal) : readFormWorkspace(route.formToken, controller.signal))
      .then((read) => { if (read.name) setWorkspace(read); })
      .catch(() => undefined);
    return () => controller.abort();
  }, [enabled]);
  return enabled ? workspace : null;
}

// A page's id, as page addresses carry it (with its dashes or without).
const PAGE_ID = /^[0-9a-f]{8}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{12}$/iu;

/**
 * Whether the server answers, to someone signed out, that it has no such
 * page (page_login_wall.go). Any other answer, or none, says nothing of it.
 */
export async function pageMissingSignedOut(pageId: string, signal?: AbortSignal): Promise<boolean> {
  if (!PAGE_ID.test(pageId)) return false;
  await afterPageMade(pageId, signal);
  const read = await readLoginWall(pageId, signal);
  if (read.status !== 404) return false;
  return (read.body as { error?: { code?: string } } | null | undefined)?.error?.code === "LEAFEN_PAGE_NOT_FOUND";
}

/**
 * Whether the page at this address is one the server doesn't have — never
 * made, deleted, or on its way out (page_login_wall.go answers such a page
 * as missing) — for the screen signed out to say so rather than ask to sign in to a page
 * there is none of. A page's address that carries an invitation is left to
 * the invitation, and any other answer — the server unreachable, an address
 * that isn't a page's — keeps the sign-in.
 */
export function useSignedOutPageGone(enabled: boolean): boolean {
  const [gone, setGone] = useState(false);
  useEffect(() => {
    setGone(false);
    if (!enabled || /(^|[#&])invitation=/u.test(window.location.hash.slice(1))) return undefined;
    const route = routeInfoFromPath(window.location.pathname);
    // An address that isn't a page's id at all keeps the sign-in.
    if (route.kind !== "page" || !PAGE_ID.test(route.pageId)) return undefined;
    const controller = new AbortController();
    void pageMissingSignedOut(route.pageId, controller.signal)
      .then((missing) => { if (missing) setGone(true); })
      .catch(() => undefined);
    return () => controller.abort();
  }, [enabled]);
  return enabled && gone;
}

import { AnotherServerError, anothersPlace } from "../../../shared-web/src/serverHere";
import { api } from "@/api";
import { LeafenApiError } from "@/apiTransport";
import { pageMissingSignedOut } from "@/components/auth/usePageLoginWall";
import { letGoOfAnothersSignIns } from "@/lib/anotherServer";
import { loadSession } from "@/lib/authSessionStore";
import {
  askAboutRestoredServer, dataEpochFor, listensForServerRestored, noteRestoreChosenHere, readServerDataEpoch,
  reportServerRestored, restoredServerEpoch, serverWasRestored,
} from "@/lib/dataEpoch";
import { peekedPageId } from "@/lib/pagePeek";
import { PAGES_PATH, routeInfoFromPath } from "@/lib/router";
import { serverPath } from "@/lib/serverOrigin";
import { onSignedOutResponse } from "@/lib/signedOutResponse";
import type { Session } from "@/types";

// A window opened afresh on the server's restored data — the one that had it
// restored, and any that takes it anew (ServerRestoredDialog) — comes back
// where it was while that is still there. A page the restore took away isn't
// shown as not found (2026-11-21: the window came back on "페이지 찾지
// 못함"): the window opens the pages' entrance, where the workspace's start page opens what
// is still there (useStartPage), and a page open over it that is gone closes.
// Data restored from another server may not hold this window's account, nor
// an older copy its sign-in (401): the window then opens signed out, where the
// restored server's sign-in or first setup shows — at the page's address when
// the restored data has that page, for the sign-in to come back to it, and
// home when it hasn't, rather than "페이지 찾지 못함" at an address of the
// server it was before (2026-12-06).

async function gone(session: Session, pageId: string): Promise<boolean> {
  return api.readPage(session, pageId).then(
    () => false,
    (error: unknown) => {
      // The restored data is another server's, which is asked nothing with this sign-in.
      if (error instanceof AnotherServerError) return pageMissingSignedOut(pageId);
      if (!(error instanceof LeafenApiError)) return false;
      if (error.status === 401) return pageMissingSignedOut(pageId);
      return error.status === 404;
    },
  );
}

// A reset opens the pages' entrance instead, where the owner makes the
// server's first workspace (ServerResetSection).
let restoredOpensAt: string | null = null;

/** Where the window opens on the new data, rather than where it was; null for where it was. */
export function openRestoredServerAt(path: string | null): void {
  restoredOpensAt = path;
}

/** Opens the window afresh on the restored data, where it was or at home. */
export async function openRestoredAfresh(session: Session): Promise<void> {
  if (restoredOpensAt) {
    window.location.replace(restoredOpensAt);
    return;
  }
  const here = new URL(window.location.href);
  const route = routeInfoFromPath(here.pathname);
  const peeked = peekedPageId(here.searchParams.get("p"));
  const [page, peek] = await Promise.all([
    route.kind === "page" ? gone(session, route.pageId).catch(() => false) : false,
    peeked ? gone(session, peeked).catch(() => false) : false,
  ]);
  if (page) {
    window.location.replace(PAGES_PATH);
    return;
  }
  if (peek) {
    here.searchParams.delete("p");
    here.searchParams.delete("pm");
    window.location.replace(here.toString());
    return;
  }
  window.location.reload();
}

// The window that asks for a restore of a server that starts itself again
// waits, from that moment, for the server to answer on the restored data, and
// then opens it afresh. The wait is the page's own, not the settings
// screen's: a server that starts again within a second of its restore being
// together may never let that screen see it waiting, and data from another
// server, which may not hold this window's sign-in, ends the sign-in with the
// first request it answers, taking the screen down with it (2026-12-06: the
// window stayed signed out at the address of a page the restored data didn't
// have). Such an end says the server is back, so it opens the restored server
// afresh at once. While the sign-in holds, the question about this device's
// copies (ServerRestoredDialog) takes the restored data as chosen here and
// opens it afresh in one go, rather than after the window opened it once more
// (a press made between the two was lost).
const RESTART_POLL_MS = 1000;
// Once the server starts again, past this an answering server is opened
// afresh whatever it is: the page then says how it stands. A restore still
// being put together is waited for longer, and only its new data opens it.
const RESTART_LIMIT_MS = 5 * 60 * 1000;
const RESTORE_LIMIT_MS = 60 * 60 * 1000;

type Wait = {
  session: Session;
  // The history the server's data was in as the wait began: another than the copies' here, for a window whose question
  // about an earlier restore was put off. Compared with the copies', the server read as back before it had stopped.
  before: string | null;
  // The restore is together and the server starts again.
  restarting: boolean;
  wentAway: boolean;
  deadline: number;
  timer: number;
  // The question about the copies opens the restored data, the sign-in holding.
  handed: boolean;
  over: boolean;
  look: () => void;
  stopListening: () => void;
};

let waiting: Wait | null = null;
// The question about the copies took the restored data in this page, opened
// before the restore it had made.
let handedHere = false;

/**
 * Waits, for the rest of this page's life, for the server to answer on the
 * data restored from this window, then opens it afresh: "asked" from the
 * request, "restarting" once the restore is together and the server starts
 * itself again, "back" once it has started again here.
 */
export function awaitRestoredServer(session: Session, phase: "asked" | "restarting" | "back" = "asked"): void {
  let wait = waiting;
  if (!wait || wait.session.user.id !== session.user.id) {
    stopAwaitingRestoredServer();
    wait = startWaiting(session);
  }
  // Seen away before now, the server hadn't started again yet.
  if (phase !== "asked" && !wait.restarting) {
    wait.restarting = true;
    wait.wentAway = false;
    wait.deadline = Date.now() + RESTART_LIMIT_MS;
  }
  if (phase === "back" && !wait.handed) {
    wait.wentAway = true;
    window.clearTimeout(wait.timer);
    wait.look();
  }
}

/** The restore asked here stopped, or waits to be started by hand: nothing to wait for. */
export function stopAwaitingRestoredServer(): void {
  if (waiting) end(waiting);
}

/** Whether this window waits for the server it had restored, whose new data it then takes itself. */
export function awaitsRestoredServer(): boolean {
  return waiting !== null;
}

/**
 * Whether the server found back on other data is the one this window waits
 * for, which then opens it: another of its reads may hear of the new data a
 * moment before the wait looks, and asked about by itself the question was
 * answered only for the window to open afresh and ask once more (2026-12-30).
 */
export function awaitedServerBack(userId: string, epoch: string | null): boolean {
  const wait = waiting;
  if (!wait || wait.handed || wait.over || wait.session.user.id !== userId) return false;
  if (!epoch) wait.look();
  else if (changed(wait, epoch)) open(wait, epoch, false);
  else return false;
  return true;
}

/**
 * Whether this page was opened before the restore this window had made, whose
 * data its question about the copies takes: one that asks opens afresh first.
 */
export function restoredAfterOpening(): boolean {
  return handedHere;
}

function end(wait: Wait) {
  if (waiting === wait) waiting = null;
  wait.over = true;
  window.clearTimeout(wait.timer);
  wait.stopListening();
}

function startWaiting(session: Session): Wait {
  const userId = session.user.id;
  const wait: Wait = {
    session, before: serverWasRestored(userId) ? restoredServerEpoch(userId) : dataEpochFor(userId), restarting: false, wentAway: false, deadline: Date.now() + RESTORE_LIMIT_MS,
    timer: 0, handed: false, over: false, look: () => undefined, stopListening: () => undefined,
  };
  waiting = wait;
  const next = () => {
    if (wait.over || wait.handed) return;
    if (Date.now() < wait.deadline) wait.timer = window.setTimeout(wait.look, RESTART_POLL_MS);
    else end(wait);
  };
  wait.look = () => {
    if (wait.over || wait.handed) return;
    // At the server's address: an app window's own page answers every path (2026-11-23).
    fetch(serverPath("/api/leafen/v1/health"), { cache: "no-store" }).then(async (response) => {
      if (wait.over || wait.handed) return;
      const body = response.ok ? await response.json().catch(() => null) as { dataEpoch?: unknown } | null : null;
      const epoch = typeof body?.dataEpoch === "string" && body.dataEpoch ? body.dataEpoch : null;
      // A server that starts again in place may never be seen away (2026-11-05:
      // the screen stayed on "다시 시작하는 중"): its data's new epoch tells it too.
      if (response.ok && (changed(wait, epoch) || (wait.restarting && (wait.wentAway || Date.now() >= wait.deadline)))) {
        open(wait, epoch, false);
        return;
      }
      if (!response.ok) wait.wentAway = true;
      next();
    }, (error: unknown) => {
      if (error instanceof AnotherServerError) {
        void openAsAnother(wait, next);
        return;
      }
      wait.wentAway = true;
      next();
    });
  };
  // This account's sign-in ended: the server answers again, on data that no
  // longer holds it — or the screen the question was handed to goes with it.
  wait.stopListening = onSignedOutResponse((token) => {
    if (wait.over || (token !== session.token && token !== loadSession()?.token)) return;
    void readServerDataEpoch().catch(() => null).then((epoch) => {
      if (wait.handed || changed(wait, epoch)) open(wait, epoch, true);
    });
  });
  wait.timer = window.setTimeout(wait.look, RESTART_POLL_MS);
  return wait;
}

// Data brought in from another server makes this one that server, by its own
// number: the address answers as another server than this window's sign-in is
// of, which any other window takes for one that is there for a while and goes
// on waiting for its own (shared-web/src/serverHere.ts). This window asked for
// it, so its sign-in goes as at a refusal, and it opens on the restored data.
async function openAsAnother(wait: Wait, lookAgain: () => void): Promise<void> {
  await letGoOfAnothersSignIns();
  if (anothersPlace(loadSession()?.token ?? "")) lookAgain();
  else open(wait, await readServerDataEpoch().catch(() => null), true);
}

function changed(wait: Wait, epoch: string | null): boolean {
  return Boolean(wait.before && epoch && epoch !== wait.before);
}

function open(wait: Wait, epoch: string | null, signedOut: boolean) {
  if (wait.over) return;
  const userId = wait.session.user.id;
  // This window had it restored: it opens on the new data (lib/dataEpoch.ts).
  if (!wait.handed) noteRestoreChosenHere(userId, epoch);
  if (!signedOut && !wait.handed && epoch && changed(wait, epoch) && listensForServerRestored(userId)) {
    wait.handed = true;
    handedHere = true;
    window.clearTimeout(wait.timer);
    wait.timer = window.setTimeout(() => end(wait), RESTART_LIMIT_MS);
    const told = serverWasRestored(userId) && restoredServerEpoch(userId) === epoch;
    reportServerRestored(userId, epoch);
    if (told) askAboutRestoredServer(userId);
    return;
  }
  end(wait);
  void openRestoredAfresh(wait.session);
}

import { reloadKeepingPlace } from "@/lib/reloadKeepingPlace";
import { atWorkInFrame } from "../../../shared-web/src/appFiles";
import { awayOnlyForWhatWasSent, newLoadAnswers, onServerAnswersAgain, serverAway, serverHealthOrSilence } from "./serverAnswers";
import { whenStartAnswered } from "./startSettled";
import { changesInFlight, requestsInFlight } from "./requestDeadline";
import { newestWorkerInCharge } from "./workerTakeOver";

// What a tab can't mend in place (a new build went up, or it started while
// the server didn't answer and read only part of what it shows) it mends by
// reloading by itself, once that takes nothing from the person: nothing they
// have been at for a while (typing, clicking, scrolling or moving the
// pointer: one reading a page is at it too), no window, menu or field of
// theirs open, nothing being sent or played, and nothing that asks before
// leaving. Text on a page is kept as it is typed, so an editor in hand is no
// reason to wait. Tabs go spread over a minute, not all at once, and a tab
// that keeps coming back here stops, so a server that stays away can't keep
// it reloading. A reload asked for can be withdrawn while it waits (the
// screen's code that it was for came after all).

const QUIET_MS = 10_000;
const CHECK_MS = 5_000;
const SPREAD_MS = 60_000;
const COUNT_KEY = "leafen:rest-reloads";
const MOST_RELOADS = 3;
const COUNT_WINDOW_MS = 10 * 60_000;
// How long a reload that may go waits for the newest build's worker to come
// in charge (workerLetsGo).
const WORKER_WAIT_MS = 30_000;

let lastActivity = Date.now();
let listening = false;
// "waiting" for the next look, "looking" while one asks, "done" once a
// reload went (or was refused as one too many): the tab stops then.
let loop: "off" | "waiting" | "looking" | "done" = "off";
let timer = 0;

// Reads out keep the tab from rest only where `readsHold`: those of a page
// whose requests hear nothing at all, while a new load is answered, wait on
// nothing that comes (reloadLands). Changes being sent always hold it.
function atRest(readsHold: boolean) {
  if (Date.now() - lastActivity < QUIET_MS || changesInFlight() > 0 || (readsHold && requestsInFlight() > 0)) return false;
  // One drawn ahead and kept hidden (the page's "…" menu, TopBarPageMenu: React hides it by its style) is no open one,
  // nor the card of a window whose code didn't come (ScreenLoadBoundary): the reload is what opens that window.
  if ([...document.querySelectorAll('[role="dialog"],[role="alertdialog"],[role="menu"],[role="listbox"]')]
    .some((open) => !open.closest('[style*="display: none"],[data-screen-load-failed]'))) return false;
  // What is typed in an app's block or a plugin's frame isn't the page's to
  // keep, and its keys aren't heard here: the focus in a frame holds the
  // reload, as it holds a service's (shared-web/src/appFiles.ts).
  if (atWorkInFrame()) return false;
  const active = document.activeElement;
  // A page's text, its title and a database row page's title keep what is
  // typed (the row title saves as the typing pauses and as the tab hides):
  // a caret left in one is no reason to wait (2026-11-07: every row page, a
  // new one's title holding the caret, stayed on the old build for good).
  if (active?.matches('input,textarea,select,[contenteditable="true"]')
    && !active.closest("[data-editor-page],[data-page-title-editor],[data-row-page-title]")) return false;
  if ([...document.querySelectorAll<HTMLMediaElement>("audio,video")].some((media) => !media.paused)) return false;
  // Whatever would ask before the page goes has something unsaved.
  const leaving = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(leaving);
  return !leaving.defaultPrevented;
}

/** Whether the tab could be loaded again now with nothing taken from the person, for a page that goes on to the server's new address by itself. */
export const tabAtRest = (): boolean => atRest(true);

// Why each reload at rest was asked for (2026-11-14: three a minute apart
// left only their times, and their cause had to be found in the server's log).
type RestReload = { at: number; why: string[] };
// The reloads asked for and not withdrawn, each with whether it may go while
// the tab shows, and whether only where the page is stuck (reloadLands).
type Ask = { why: string; shown: boolean; stuckOnly: boolean };
const asks = new Set<Ask>();

function mayReloadAgain() {
  try {
    const now = Date.now();
    const kept = JSON.parse(sessionStorage.getItem(COUNT_KEY) ?? "[]") as Array<number | RestReload>;
    const recent = kept.map((entry) => (typeof entry === "number" ? { at: entry, why: [] } : entry))
      .filter(({ at }) => now - at < COUNT_WINDOW_MS);
    if (recent.length >= MOST_RELOADS) return false;
    sessionStorage.setItem(COUNT_KEY, JSON.stringify([...recent, { at: now, why: [...new Set([...asks].map((ask) => ask.why))] }]));
    return true;
  } catch {
    return false;
  }
}

// Whether the server's worker is still to be asked for since a reload was asked.
let askWorker = false;
function takeAskWorker() {
  const ask = askWorker;
  askWorker = false;
  return ask;
}

function noteActivity() {
  lastActivity = Date.now();
}

// When a reload that may go first waited for the worker; 0 while none has.
let workerWaitSince = 0;

/**
 * Whether the reload goes now as far as the offline worker goes: once the
 * server's newest worker is in charge (newestWorkerInCharge), or once it has
 * waited WORKER_WAIT_MS for one. Behind a worker whose install doesn't end,
 * the look never answered and the tab waited for good, every reload asked
 * for later too (2026-12-10: an iPhone home screen web app asked to reload
 * for a language chosen elsewhere stayed as it was five minutes and more,
 * Chrome until it ended the install itself, five minutes on). Pages come from
 * the server first, the worker in charge or not (public/sw.js).
 */
async function workerLetsGo() {
  workerWaitSince ||= Date.now();
  const left = workerWaitSince + WORKER_WAIT_MS - Date.now();
  return left <= 0 || await newestWorkerInCharge(takeAskWorker(), left) || Date.now() - workerWaitSince >= WORKER_WAIT_MS;
}

/**
 * How a reload now lands on the app rather than on the browser's error page:
 * "answers" where the server answers this page's question; "stuck" where the
 * question heard nothing at all — which says nothing of the server, this
 * page's own requests being what may be stuck — and a new load beside the
 * page gets its answer (serverAnswers.ts newLoadAnswers): this page's reads
 * then wait on nothing that comes. A page link's first load in an app's own
 * browser could stay stuck so, its screen's code never coming, while a
 * reload opened the page (2026-12-04). Null — the reload waits — where the
 * server is away, brings its data up to date, or is silent to a new load
 * too: a tab behind others that a new build reloads while the network is
 * stopped would be left on the browser's error page.
 */
async function reloadLands(): Promise<"answers" | "stuck" | null> {
  const health = await serverHealthOrSilence();
  if (health === "answers") return "answers";
  return health === "silent" && await newLoadAnswers() ? "stuck" : null;
}

function wait(ms: number) {
  loop = "waiting";
  timer = window.setTimeout(() => void look(), ms);
}

async function look() {
  loop = "looking";
  // Whether a reload asked for may go where it would land so (none given: before that is known).
  const goes = (lands?: "answers" | "stuck") => [...asks]
    .some((ask) => (ask.shown || document.visibilityState === "hidden") && !(lands === "answers" && ask.stuckOnly));
  // A tab that reloads while the server is away may find it can't start: a
  // new build's modules come from the server until they are kept
  // (2026-11-05: a tab behind others went to the error screen in an outage).
  // It lands on the server's build only once that build's offline worker
  // is in charge: made while the worker before still was, as a new one
  // waits for that one's quiet moment, a reload the server was slow to
  // answer came back on the build before from that worker's copy, and
  // reloaded again for the new one some 20 seconds after (2026-11-14). The
  // server's worker is asked for first; one on its way is waited for, for a
  // while (workerLetsGo).
  // Asked first with the reads out set aside, and once more as it goes: the
  // person may have come back meanwhile.
  const lands = goes() && atRest(false) ? await reloadLands() : null;
  if (lands && goes(lands) && await workerLetsGo() && goes(lands) && atRest(lands === "answers")) {
    loop = "done";
    if (mayReloadAgain()) reloadKeepingPlace();
    return;
  }
  if (asks.size) wait(CHECK_MS);
  else stopLooking();
}

function stopLooking() {
  loop = "off";
  workerWaitSince = 0;
}

/**
 * Reloads this tab when it is at rest: only behind other windows, unless
 * `shown` lets it where it shows too; with `stuckOnly`, only where this
 * page's own question to the server hears nothing while a new load is
 * answered (reloadLands), not where the page hears the server. `why` is kept
 * with the reload's time. Returns the withdrawal: once every reload asked
 * for is withdrawn, the tab waits for none.
 */
export function reloadWhenAtRest({ shown, why, stuckOnly = false }: { shown: boolean; why: string; stuckOnly?: boolean }): () => void {
  const ask: Ask = { why, shown, stuckOnly };
  asks.add(ask);
  askWorker = true;
  if (!listening) {
    listening = true;
    for (const event of ["keydown", "pointerdown", "pointermove", "wheel", "scroll", "input"]) {
      window.addEventListener(event, noteActivity, { capture: true, passive: true });
    }
  }
  if (loop === "off") wait(Math.random() * SPREAD_MS);
  return () => {
    asks.delete(ask);
    if (asks.size || loop !== "waiting") return;
    window.clearTimeout(timer);
    stopLooking();
  };
}

// As long as a tab takes to read what it starts with.
const STARTING_MS = 30_000;

/**
 * A tab whose first reads the server didn't answer reads them all once it
 * does: what the first screen reads once (its path, its sharing, the backup
 * band) is read again nowhere else. One whose start had every answer it asked
 * for (startSettled.ts whenStartAnswered, the server not away then) has
 * nothing to mend: what goes on after its start mends itself as the server
 * answers again, as a tab's that lost it later does, and its reload only
 * took the place and the drawn page from the person (2026-11-19: a server
 * lost 7 s after a table page showed reloaded the tab as it came back). Nor
 * has one whose reads were answered and what it sent wasn't: behind a network
 * that blocks what is sent, an idle tab reloaded every quarter of a minute.
 */
export function reloadAfterStartWithoutServer() {
  let startAnswered = false;
  whenStartAnswered(() => { startAnswered = !serverAway() || awayOnlyForWhatWasSent(); });
  onServerAnswersAgain((awaySince) => {
    if (!startAnswered && awaySince < STARTING_MS && !awayOnlyForWhatWasSent()) reloadWhenAtRest({ shown: true, why: "start-without-server" });
  });
}

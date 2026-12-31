import { serverChosenForPage, serverIdentity, serverPath } from "./serverOrigin";
import { answerIsNotLeafen, answerRefusesTheWay, noteAddressNotLeafen, noteLeafenAnswered, pageInPlaceOfAnswer } from "./addressNotLeafen";
import { noteServerAnsweredAt, noteServerAwayAt, serverAwaySince } from "./serverAwayMemory";

// Whether the server answers, as the app's own requests find it: a request it
// gave no answer to (or refused for now, a limit to wait out) and the next one
// it did answer are the two ends of a time it was away. This alone says the
// app is offline: the browser's own word on its network (navigator.onLine,
// "offline") is no answer from a server on this computer or its network,
// which goes on answering a browser that says it has none (2026-11-14: with
// the network off, the top bar said "오프라인 — 서버에 연결되어 있지 않습니다"
// while every edit was saved). The browser's word only has the server asked.

let awaySince: number | null = null;
// Whether all that went unanswered since was something sent, nothing read: a network may let reads through and block the rest.
let awayForSentOnly = false;
// When it last answered again after one was not answered.
let answeredAgainAt = Number.NEGATIVE_INFINITY;
// This device's memory of the server away is cleared at its first answer here.
let answeredHere = false;
const listeners = new Set<(awaySince: number) => void>();
const awayListeners = new Set<() => void>();

/** Notes the server away, as a request found it; `sent`, one that sends something. */
export function noteServerAway(sent = false) {
  // What this device knows goes on while requests keep finding it away (serverAwayMemory.ts).
  noteServerAwayAt(serverIdentity());
  awayForSentOnly = sent && (awaySince === null || awayForSentOnly);
  if (awaySince !== null) return;
  awaySince = performance.now();
  askTillAnswered();
  for (const listener of [...awayListeners]) listener();
}

export function noteServerAnswered() {
  noteLeafenAnswered();
  if (awaySince === null && answeredHere) return;
  answeredHere = true;
  noteServerAnsweredAt(serverIdentity());
  if (awaySince === null) return;
  const since = awaySince;
  awaySince = null;
  answeredAgainAt = performance.now();
  clearTimeout(nextAsk);
  for (const listener of [...listeners]) listener(since);
}

/** Whether the app's requests last found the server away, until one is answered again. */
export function serverAway(): boolean {
  return awaySince !== null;
}

/** Whether the server, found away, answered again within the last `ms`: who starts to wait for that just now came too late to hear it. */
export function answeredAgainWithin(ms: number): boolean {
  return awaySince === null && performance.now() - answeredAgainAt < ms;
}

/** Whether the last time the server was away, going on or over, was found by nothing that reads. */
export function awayOnlyForWhatWasSent(): boolean {
  return awayForSentOnly;
}

/**
 * How long the server has not answered, in ms, while this window has had no
 * answer from it yet — opened, opened again or switched to while it was down:
 * since this device found it so where that goes on — another window, the
 * server accounts' check, or this one before it opened again
 * (serverAwayMemory.ts). 0 once it has answered here: a connection lost while
 * working keeps its own quiet time.
 */
export function serverAwayBeforeAnsweredMs(now = Date.now()): number {
  if (awaySince === null || answeredHere) return 0;
  const here = now - (performance.now() - awaySince);
  const known = serverAwaySince(serverIdentity(), now);
  return Math.max(0, now - Math.min(here, known ?? here));
}

/** Hears the server answer again, with when it stopped, as `performance.now()` read then. */
export function onServerAnswersAgain(listener: (awaySince: number) => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/** Hears the server stop answering. */
export function onServerAway(listener: () => void) {
  awayListeners.add(listener);
  return () => {
    awayListeners.delete(listener);
  };
}

// How far the server is, as its answers find it: how long the last few took
// to start coming, the quickest of them its round trip (a slower one waited
// for the server's work or a free connection besides). What takes a silent
// server for gone waits a few of its round trips instead where those are
// longer (answerWaitMs): a server 2–5 seconds away answers as a near one
// does, only later (2026-11-18: a page's room was given up while it came,
// and the top bar said "오프라인" while every request was answered). One that
// took longer than any round trip waited out a network that stopped, or the
// server's work: the requests a stop held all answer as it ends, and as
// round trips they would keep the next stop unseen for a minute (2026-11-18:
// 17–29 s answers as a 30 s stop ended).
const ANSWER_SAMPLES = 16;
const LONGEST_ROUND_TRIP_MS = 15_000;
const answerTimes: number[] = [];

/** Notes how long one of the server's answers took to start coming, in ms. */
export function noteAnswerTime(ms: number) {
  if (!(ms >= 0) || ms >= LONGEST_ROUND_TRIP_MS) return;
  answerTimes.push(ms);
  if (answerTimes.length > ANSWER_SAMPLES) answerTimes.shift();
}

/** The server's round trip as its last few answers found it, in ms; 0 before any. */
export function serverRoundTripMs(): number {
  return answerTimes.length ? Math.min(...answerTimes) : 0;
}

/** How long to wait for the server's answer before taking it as none: `least`, or `roundTrips` of its round trips where longer. */
export function answerWaitMs(least: number, roundTrips = 3): number {
  return Math.max(least, roundTrips * serverRoundTripMs());
}

const HEALTH_PATH = "/api/leafen/v1/health";
const ASK_WAIT_MS = 4_000;

/**
 * Gives up a question to the server that has no answer within a few seconds,
 * or a few of its round trips where longer (answerWaitMs): what waits on one
 * with no end — the app's start before its sign-in screen — waited as long as
 * the system holds a connection, with a blank window (2026-11-23).
 */
export function serverAskSignal(): AbortSignal {
  return AbortSignal.timeout(answerWaitMs(ASK_WAIT_MS));
}

/**
 * How the server answers now: "answers"; "updating" while its start brings
 * its data up to date and "update-failed" once that didn't finish — what its
 * health says then (internal/app/schema_migration_answer.go: "migrating",
 * "failed"); "away" with no answer, or a proxy saying it is away.
 */
export type ServerHealth = "answers" | "updating" | "update-failed" | "away";

/**
 * How the server answers now (ServerHealth), asked at its address — the app
 * window's server, not the page's own (2026-11-23: the sign-in screen asked
 * the app's own page, which always answers, and took a server that was off
 * for back) —, within a few seconds or a few of its round trips where longer
 * (answerWaitMs: a server 5 s away can't answer in four, and would be taken
 * for gone): a forward from an address the server left is an answer too (a
 * page's own server may not let it read where that goes; an app window's
 * may).
 */
export async function serverHealthNow(): Promise<ServerHealth> {
  const health = await serverHealthOrSilence();
  return health === "silent" ? "away" : health;
}

/**
 * How the server answers now, as serverHealthNow asks, but "silent" where
 * the question got nothing at all within its wait — no answer and no
 * failure. That says nothing of the server: this page's own requests may be
 * what is stuck, and a new load of the page asks anew where asking again
 * from it can't (appFileAgain.ts, as the page's loading screen does,
 * public/theme-init.js).
 */
export async function serverHealthOrSilence(): Promise<ServerHealth | "silent"> {
  const signal = serverAskSignal();
  try {
    const answer = await fetch(serverPath(HEALTH_PATH), { cache: "no-store", redirect: serverChosenForPage() ? "follow" : "manual", signal });
    // A page of another's at this address — a temporary tunnel address gone — is no answer of Leafen's (addressNotLeafen.ts).
    if (pageInPlaceOfAnswer(answer) || (!answer.ok && answer.status !== 503 && answerIsNotLeafen(answer.status, await answer.text().catch(() => "")))) {
      noteAddressNotLeafen();
      return "away";
    }
    // Its health is refused to nobody: a refusal is of the way there. Taken for the server's answer, what waits read again at
    // once, was refused alike and asked here again, over and over (some 120 requests a second from one page).
    if (answerRefusesTheWay(answer.status, false)) return "away";
    if (answer.status < 502 || answer.status > 504) return "answers";
    if (answer.status !== 503) return "away";
    const said = await answer.json().catch(() => null) as { status?: unknown } | null;
    return said?.status === "migrating" ? "updating" : said?.status === "failed" ? "update-failed" : signal.aborted ? "silent" : "away";
  } catch {
    return signal.aborted ? "silent" : "away";
  }
}

// How long a press of "다시 시도" in a browser's page waits to hear the
// server before it loads the page again as a reload does: as long as the
// page's own loading screen's press waits (public/theme-init.js).
const PRESS_WAIT_MS = 1_500;

/**
 * How the server answers a press of "다시 시도" in a browser's page
 * (serverHealthOrSilence), heard within a press's wait: "silent" where
 * nothing came by then. Nothing heard so soon says nothing of the server —
 * this page's own requests may be what is stuck, which a new load asks
 * anew — and every such press loads the page again then rather than wait
 * out the whole question (2026-12-04: the sign-in card's press waited it,
 * some four seconds, where the other presses took a second and a half).
 */
export function serverHealthForPress(): Promise<ServerHealth | "silent"> {
  const pressWait = new Promise<"silent">((done) => { setTimeout(() => done("silent"), PRESS_WAIT_MS); });
  return Promise.race([serverHealthOrSilence(), pressWait]);
}

/**
 * Whether the server said now that it is away (serverHealthOrSilence): a
 * proxy saying so, or the question failing before its wait was out. An
 * answer, an update under way, or nothing heard at all is no such word.
 */
export async function serverSaysAwayNow(): Promise<boolean> {
  return await serverHealthOrSilence() === "away";
}

/**
 * Whether a new load of the server's health, made in a hidden frame beside
 * this page, gets the server's answer within a question's wait — what a
 * reload of the page would get where this page's own questions hear nothing
 * at all (serverHealthOrSilence): a frame's load is asked anew, as a
 * reload's is, not as one of this page's requests (the offline worker
 * leaves the server's API to the server, public/sw.js). Only for the page's
 * own server: a frame of another can't be read, and a reload doesn't go to
 * it. A load that ends on the browser's error page, on a proxy's or on
 * another's page is no answer; the frame runs no script of what it loads.
 */
export function newLoadAnswers(): Promise<boolean> {
  const address = serverPath(HEALTH_PATH);
  if (typeof document === "undefined" || !document.body || !address.startsWith("/")) return Promise.resolve(false);
  return new Promise((answered) => {
    const frame = document.createElement("iframe");
    frame.hidden = true;
    frame.tabIndex = -1;
    frame.setAttribute("aria-hidden", "true");
    frame.setAttribute("sandbox", "allow-same-origin");
    let timer = 0;
    const end = (heard: boolean) => {
      window.clearTimeout(timer);
      frame.remove();
      answered(heard);
    };
    frame.addEventListener("load", () => {
      let said: { status?: unknown } | null = null;
      try {
        // A browser shows the answer as text, in a <pre> beside its own controls where it has them.
        const shown = frame.contentDocument?.querySelector("pre") ?? frame.contentDocument?.body;
        said = JSON.parse(shown?.textContent ?? "") as { status?: unknown } | null;
      } catch {
        // The browser's error page can't be read here, and a page that isn't the health's says nothing.
      }
      end(said?.status === "ok");
    }, { once: true });
    timer = window.setTimeout(() => end(false), answerWaitMs(ASK_WAIT_MS));
    frame.src = `${address}?new-load=${Date.now()}`;
    document.body.append(frame);
  });
}

/** Whether the server answers now (serverHealthNow). */
export async function serverAnswersNow(): Promise<boolean> {
  return await serverHealthNow() === "answers";
}

// As the browser says its network changed, or a connection the server held
// open closes without the app closing it, the server is asked, and what it
// says is noted as any request's answer is: the lost connection shows before
// anything is written (2026-11-29: a screen left open was taken for live).
let asking: Promise<void> | null = null;
export function askServer(): Promise<void> {
  asking ??= serverAnswersNow()
    .then((answers) => { if (answers) noteServerAnswered(); else noteServerAway(); })
    .finally(() => { asking = null; });
  return asking;
}

// While it is found away the server is asked until it answers, after a second
// and then twice as long each time, up to half a minute: nothing else may be
// asking. One request cut on its way — the network changed under it, a proxy
// reloaded — with the socket that tells changes still open left the screen
// "오프라인", its changes unsent, until something else was read (24 s,
// 2026-12-16), and so did one whose changes another tab had sent meanwhile.
// One that fails by itself time after time, the others answered, is no lost
// connection: what waits for it says so itself (useUnsavedStage.ts).
const ASK_FIRST_MS = 1_000;
const ASK_LONGEST_MS = 30_000;
let nextAsk: ReturnType<typeof setTimeout> | undefined;
function askTillAnswered() {
  if (typeof window === "undefined") return;
  let askPause = 0;
  const again = () => {
    askPause = Math.min(ASK_LONGEST_MS, askPause ? askPause * 2 : ASK_FIRST_MS);
    clearTimeout(nextAsk);
    nextAsk = setTimeout(() => {
      void askServer().then(() => { if (serverAway()) again(); });
    }, askPause);
  };
  again();
}

if (typeof window !== "undefined") {
  window.addEventListener("offline", () => void askServer());
  window.addEventListener("online", () => void askServer());
}

/**
 * What a change kept here for the server says: saved offline where the
 * browser has no network and the server doesn't answer, else that it goes
 * once the server answers again — the browser's word alone, with the server
 * answering, keeps nothing back.
 */
export function keptChangeStatus(): "syncStatusBadge:status.offlineChangesSaved" | "syncStatusBadge:status.retryAfterReconnect" {
  return serverAway() && typeof navigator !== "undefined" && !navigator.onLine
    ? "syncStatusBadge:status.offlineChangesSaved"
    : "syncStatusBadge:status.retryAfterReconnect";
}

import { request } from "@/apiTransport";
import type { Session } from "@/types";
import { errorField } from "./errorField";
import { WAITING_BEHIND_MS, followAcrossTabs, hearTabs, tellTabs } from "./followAcrossTabs";
import { forgetFirstRunWrite, noteFirstRunWrite, unsentFirstRunWrites, unsentFirstRunWritesFromDisk, type FirstRunWrite } from "./firstRunUnsent";
import { isPhoneApp } from "./packagedOrigins";
import { isServerUnreachable, retryWhenServerMayAnswer } from "./serverReach";
import { isUncertainWrite } from "./uncertainWrites";

// The first run's steps after the name and the language, one flow in the app
// and in a browser: the outside address, then how outside agents connect
// (Leafen runs none of its own); the workspace then opens on its welcome
// page, with no other device asked for at sign-up (2026-10-29: another
// device and a backup sign-in are set in Settings). They are the
// server's, for whoever set it up (internal/app/first_run_state.go), so an
// agent's `leafen setup` and the screens go
// through the same ones: which are left, which were left for later and which
// are done are read and written there, through here alone — a press through
// the list this browser keeps until the server has it (firstRunUnsent.ts),
// so one made while the server couldn't be reached goes once it answers
// again, and the screens go on as pressed meanwhile. Settings brings back
// what was left for later.

export type FirstRunStep = "address" | "agents";

export const FIRST_RUN_STEPS: readonly FirstRunStep[] = ["address", "agents"];

/** Settings brings the steps left for later back: the window shows them. */
export const FIRST_RUN_REOPEN_EVENT = "leafen:first-run-reopen";

/** A screen an agent's `leafen setup` asked the setup person's window to open. */
export type SetupOpen = { what: string; at: number };

export type FirstRunState = {
  steps: FirstRunStep[];
  skipped: FirstRunStep[];
  done: boolean;
  // How many times Settings brought them back: a press names the round it was made in.
  round?: number;
  // Whether this is the setup person's, whether an agent goes through the
  // first run by commands now, and the screen its last command asked to open.
  owner?: boolean;
  follow?: boolean;
  open?: SetupOpen;
  // The address the server's start settings give, while it is the server's: the address step says so.
  startAddress?: string;
};

const NONE: FirstRunState = { steps: [], skipped: [], done: true };

// The steps as last read, written or heard from another tab, and when, so
// the workspace's first screen knows them at once: read after it opened, the
// welcome page showed for a moment before the address step (2026-11-06).
// They are read ahead while the account's own steps are up
// (AuthenticatedAccountGates). The parts of the app that open with a start —
// the account's steps, the workspace, the steps' own window, the setup
// follow — each asked for them, five reads a start (2026-11-13, NAS-class
// server): an answer this new, or a read still out, serves every one of them,
// as new as following the steps keeps them (FirstRunSteps asks every two
// seconds); following them reads anew.
let known: { userId: string; state: FirstRunState; at: number } | null = null;
let reading: { userId: string; token: string; answer: Promise<FirstRunState> } | null = null;
let writes = 0;
const ANSWER_SERVES_MS = 2000;

// Every answer the server gives about them, read or written, is told to the
// person's other tabs, which follow it without asking (followAcrossTabs).
const topic = (userId: string) => `first-run:${userId}`;

const only = (values: unknown): FirstRunStep[] =>
  (Array.isArray(values) ? values : []).filter((step): step is FirstRunStep => FIRST_RUN_STEPS.includes(step));

function keep(session: Session, answer: FirstRunState): FirstRunState {
  const steps = { steps: only(answer.steps), skipped: only(answer.skipped), done: answer.done === true,
    round: typeof answer.round === "number" ? answer.round : undefined,
    owner: answer.owner === true, follow: answer.follow === true, open: answer.open,
    startAddress: typeof answer.startAddress === "string" && answer.startAddress ? answer.startAddress : undefined };
  known = { userId: session.user.id, state: steps, at: Date.now() };
  tellTabs(topic(session.user.id), steps);
  return steps;
}

// A written answer is newer than any read still out: what asks next reads
// anew.
function wrote(session: Session, answer: FirstRunState) {
  writes += 1;
  reading = null;
  return keep(session, answer);
}

function readSteps(session: Session, anew = false): Promise<FirstRunState> {
  const userId = session.user.id;
  if (!anew && known?.userId === userId && Date.now() - known.at < ANSWER_SERVES_MS) return Promise.resolve(known.state);
  if (reading?.userId === userId && reading.token === session.token) return reading.answer;
  const answer = (async () => {
    // The phone app asks none of them: it serves nothing to set up.
    if (isPhoneApp()) return keep(session, NONE);
    // Presses kept while the server couldn't be reached go first, those the
    // browser's storage lost taken from the disk: what is read has them. Not
    // sent yet, the read fails as one without its server.
    await unsentFirstRunWritesFromDisk(userId);
    if (unsentFirstRunWrites(userId).length > 0) await sendUnsent(session);
    const since = writes;
    const read = await request<FirstRunState>("/first-run", { method: "GET" }, session);
    // Written meanwhile, the steps are as the write answered.
    return writes === since || known?.userId !== userId ? keep(session, read) : known.state;
  })();
  reading = { userId, token: session.token, answer };
  void answer.catch(() => undefined).finally(() => { if (reading?.answer === answer) reading = null; });
  return answer;
}

/** The steps still to show where they're known already, else null (firstRunStepsLeft reads them). */
export function firstRunStepsLeftNow(userId: string): FirstRunStep[] | null {
  return known?.userId === userId ? known.state.steps : null;
}

/** The address the server's start settings give, where the steps' answer said one; "" where none does. */
export function firstRunStartAddress(userId: string): string {
  return known?.userId === userId ? known.state.startAddress ?? "" : "";
}

/**
 * Whether Settings' Preferences draws "설치 때 건너뛴 것 마저 하기" for the
 * account now: steps left for later as last known, with the presses this
 * browser keeps for the server counted in (firstRunStepsSkipped).
 */
export function firstRunStepsSkippedNow(userId: string): boolean {
  return skippedNow(userId).length > 0;
}

// The steps left for later as last known here, each press kept for the
// server laid over them: a step left for later is among them, one done is not.
function skippedNow(userId: string): FirstRunStep[] {
  let skipped = known?.userId === userId ? known.state.skipped : [];
  for (const write of unsentFirstRunWrites(userId)) {
    if ("finish" in write || !FIRST_RUN_STEPS.includes(write.step)) continue;
    skipped = skipped.filter((step) => step !== write.step);
    if (!write.done) skipped = [...skipped, write.step];
  }
  return skipped;
}

/** The steps still to show, in order: none once over, or where none began. */
export async function firstRunStepsLeft(session: Session): Promise<FirstRunStep[]> {
  return (await readSteps(session)).steps;
}

/** The steps as the server has them, with whether the window follows an agent's commands now. */
export async function firstRunSetupState(session: Session): Promise<FirstRunState> {
  return readSteps(session);
}

/** Hears every answer about the steps, this tab's (here) and the person's other tabs', until the returned stop. */
export function hearFirstRun(userId: string, heard: (state: FirstRunState, here: boolean) => void): () => void {
  return hearTabs(topic(userId), (value, here) => {
    const state = value as FirstRunState;
    if (!here) known = { userId, state, at: Date.now() };
    heard(state, here);
  });
}

/**
 * Asks for the steps every `every` ms from whichever of the person's tabs is
 * in sight, one for all (followAcrossTabs), with the session as it is then
 * (`sessionNow`: its token may be renewed meanwhile); `heard` hears each
 * answer, as hearFirstRun. A step an agent's command does from the terminal
 * is done while the person is there, so it asks behind for a while too
 * (WAITING_BEHIND_MS): coming back, the window has gone on. Until the
 * returned stop.
 */
export function followFirstRun(session: Session, every: number,
  heard: (state: FirstRunState, here: boolean) => void = () => undefined,
  sessionNow: () => Session | null = () => session): () => void {
  const userId = session.user.id;
  const stopHearing = hearFirstRun(userId, heard);
  const stopAsking = followAcrossTabs(topic(userId), every, async () => {
    const asker = sessionNow();
    if (asker) await readSteps(asker, true);
  }, () => undefined, { behindFor: WAITING_BEHIND_MS });
  return () => {
    stopAsking();
    stopHearing();
  };
}

/** Reads the steps ahead of the workspace (AuthenticatedAccountGates). */
export function readFirstRunStepsAhead(session: Session): void {
  void readSteps(session).catch(() => undefined);
}

/**
 * The steps left for later, which Settings can bring back. While the server
 * can't be reached they are as last known here, with the presses kept for
 * it counted in: one left for later offline is offered as well.
 */
export async function firstRunStepsSkipped(session: Session, anew = false): Promise<FirstRunStep[]> {
  try {
    return (await readSteps(session, anew)).skipped;
  } catch (error) {
    if (notReached(error)) return skippedNow(session.user.id);
    throw error;
  }
}

/** A step done, or left for later. */
export function passFirstRunStep(session: Session, step: FirstRunStep, done: boolean): Promise<void> {
  return press(session, { step, done });
}

/** The steps are over: they don't show again until Settings brings back what was left. */
export function finishFirstRun(session: Session): Promise<void> {
  return press(session, { finish: true });
}

/** Brings back the steps left for later, which the window then shows. */
export async function reopenFirstRun(session: Session) {
  wrote(session, await request<FirstRunState>("/first-run/reopen", { method: "POST" }, session));
  window.dispatchEvent(new Event(FIRST_RUN_REOPEN_EVENT));
}

// The session each account's kept presses go with: the latest any call here
// was given, its token renewed meanwhile.
const sessions = new Map<string, Session>();
// The sending of each account's kept presses, one after another.
const sending = new Map<string, Promise<void>>();
// The wait for the server to answer again, while presses are kept unsent.
const waiting = new Map<string, () => void>();

// A press is kept to send again when it didn't reach the server, or no answer came back.
const notReached = (error: unknown) => isServerUnreachable(error) || isUncertainWrite(error);

/**
 * A press goes through the list (firstRunUnsent.ts): noted at once, in the
 * round of the steps it was made in, then sent. One the server couldn't be
 * reached for stays and goes once the server answers again; meanwhile the
 * steps are as pressed, here and in the person's other tabs. It ends once
 * the server has it or the press is kept; a refusal goes on.
 */
async function press(session: Session, change: FirstRunWrite) {
  const userId = session.user.id;
  const round = known?.userId === userId ? known.state.round : undefined;
  noteFirstRunWrite(userId, round === undefined ? change : { ...change, round });
  try {
    await sendUnsent(session, true);
  } catch (error) {
    if (!notReached(error)) throw error;
    if (known?.userId === userId) wrote(session, pressed(known.state, change));
  }
}

/** The steps as a press leaves them. */
function pressed(state: FirstRunState, change: FirstRunWrite): FirstRunState {
  if ("finish" in change) return { ...state, steps: [], done: true };
  const skipped = state.skipped.filter((step) => step !== change.step);
  return { ...state, steps: state.steps.filter((step) => step !== change.step), skipped: change.done ? skipped : [...skipped, change.step] };
}

/**
 * Sends the account's kept presses, oldest first: a read or a retry joins a
 * sending still out, and a new press (`again`) goes after it, as that one
 * may have gone past it. Each leaves the list once the server has answered
 * it — taken, or turned down, when what the server holds stands. One the
 * server couldn't be reached for stays with those after it, and they go
 * again when it may answer (retryWhenServerMayAnswer); signed out, they wait
 * for the next sign-in. Rejects with that failure.
 */
function sendUnsent(session: Session, again = false): Promise<void> {
  const userId = session.user.id;
  sessions.set(userId, session);
  const out = sending.get(userId);
  if (out && !again) return out;
  const next = (out ?? Promise.resolve()).catch(() => undefined).then(() => sendKept(userId));
  sending.set(userId, next);
  void next.catch(() => undefined).finally(() => { if (sending.get(userId) === next) sending.delete(userId); });
  return next;
}

async function sendKept(userId: string) {
  await unsentFirstRunWritesFromDisk(userId);
  for (const write of unsentFirstRunWrites(userId)) {
    const session = sessions.get(userId);
    if (!session) return;
    try {
      wrote(session, await sendPress(session, write));
    } catch (error) {
      if (notReached(error)) {
        waitForServer(userId);
        throw error;
      }
      if (errorField(error, "status") === 401) {
        stopWaiting(userId);
        throw error;
      }
    }
    forgetFirstRunWrite(userId, write);
  }
  stopWaiting(userId);
}

function sendPress(session: Session, write: FirstRunWrite) {
  const { round } = write;
  return "finish" in write
    ? request<FirstRunState>("/first-run/finish", { method: "POST", body: JSON.stringify({ round }) }, session)
    : request<FirstRunState>("/first-run/steps", { method: "POST", body: JSON.stringify({ step: write.step, done: write.done, round }) }, session);
}

function waitForServer(userId: string) {
  if (waiting.has(userId)) return;
  waiting.set(userId, retryWhenServerMayAnswer(() => {
    const session = sessions.get(userId);
    if (session) void sendUnsent(session).catch(() => undefined);
  }));
}

function stopWaiting(userId: string) {
  waiting.get(userId)?.();
  waiting.delete(userId);
}

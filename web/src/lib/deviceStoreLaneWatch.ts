// Who sends what the device's outbox keeps once the tab sending it stops.
//
// The outbox's sending lane (deviceStoreLock.ts requestDeviceStoreLane) is
// one tab's at a time, and what asks for a turn of it is a tab's own: a
// change kept there, the server answering it again or late, the half-minute
// try for a server away. A tab that stopped — in the debugger, its thread
// stuck on a page it draws — or went with changes kept left them on the
// device, the tabs beside it idle, till something asked one of them
// (2026-12-08, the Windows app: a page whose thread stuck partway through
// sending a 30,000-line paste left 13 of its parts kept six minutes, till
// the page opened again; again in Chrome, a page paused in the debugger or
// crashed after 3 of its 30 parts went, two tabs beside it hidden).
//
// So the tabs speak of the lane on a channel of its own. A tab at the lane —
// holding it, or waiting for it — answers when asked, with how busy its
// thread was of late. A tab that heard another change what the outbox keeps
// asks once that went quiet; with no tab at the lane answering free and the
// outbox still keeping something, it takes a turn itself (onKeptChangesLeft).
// A tab waiting for the lane takes it over only from a holder that doesn't
// answer or answers busy (deviceStoreLock.ts, given this voice as this
// loads), so tabs free that took turns so don't take the lane from each other
// as they send, and a page busy drawing doesn't keep it (2026-12-08, the Mac
// app: a page drawing 30,000 lines just pasted held the lane a minute,
// answering between its long tasks; taken over by a tab beside, the paste
// was on the server 44 s after it was made, not 67). A hidden tab hears the
// store's changes and the channel as they come, and its waits here start
// from them: it looks within seconds, where a hidden page's timers that set
// one another run once a minute after five minutes.
//
// What arms a tab beside comes from the writing tab: its word that it changed
// what the outbox keeps, said a moment after the change is written. A tab
// whose thread stopped between the two said nothing, and the tabs beside it
// never looked (2026-12-08, the Windows app: a page held at the end of the
// write that kept 29 parts of a paste left them two and a half minutes, no
// tab asking). So a tab about to change what the outbox keeps says so first,
// on the lane's channel (tellWriting), and the tabs beside look as they look
// after a change; one that told of a write and then said nothing of it is
// looked at again a few times, as its write may land only later. A tab that
// stopped so held the change it had out too, each change sent under its own
// lock (leavingSendsOnce.ts), and the tab that took its lane over waited for
// that lock with every change behind it: a page that held a lane and didn't
// answer when asked is remembered (heldByStoppedTab), and what it holds is
// sent past it — the server takes a change once.

import { BUSY_MOST_SHARE, recentBusyShare, speakOfLanes } from "./deviceStoreLock";

/** How long what the outbox keeps stays unchanged by another tab before this one asks who is at the lane. */
const QUIET_MS = 2_000;
/** How long a tab at the lane has to answer one that watches it. */
const ANSWER_WAIT_MS = 1_000;
/** How many more times a tab beside looks after a write told of and not said done, each wait twice the one before. */
const SILENT_WRITER_LOOKS = 3;

type LaneWord =
  | { kind: "writing" }
  | { ask: string; kind: "ask" }
  // Its holder's time holding it (null from a tab waiting for it), and the share of the last moments its thread was busy.
  | { ask: string; busy: number; heldMs: number | null; kind: "here" };

type LaneAnswer = { busy: number; heldMs: number | null };

interface Lane {
  asks: Map<string, (answer: LaneAnswer) => void>;
  /** The watches of this tab, told of another tab's write as it begins. */
  writes: Set<() => void>;
  channel: BroadcastChannel | null;
  holding: number;
  since: number;
  waiting: number;
}

const lanes = new Map<string, Lane>();
const leftListeners = new Set<() => void>();
let asked = 0;
// The pages (as Web Locks name them) that held a lane and didn't answer when asked, the newest few (heldByStoppedTab).
const stoppedHolders = new Set<string>();
const STOPPED_HOLDERS_KEPT = 32;

// The page holding lock `name` now, as the browser names it; undefined when it can't be told.
async function holderOf(name: string): Promise<string | undefined> {
  try {
    return (await navigator.locks.query()).held?.find((lock) => lock.name === name)?.clientId;
  } catch {
    return undefined;
  }
}

function post(lane: Lane, word: LaneWord): void {
  try {
    lane.channel?.postMessage(word);
  } catch {
    // A channel that can't carry it is no answer, as a lone tab's.
  }
}

function heard(lane: Lane, word: unknown): void {
  if (!word || typeof word !== "object") return;
  const { ask, busy, heldMs, kind } = word as { ask?: unknown; busy?: unknown; heldMs?: unknown; kind?: unknown };
  if (kind === "writing") {
    for (const told of [...lane.writes]) told();
    return;
  }
  if (typeof ask !== "string") return;
  if (kind === "ask") {
    if (lane.holding > 0) post(lane, { ask, busy: recentBusyShare(), heldMs: Date.now() - lane.since, kind: "here" });
    else if (lane.waiting > 0) post(lane, { ask, busy: recentBusyShare(), heldMs: null, kind: "here" });
  } else if (kind === "here") {
    lane.asks.get(ask)?.({ busy: typeof busy === "number" ? busy : 0, heldMs: typeof heldMs === "number" ? heldMs : null });
  }
}

function laneOf(name: string): Lane {
  const known = lanes.get(name);
  if (known) return known;
  const lane: Lane = { asks: new Map(), channel: null, holding: 0, since: 0, waiting: 0, writes: new Set() };
  lanes.set(name, lane);
  try {
    if (typeof BroadcastChannel === "function") {
      const channel = new BroadcastChannel(`leafen:device-store-lane:${name}`);
      channel.onmessage = (event: MessageEvent) => heard(lane, event.data);
      // Under Node the channel would keep the process going.
      (channel as { unref?: () => void }).unref?.();
      lane.channel = channel;
    }
  } catch {
    // Without one this tab neither asks nor answers, as a lone tab.
  }
  return lane;
}

function once(end: () => void): () => void {
  let ended = false;
  return () => {
    if (ended) return;
    ended = true;
    end();
  };
}

/** This tab waits for lane `name` till what it returns is called. */
function waitingForLane(name: string): () => void {
  const lane = laneOf(name);
  lane.waiting += 1;
  return once(() => { lane.waiting -= 1; });
}

/** This tab holds lane `name` till what it returns is called. */
function holdingLane(name: string): () => void {
  const lane = laneOf(name);
  if (lane.holding === 0) lane.since = Date.now();
  lane.holding += 1;
  return once(() => { lane.holding -= 1; });
}

/**
 * Asks who else is at the lane, and resolves with the first answer `enough`
 * takes, or undefined once `waitFor` called its end with none.
 */
function askLane(
  lane: Lane,
  enough: (answer: LaneAnswer) => boolean,
  waitFor: (end: () => void) => () => void,
): Promise<LaneAnswer | undefined> {
  if (!lane.channel) return Promise.resolve(undefined);
  asked += 1;
  const ask = `${Date.now().toString(36)}-${asked.toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
  return new Promise((resolve) => {
    let stop: (() => void) | undefined;
    const done = (answer: LaneAnswer | undefined) => {
      lane.asks.delete(ask);
      stop?.();
      resolve(answer);
    };
    lane.asks.set(ask, (answer) => { if (enough(answer)) done(answer); });
    stop = waitFor(() => done(undefined));
    post(lane, { ask, kind: "ask" });
  });
}

/**
 * Asks the tab holding lane `name` whether it is there: resolves with its
 * time holding it and how busy its thread was, or undefined when no holder
 * answered — stopped, gone, or none (`waitFor` ends the wait, as this tab
 * waits that long).
 */
async function askLaneHolder(name: string, waitFor: (end: () => void) => () => void): Promise<{ busy: number; heldMs: number } | undefined> {
  const answer = await askLane(laneOf(name), ({ heldMs }) => heldMs !== null, waitFor);
  if (answer && answer.heldMs !== null) return { busy: answer.busy, heldMs: answer.heldMs };
  // No holder answered: the page holding it is stopped, its thread stuck, or gone.
  const holder = await holderOf(name);
  if (holder) {
    stoppedHolders.delete(holder);
    stoppedHolders.add(holder);
    if (stoppedHolders.size > STOPPED_HOLDERS_KEPT) stoppedHolders.delete(stoppedHolders.values().next().value as string);
  }
  return undefined;
}

/**
 * Whether lock `name` is held by a page that held a lane and didn't answer
 * when asked — stopped, its thread stuck, or gone: what it had out it holds
 * till it runs again, and a change waiting for it is sent past it
 * (leavingSendsOnce.ts).
 */
export async function heldByStoppedTab(name: string): Promise<boolean> {
  if (!stoppedHolders.size) return false;
  const holder = await holderOf(name);
  return holder !== undefined && stoppedHolders.has(holder);
}

const plainWait = (end: () => void) => {
  const timer = setTimeout(end, ANSWER_WAIT_MS);
  return () => clearTimeout(timer);
};

/** Tells the tabs beside that this one is about to change what the outbox of lane `name` keeps (watchKeptChanges). */
export function tellWriting(name: string): void {
  post(laneOf(name), { kind: "writing" });
}

/**
 * Watches lane `name` for changes another tab left kept as it stopped or
 * went: once what the outbox keeps went QUIET_MS unchanged after another tab
 * changed it or told it was about to, asks who is at the lane, and with none
 * answering and the outbox keeping something (`keeps`, or unreadable
 * meanwhile), wakes this tab's turns (onKeptChangesLeft); after a write told
 * of and never said done, it looks again a few times. Returns what ends the watch.
 */
export function watchKeptChanges(name: string, options: {
  changedElsewhere(listener: () => void): () => void;
  keeps(): Promise<boolean>;
}): () => void {
  const lane = laneOf(name);
  let quiet: ReturnType<typeof setTimeout> | undefined;
  let looking = false;
  let stopped = false;
  // The looks left for a write another tab told of and hasn't said it made.
  let unconfirmed = 0;
  const look = async () => {
    quiet = undefined;
    // At the lane, this tab sends what the outbox keeps itself.
    if (stopped || looking || lane.holding > 0 || lane.waiting > 0) return;
    looking = true;
    try {
      // A tab at the lane, its thread free most of the last moments, sends; one busy drawing sends no sooner than this one.
      const answer = await askLane(lane, ({ busy }) => busy <= BUSY_MOST_SHARE, plainWait);
      if (stopped) return;
      // Another tab is at the lane: looked at again once it goes quiet, from its answer.
      if (answer) {
        arm();
        return;
      }
      if (await options.keeps().catch(() => true) && !stopped) {
        for (const listener of [...leftListeners]) {
          try {
            listener();
          } catch {
            // One listener's failure doesn't keep the others from their turn.
          }
        }
      } else if (unconfirmed > 0 && !stopped) {
        // Its write may land only now: looked at again, later each time.
        unconfirmed -= 1;
        arm(QUIET_MS * 2 ** (SILENT_WRITER_LOOKS - unconfirmed));
      }
    } finally {
      looking = false;
    }
  };
  const arm = (after = QUIET_MS) => {
    clearTimeout(quiet);
    quiet = setTimeout(() => void look(), after);
  };
  const toldWriting = () => {
    unconfirmed = SILENT_WRITER_LOOKS;
    arm();
  };
  lane.writes.add(toldWriting);
  const stopChanges = options.changedElsewhere(() => {
    unconfirmed = 0;
    arm();
  });
  return () => {
    stopped = true;
    clearTimeout(quiet);
    lane.writes.delete(toldWriting);
    stopChanges();
  };
}

/** Hears that changes another tab left kept wait with no tab sending them: a turn here sends them. */
export function onKeptChangesLeft(listener: () => void): () => void {
  leftListeners.add(listener);
  return () => { leftListeners.delete(listener); };
}

speakOfLanes({ askHolder: askLaneHolder, holding: holdingLane, waiting: waitingForLane });

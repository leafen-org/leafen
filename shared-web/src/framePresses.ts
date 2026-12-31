// The person's presses in an app's screen, as the page around its frame hears
// of them: the browser tells it nothing of a press in a frame, so Leafen's
// own script, which runs first in every page of an app's, does
// (internal/appframe/presses.go), on a channel that the app's code never
// holds. The page takes the one a frame hands first, and another only once
// the first said that its page went: then the one that answers, as a page
// gone answers nothing — so an app can't hand one of its own and tell of
// presses no one made. Of a frame Leafen draws no app in, another site's or a
// file's, it takes none: Leafen's script isn't there. A place of an app's in a
// page of the documents, a page of Leafen's own, passes them on
// (platform-web/src/seat.ts). A page the browser kept as the person went
// elsewhere comes back with its frames and their channels as they were: each
// says it is here again, and what was pressed before they left is over with.

/** The frames Leafen opens an app's own page in, where its script runs first; and those of a page of its own that has one. */
const ofApps = "[data-app-frame], [data-app-place-frame]", ofSeats = "[data-platform-seat-frame]";

type Told = {
  presses: MessagePort | null;
  gone: boolean;
  /** When a press in it was last told of, and a press or a key. */
  at: number;
  workedAt: number;
  /** When each press and key it told of lately was made, one by one; and whether it tells of them so, as an earlier server's script doesn't. */
  made: number[];
  counts: boolean;
  /** When a key was last told of that asks for nothing, for which a browser may let a press stand all the same. */
  idleAt: number;
  /** When that last was in the page it had before the one now. */
  before: number;
  /** Who asked whether a press stands in it and wasn't answered yet, each by its number. */
  asked: Map<number, (stands: boolean) => void>;
};

const never = Number.NEGATIVE_INFINITY;
let questions = 0;
// When this page was last shown again as the browser had kept it, where a press from before may stand still by the browser's word.
let backAt = never;
const told = new WeakMap<object, Told>();
const heard = new Set<(frame: HTMLIFrameElement) => void>();

const frameOf = (source: MessageEventSource | null): HTMLIFrameElement | null =>
  source ? [...document.querySelectorAll("iframe")].find((frame) => frame.contentWindow === source) ?? null : null;

function toldOf(frame: HTMLIFrameElement): Told {
  const of = told.get(frame) ?? { presses: null, gone: false, at: never, workedAt: never, made: [], counts: false, idleAt: never, before: never, asked: new Map() };
  told.set(frame, of);
  return of;
}

function pressed(frame: HTMLIFrameElement, of: Told): void {
  of.at = of.workedAt = performance.now();
  for (const listener of heard) listener(frame);
  // The places of apps in this page, pages of Leafen's own, hear of it too (appPress.ts).
  window.dispatchEvent(new CustomEvent(framePressed, { detail: frame }));
}

/** What a page's window tells as a frame of it told of a press, the frame its detail: for the pages of this very server's within it. */
export const framePressed = "leafen:frame-pressed";

/** How long the browser goes on telling of one press, as a rule: as the pointer goes down, and as it was a click. */
const pressLastsMs = 700;

/** Counts a press or a key made in a frame; one it doesn't tell of by itself, by when it told of the one before. */
function counted(of: Told, itself: boolean): void {
  const now = performance.now();
  if (itself) of.counts = true;
  else if (of.counts || now - of.workedAt < pressLastsMs) return;
  of.made = [...of.made.filter((at) => now - at < 2 * pressStandsMs), now];
}

function take(frame: HTMLIFrameElement, port: MessagePort): void {
  const of = toldOf(frame);
  if (of.presses && !of.gone) return;
  const mine = () => {
    if (of.gone && of.presses !== port) of.before = of.workedAt;
    of.presses = port;
    of.gone = false;
    for (const question of of.asked.keys()) port.postMessage(question);
  };
  port.onmessage = ({ data }) => {
    if (data === "here" && of.gone) mine();
    if (of.presses !== port) return;
    if (data === "press" || data === "key") counted(of, false);
    if (data === "press") pressed(frame, of);
    else if (data === "key") of.workedAt = performance.now();
    else if (data === "idle") of.idleAt = performance.now();
    else if (data === "gone") of.gone = true;
    else if (Array.isArray(data) && data[0] === "new") counted(of, true);
    else if (Array.isArray(data)) of.asked.get(data[0])?.(data[1] === true);
  };
  if (of.gone) port.postMessage("there?");
  else mine();
}

let following = false;

/** Follows the presses in every frame of this page from now on. */
export function followFramePresses(): void {
  if (following) return;
  following = true;
  window.addEventListener("pageshow", (event) => {
    if (event.persisted) backAt = navigator.userActivation?.isActive ?? true ? performance.now() : never;
  }, true);
  window.addEventListener("message", (event) => {
    const message = event.data as { leafen?: unknown; type?: unknown } | null;
    if (message?.leafen === "presses" && event.ports[0]) {
      const frame = frameOf(event.source);
      if (frame?.matches(ofApps)) take(frame, event.ports[0]);
      return;
    }
    // A place of an app's in a page: a page of this very server's, which heard of the press the same way.
    if (message?.leafen !== "seat" || message.type !== "pressed" || event.origin !== window.location.origin) return;
    const frame = frameOf(event.source);
    if (!frame?.matches(ofSeats)) return;
    pressed(frame, toldOf(frame));
  });
}

/** Hears of each press in a frame; answers how to stop. */
export function onFramePress(listener: (frame: HTMLIFrameElement) => void): () => void {
  heard.add(listener);
  return () => void heard.delete(listener);
}

/** When a frame last told of a press in it (performance.now()), if it ever did. */
export const pressedInAt = (frame: HTMLIFrameElement): number | undefined => told.get(frame)?.at;

/** When a frame last told of a press or a key in it. */
export const workedInAt = (frame: HTMLIFrameElement): number => told.get(frame)?.workedAt ?? never;

/** When it last told of anything a press may stand by, a key that asks for nothing too. */
export const touchedInAt = (frame: HTMLIFrameElement): number => Math.max(workedInAt(frame), told.get(frame)?.idleAt ?? never);

/** When each press and key a frame told of lately was made, the first first: the browser tells of one several times. */
export const pressesIn = (frame: HTMLIFrameElement): readonly number[] => told.get(frame)?.made ?? [];

/**
 * Whether what stands in a frame may stand by a key that asks for nothing: one
 * came since the last press or key that does, which is over with; or by a press
 * from before the person left this page and came back to it. A press in a
 * frame within the app's, which nothing tells of, isn't told from it: it counts
 * again once the time of either is over, as a press in the app itself does at once.
 */
export function idles(frame: HTMLIFrameElement): boolean {
  const of = told.get(frame), now = performance.now();
  if (now - backAt < pressStandsMs && (of?.workedAt ?? never) < backAt) return true;
  return of !== undefined && of.idleAt > of.workedAt && now - of.workedAt >= pressStandsMs && now - of.idleAt < pressStandsMs;
}

/** How long a frame's answer is waited for: its page may be at work, or on its way to another. */
const answersMs = 4_000;

/**
 * Whether a press or a key of the person's stands in an app's frame, as the
 * frame says: one that led the app to another page of its own stands for that
 * page too. What it told of before is in by the time it answers. A frame whose
 * page never had Leafen's script says nothing either way: undefined.
 */
export function standsIn(frame: HTMLIFrameElement): Promise<boolean | undefined> {
  const of = toldOf(frame);
  if (!of.presses) return Promise.resolve(undefined);
  return new Promise((done) => {
    asks(of, (stands = false) => done(stands && !idles(frame) || performance.now() - of.before < pressStandsMs));
  });
}

/** Whether a frame itself says that none stands in it any more, for the page it has and for the one before; false where it says nothing in time. */
export function standsNoMore(frame: HTMLIFrameElement): Promise<boolean> {
  const of = toldOf(frame);
  if (!of.presses) return Promise.resolve(false);
  return new Promise((done) => {
    asks(of, (stands) => done(stands === false && performance.now() - of.before >= pressStandsMs));
  });
}

/** Asks a frame whether a press stands in it, and hears its answer once: none where it doesn't come in time. */
function asks(of: Told, hears: (stands?: boolean) => void): void {
  const question = questions += 1;
  const answer = (stands?: boolean) => {
    clearTimeout(late);
    of.asked.delete(question);
    hears(stands);
  };
  const late = setTimeout(answer, answersMs);
  of.asked.set(question, answer);
  if (!of.gone) of.presses?.postMessage(question);
}

/** Whether the browser itself keeps a frame's code from the focus: a sealed frame's, and another's where its `allow` says so (typingKept.ts). */
export const focusKeptByBrowser = (): boolean => {
  const known = (document as Document & { featurePolicy?: { features?: () => string[] } }).featurePolicy?.features?.();
  return known?.includes("focus-without-user-activation") ?? false;
};

/** How long a press stands, as a browser has it. */
export const pressStandsMs = 5_000;

/** Whether a frame is an app's, which tells of every press in it and has Leafen's script keep its code from the focus. */
export const tellsPresses = (frame: HTMLIFrameElement): boolean => frame.matches(`${ofApps}, ${ofSeats}`);

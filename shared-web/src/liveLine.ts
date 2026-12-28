// A page's live connections by plain requests, where a proxy before the
// server stops WebSockets (liveWay.ts says when). What the page's connections
// say and hear goes as one tab's (internal/liveline): one request at a time
// says, and one the server holds until something comes hears. Everything is
// numbered both ways — a request sent again, by this page or by a proxy, is
// taken once, and an answer that never came is given again — so a connection
// here loses nothing and repeats nothing while it stands, and once it can't
// it closes as a WebSocket whose network went (1006), and what opened it
// opens it again and catches up as it always does.
import { liveLineBounds, liveLineKinds, liveLinePath, type LiveLineAnswer, type LiveLineFrame, type LiveLineSaid } from "./liveLineWire.generated";

/** What a line tells of: opened, a message, and its end once — by the code and reason a WebSocket's close event has. */
export type LineHears = {
  opened: (protocol: string) => void;
  message: (data: string | Uint8Array<ArrayBuffer>) => void;
  closed: (code: number, reason: string) => void;
};

export type Line = {
  send: (data: string | Blob | Uint8Array<ArrayBuffer>) => void;
  close: (code?: number, reason?: string) => void;
  /** How many bytes said here the server hasn't taken yet. */
  waiting: () => number;
};

/** A connection that ended with no word. */
export const NO_WORD = 1006;

// What is said in quick succession goes together, this long after the last at
// the soonest while the page shows; out of sight a timer may wake a minute
// later, and it goes at once.
const SAY_PAUSE_MS = 40;
// A request is asked again after these pauses while the server can't be
// reached; the page's lines are cut once nothing was answered for this long,
// and sooner where the proxy says the server isn't there (502).
const TRY_AGAIN_MS = [300, 1_000, 2_000];
const CUT_AFTER_MS = 6_000;
const CUT_AWAY_MS = 1_000;
// How long an answer is waited for, over what the server holds it, and the
// bytes a millisecond a slow line sends.
const ANSWER_WAIT_MS = 15_000;
const SLOWEST_BYTES_MS = 8;
// A page's next connection, as it goes from one page to another, joins the
// same tab for this long after its last closed.
const REST_MS = 3_000;
// How long a line closed here waits for the server to have it closed.
const CLOSE_WAIT_MS = 5_000;
// The most a page going may send (browsers let 64 KB go on without it).
const LEAVING_BYTES = 60_000;
const SMALLEST_PART = 16_384;
const BROWSER_KEY = "leafen.live-line.browser";

/** What a request came to: an answer, or why there is none. */
type Asked = { answer: LiveLineAnswer; bytes: Uint8Array<ArrayBuffer> } | { status: number; after: number };

type Said = { frame: LiveLineFrame; bytes: Uint8Array<ArrayBuffer> | null };

const encoder = new TextEncoder(), decoder = new TextDecoder();
const nothing = new Uint8Array(0);

function randomKey(): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) => byte.toString(16).padStart(2, "0")).join("");
}

/** The browser's own key, the same in all its tabs; "" in a page that may keep nothing. */
function browserKey(): string {
  try {
    const kept = localStorage.getItem(BROWSER_KEY);
    if (kept && /^[0-9a-f]{32}$/u.test(kept)) return kept;
    const made = randomKey();
    localStorage.setItem(BROWSER_KEY, made);
    return made;
  } catch {
    return "";
  }
}

/**
 * Where a server is asked, and where a WebSocket is tried to see whether one opens. An app's page has both under
 * addresses its policy lets it at already (scripts/generate-app-frame-live.mjs).
 */
export const liveDoor = { asked: liveLinePath as string, tried: liveLinePath as string };

const seen = (): boolean => typeof document === "undefined" || document.visibilityState === "visible";

/** Asks the door of a server once: what `head` says, with its frames' bytes. */
async function askDoor(server: string, head: LiveLineSaid, bodies: readonly Uint8Array<ArrayBuffer>[], how: { signal?: AbortSignal; keepalive?: boolean } = {}): Promise<Asked> {
  const told = encoder.encode(JSON.stringify(head));
  const body = new Uint8Array(bodies.reduce((all, { length }) => all + length, 4 + told.length));
  new DataView(body.buffer).setUint32(0, told.length);
  body.set(told, 4);
  let at = 4 + told.length;
  for (const bytes of bodies) (body.set(bytes, at), at += bytes.length);
  try {
    // With no type of its own the body is a plain one, which a page of
    // another origin — an app's screen — sends without asking first.
    const response = await fetch(server + liveDoor.asked, { method: "POST", body, cache: "no-store", ...how });
    if (response.status !== 200) return { status: response.status, after: Number(response.headers.get("Retry-After")) * 1_000 || 0 };
    const whole = new Uint8Array(await response.arrayBuffer());
    const size = whole.length < 4 ? Infinity : new DataView(whole.buffer).getUint32(0);
    if (size > whole.length - 4) return { status: 0, after: 0 };
    const answer = JSON.parse(decoder.decode(whole.subarray(4, 4 + size))) as LiveLineAnswer;
    return Array.isArray(answer.frames) ? { answer, bytes: whole.subarray(4 + size) } : { status: 0, after: 0 };
  } catch {
    return { status: 0, after: 0 };
  }
}

/** Whether a server answers at its door: "yes", "none" where it has none (a release before it), or "away". */
export async function doorAnswers(server: string, waitMs: number): Promise<"yes" | "none" | "away"> {
  const asked = await askDoor(server, { heard: 0, first: 1, frames: [] }, [], { signal: AbortSignal.timeout(waitMs) });
  return "answer" in asked ? "yes" : asked.status === 404 || asked.status === 405 ? "none" : "away";
}

const tabs = new Map<string, Tab>();

/** Opens a connection to `path` of a server by plain requests. */
export function openLine(server: string, path: string, protocols: string[], hears: LineHears): Line {
  let tab = tabs.get(server);
  if (!tab) tabs.set(server, tab = new Tab(server));
  return tab.open(path, protocols, hears);
}

/** Closes the page's lines to a server that are quiet, as a network gone, for them to open again another way; whether none are left. */
export function closeQuietLines(server: string, quietMs: number): boolean {
  return tabs.get(server)?.closeQuiet(quietMs) ?? true;
}

/**
 * How long the requests of one way — what says, what hears — have failed one
 * after another. Each way by itself: a proxy may let one through and never the
 * other, and lines that hear and can't say are as good as cut.
 */
class Failing {
  private tries = 0;
  private since = 0;

  over(): void { this.tries = 0; }

  /** Whether one more failure leaves them failing for longer than that. */
  lasts(ms: number): boolean {
    if (!this.tries) this.since = performance.now();
    return ++this.tries > 2 && performance.now() - this.since > ms;
  }

  pause(): number { return TRY_AGAIN_MS[Math.min(this.tries, TRY_AGAIN_MS.length) - 1]!; }
}

type Open = { hears: LineHears; waiting: number; last: number; ends: number };

class Tab {
  private readonly key = randomKey();
  private readonly browser = browserKey();
  // Until something of it was answered, a server that doesn't know it begins it.
  private fresh = true;
  private over = false;
  private going = false;
  private wide = false;
  private lines = new Map<number, Open>();
  private made = 0;
  // Said and not taken yet: the first is numbered one past `took`.
  private said: Said[] = [];
  private took = 0;
  private heard = 0;
  private part: number = liveLineBounds.partBytes;
  private saying = false;
  private saidAt = 0;
  // Something of the page changed that the server is told with nothing said.
  private changed = false;
  private hearing = false;
  private holds: AbortController | null = null;
  private wake: (() => void) | null = null;
  private rest = 0;

  constructor(private readonly server: string) {
    if (typeof document === "undefined") return;
    document.addEventListener("visibilitychange", this.onSight);
    window.addEventListener("pagehide", this.onGoing);
    window.addEventListener("pageshow", this.onBack);
    this.followWide();
  }

  open(path: string, protocols: string[], hears: LineHears): Line {
    const number = ++this.made;
    const line: Open = { hears, waiting: 0, last: performance.now(), ends: 0 };
    window.clearTimeout(this.rest);
    this.lines.set(number, line);
    this.put(number, { line: number, is: liveLineKinds.open, path, protocols }, nothing);
    void this.hear();
    return {
      send: (data) => this.message(number, data),
      close: (code, reason) => {
        if (!this.lines.has(number) || line.ends) return;
        this.put(number, { line: number, is: liveLineKinds.close, ...(code ? { code, reason } : {}) }, nothing);
        line.ends = window.setTimeout(() => this.ended(number, NO_WORD, ""), CLOSE_WAIT_MS);
      },
      waiting: () => line.waiting,
    };
  }

  closeQuiet(quietMs: number): boolean {
    const now = performance.now();
    for (const [number, line] of [...this.lines]) {
      if (line.waiting || now - line.last <= quietMs) continue;
      this.put(number, { line: number, is: liveLineKinds.close }, nothing);
      this.ended(number, NO_WORD, "");
    }
    return this.lines.size === 0;
  }

  private message(number: number, data: string | Blob | Uint8Array<ArrayBuffer>) {
    const line = this.lines.get(number);
    if (!line) return;
    line.last = performance.now();
    if (data instanceof Blob) {
      // Its place is kept while it is read; what is said after goes after.
      const waits: Said = { frame: { line: number, is: liveLineKinds.binary }, bytes: null };
      this.said.push(waits);
      line.waiting += data.size;
      void data.arrayBuffer().catch(() => nothing.buffer).then((read) => {
        const at = this.said.indexOf(waits);
        if (at >= 0) this.said.splice(at, 1, ...this.parts(waits.frame, new Uint8Array(read)));
        void this.say();
      });
      return;
    }
    const text = typeof data === "string";
    this.put(number, { line: number, is: text ? liveLineKinds.text : liveLineKinds.binary }, text ? encoder.encode(data) : data);
  }

  private put(number: number, frame: LiveLineFrame, bytes: Uint8Array<ArrayBuffer>) {
    if (this.over) return;
    const line = this.lines.get(number);
    if (line) line.waiting += bytes.length;
    this.said.push(...this.parts(frame, bytes));
    if (this.going) queueMicrotask(() => this.leave());
    else void this.say();
  }

  /** A message as the frames it goes in: one, or parts no longer than a request takes. */
  private parts(frame: LiveLineFrame, bytes: Uint8Array<ArrayBuffer>): Said[] {
    if (!bytes.length) return [{ frame, bytes }];
    const parts: Said[] = [];
    for (let at = 0; at < bytes.length; at += this.part) {
      const part = bytes.subarray(at, at + this.part), more = at + this.part < bytes.length || frame.more;
      parts.push({ frame: { ...frame, bytes: part.length, ...(more ? { more: true } : {}) }, bytes: part });
    }
    return parts;
  }

  private head(more: Partial<LiveLineSaid>): LiveLineSaid {
    return {
      tab: this.key, ...(this.fresh ? { fresh: true, at: this.server } : {}), ...(this.browser ? { browser: this.browser } : {}), ...(this.wide ? { wide: true } : {}),
      ...(seen() ? { seen: true } : {}), heard: this.heard, first: this.took + 1, frames: [], ...more,
    };
  }

  /** The next frames to say, as many as one request takes. */
  private next(most: number): Said[] {
    const some: Said[] = [];
    let bytes = 0;
    for (const one of this.said) {
      if (!one.bytes || some.length === liveLineBounds.framesMost || some.length > 0 && bytes + one.bytes.length > most) break;
      some.push(one);
      bytes += one.bytes.length;
    }
    return some;
  }

  private async say() {
    if (this.saying) return;
    this.saying = true;
    for (const failed = new Failing(); !this.over && !this.going;) {
      const pause = this.saidAt + SAY_PAUSE_MS - performance.now();
      if (pause > 0 && seen()) await sleep(pause);
      const some = this.next(this.part);
      if (!some.length && !this.changed) break;
      this.changed = false;
      this.saidAt = performance.now();
      const bodies = some.map(({ bytes }) => bytes ?? nothing);
      const size = bodies.reduce((all, { length }) => all + length, 0);
      const asked = await askDoor(this.server, this.head({ frames: some.map(({ frame }) => frame) }), bodies,
        { signal: AbortSignal.timeout(ANSWER_WAIT_MS + size / SLOWEST_BYTES_MS) });
      if (this.over) return;
      if (!("answer" in asked)) {
        // The proxy takes less than that at once: none of it reached the server, and it goes in smaller parts.
        if (asked.status === 413 && this.part > SMALLEST_PART) this.smaller();
        else if (!await this.tryAgain(asked, failed)) return;
        continue;
      }
      failed.over();
      this.fresh = false;
      this.taken(asked.answer.took);
      // Something was said: what comes back of it is heard now, not when a tab not held next hears.
      if (some.length) this.wake?.();
    }
    this.saying = false;
  }

  private smaller() {
    this.part = Math.max(SMALLEST_PART, this.part >> 2);
    this.said = this.said.flatMap((one) => (one.bytes ? this.parts(one.frame, one.bytes) : [one]));
  }

  private taken(took: number) {
    while (this.took < took && this.said.length) {
      const { frame, bytes } = this.said.shift()!, line = this.lines.get(frame.line);
      if (line) line.waiting -= bytes?.length ?? 0;
      this.took++;
    }
  }

  private async hear() {
    if (this.hearing) return;
    this.hearing = true;
    for (const failed = new Failing(); !this.over && !this.going && this.lines.size > 0;) {
      this.holds = new AbortController();
      const late = window.setTimeout(() => this.holds?.abort(), liveLineBounds.holdMs + ANSWER_WAIT_MS);
      const asked = await askDoor(this.server, this.head({ hold: true }), [], { signal: this.holds.signal });
      window.clearTimeout(late);
      if (this.over) return;
      if (!("answer" in asked)) {
        if (!await this.tryAgain(asked, failed)) return;
        continue;
      }
      failed.over();
      this.fresh = false;
      this.taken(asked.answer.took);
      let at = 0;
      for (const [index, frame] of asked.answer.frames.entries()) {
        const bytes = asked.bytes.subarray(at, at += frame.bytes ?? 0), number = asked.answer.first + index;
        if (number !== this.heard + 1) continue;
        this.heard = number;
        this.told(frame, bytes);
        // What a message set off runs before the next, as between a WebSocket's.
        await null;
      }
      if (asked.answer.again) await new Promise<void>((done) => { this.wake = done; window.setTimeout(done, asked.answer.again); });
      this.wake = null;
    }
    this.hearing = false;
  }

  private told(frame: LiveLineFrame, bytes: Uint8Array<ArrayBuffer>) {
    const line = this.lines.get(frame.line);
    if (!line) return;
    line.last = performance.now();
    switch (frame.is) {
      case liveLineKinds.opened: return line.hears.opened(frame.protocol ?? "");
      case liveLineKinds.text: return line.hears.message(decoder.decode(bytes));
      // Bytes of its own, as a WebSocket's message has: not a part of the answer's.
      case liveLineKinds.binary: return line.hears.message(bytes.slice());
      case liveLineKinds.refused: return this.ended(frame.line, NO_WORD, "");
      case liveLineKinds.closed: return this.ended(frame.line, frame.code ?? NO_WORD, frame.reason ?? "");
    }
  }

  private ended(number: number, code: number, reason: string) {
    const line = this.lines.get(number);
    if (!line) return;
    window.clearTimeout(line.ends);
    this.lines.delete(number);
    if (!this.lines.size && !this.over) this.rest = window.setTimeout(() => { if (!this.lines.size) this.end(); }, REST_MS);
    line.hears.closed(code, reason);
  }

  /** Waits to ask again what wasn't answered; false where the lines are cut instead. */
  private async tryAgain({ status, after }: { status: number; after: number }, failed: Failing): Promise<boolean> {
    // The server no longer has it (it started again), or it never began: at once, as a WebSocket that doesn't open.
    const none = status === 410 || this.fresh;
    if (none) this.fresh = true;
    if (none || failed.lasts(status === 502 ? CUT_AWAY_MS : CUT_AFTER_MS)) {
      this.end();
      return false;
    }
    await sleep(Math.max(Math.min(after, 5_000), failed.pause()));
    return !this.over;
  }

  /** Ends the tab, its lines cut; the next line opened is another's. */
  private end() {
    if (this.over) return;
    this.over = true;
    if (tabs.get(this.server) === this) tabs.delete(this.server);
    document.removeEventListener("visibilitychange", this.onSight);
    window.removeEventListener("pagehide", this.onGoing);
    window.removeEventListener("pageshow", this.onBack);
    this.holds?.abort();
    this.wake?.();
    if (!this.fresh) this.leave();
    for (const number of [...this.lines.keys()]) this.ended(number, NO_WORD, "");
  }

  /** Says the page is going, with what it said last, in a request that goes on without it. */
  private leave() {
    const some = this.next(LEAVING_BYTES);
    void askDoor(this.server, this.head({ leaving: true, frames: some.map(({ frame }) => frame) }), some.map(({ bytes }) => bytes ?? nothing), { keepalive: true })
      .then((asked) => { if ("answer" in asked) this.taken(asked.answer.took); });
  }

  private readonly onSight = () => {
    if (!this.lines.size) return;
    this.changed = true;
    this.wake?.();
    void this.say();
  };

  private readonly onGoing = () => {
    if (!this.lines.size) return;
    this.going = true;
    this.leave();
  };

  // Shown again as it was left, its lines were closed as it went.
  private readonly onBack = (event: PageTransitionEvent) => {
    if (event.persisted && this.going) this.end();
  };

  /** Notes that the server's requests share one connection, which none held then keeps from another. */
  private followWide() {
    try {
      const watch = new PerformanceObserver((list) => {
        for (const entry of list.getEntries() as PerformanceResourceTiming[]) {
          if (!entry.name.endsWith(liveLinePath) || !entry.nextHopProtocol) continue;
          this.wide = /^h[23]/u.test(entry.nextHopProtocol);
          watch.disconnect();
        }
      });
      watch.observe({ type: "resource" });
    } catch {
      // Not told, it counts as one whose requests take a connection each.
    }
  }
}

function sleep(ms: number): Promise<void> {
  return new Promise((done) => { window.setTimeout(done, ms); });
}

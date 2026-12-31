// What a page needed of its server and didn't get, as the server was out of
// reach — an app's files, its words, what it is —, it asks for again by
// itself: a second after, then a little later each time, up to half a minute, and
// at once as the browser has its network back, as the page is looked at again
// or as its person asks. What didn't come is told from what isn't there: only
// the first is asked for again.

/** What the server says of an address: it is there; there is nothing there, for this person at least; or nothing that tells, out of reach or busy. */
export type Standing = "there" | "none" | "away";

/** How long an answer is waited for: a network that stopped neither answers nor fails. */
const ANSWER_MS = 10_000;

/** What an answer's status says of what was asked for. */
export const standingBy = (status: number): Standing => (status < 400 ? "there" : status >= 500 || status === 408 || status === 429 ? "away" : "none");

/** Gives up on an answer that is that long in coming. */
export const answerInTime = (): AbortSignal => AbortSignal.timeout(ANSWER_MS);

/** What the server says of an address, asked anew with nothing of it read. */
export function standingOf(address: string): Promise<Standing> {
  return fetch(address, { method: "HEAD", credentials: "omit", cache: "no-store", signal: answerInTime() })
    .then(({ status }) => standingBy(status), () => "away" as const);
}

const FIRST_MS = 1_000;
const LATER = 1.5;
const MOST_MS = 30_000;
/** Those whose server is back together don't all ask in one moment. */
const SPREAD_MS = 500;

export type Asking = {
  /** Asks at once, as the person pressed for it. */
  now: () => void;
  stop: () => void;
};

/** Asks again, from a second after now on, till `ask` says that it has what it asked for. */
export function askAgain(ask: () => Promise<boolean>): Asking {
  let tries = 0;
  let timer = 0;
  let asking = false;
  let over = false;
  const later = (wait: number) => {
    window.clearTimeout(timer);
    if (!over) timer = window.setTimeout(() => void go(), wait);
  };
  const go = async () => {
    if (asking || over) return;
    asking = true;
    window.clearTimeout(timer);
    const has = await ask().catch(() => false);
    asking = false;
    if (has) return stop();
    tries += 1;
    later(Math.min(MOST_MS, FIRST_MS * LATER ** tries) * (1 + Math.random() / 4));
  };
  const online = () => {
    tries = 0;
    later(Math.random() * SPREAD_MS);
  };
  const shown = () => {
    if (document.visibilityState === "visible") void go();
  };
  const stop = () => {
    over = true;
    window.clearTimeout(timer);
    window.removeEventListener("online", online);
    document.removeEventListener("visibilitychange", shown);
  };
  window.addEventListener("online", online);
  document.addEventListener("visibilitychange", shown);
  later(FIRST_MS);
  return { now: () => void go(), stop };
}

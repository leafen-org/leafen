// What an app's screen reaches outside by itself — the addresses its
// administrator opened to it (network.direct), its peer connections — ends in
// a screen that stands open as it is shut. The page around the screen has the
// screen's page narrow itself (internal/appframe/narrow.go), where everything
// its person wrote stays. One that says in no time that it is done, as its
// code kept Leafen's from its work or runs a worker, is told that it opens
// anew, has a moment to keep what it holds, and then does. A screen that never
// had what was shut is left as it is.

/** How that stands: the rules a page is held to now, the addresses in them that are outside. */
export type Reach = { rules: string; direct: string[]; webrtc: boolean };

export type Narrowing = {
  /** Hears how it stands now. */
  hear: (now: Reach) => void;
  /** What the page in the frame still has. */
  has: () => { direct: string[]; webrtc: boolean };
  /** Whether the screen is about to open anew. */
  leaves: () => boolean;
  /** Hears what Leafen's own script in the screen's page says, and says whether it was of this. */
  takes: (message: { leafen?: unknown; of?: unknown; all?: unknown }) => boolean;
  /** The screen is no longer there. */
  end: () => void;
};

/** How long the screen has to say it is done, and then to keep what it holds: the server says it again as often (screen_ways.go). */
const ENDS_MS = 2_900;
/** How long after a change a page that comes may have been sent before it. */
const RACED_MS = 30_000;

/** Narrows a screen as what it reaches is shut; `retell` tells it anew where it is, `reopen` opens it anew. */
export function narrowing(frame: HTMLIFrameElement, opened: Reach, { retell, reopen }: { retell: () => void; reopen: () => void }): Narrowing {
  let stands = opened;
  // What the page in the frame has yet, and what was shut to it since it came.
  let has = { direct: opened.direct, webrtc: opened.webrtc };
  let lost = { direct: false, webrtc: false, at: -Infinity };
  let asked: { of: string; until: number } | undefined;
  let leaves = 0, over = false;

  const ask = () => {
    const of = Array.from(crypto.getRandomValues(new Uint32Array(4)), (part) => part.toString(36)).join("");
    // Asked again meanwhile, as another page came or more was shut, it has no longer for it.
    asked = { of, until: asked?.until ?? performance.now() + ENDS_MS };
    frame.contentWindow?.postMessage({ leafen: "narrow", of, rules: stands.rules, direct: lost.direct, webrtc: lost.webrtc }, "*");
    window.setTimeout(look, ENDS_MS + 50);
  };
  // Looked at as it is said again how it stands too: the timers of a tab out of sight rest.
  function look(): void {
    if (over) return;
    const now = performance.now();
    if (leaves && now >= leaves) {
      over = true;
      reopen();
    } else if (!leaves && asked && now >= asked.until) leave();
  }
  function leave(): void {
    asked = undefined;
    leaves = performance.now() + ENDS_MS;
    retell();
    window.setTimeout(look, ENDS_MS + 50);
  }

  return {
    hear: (now) => {
      if (over) return;
      stands = now;
      const direct = has.direct.some((each) => !now.direct.includes(each)), webrtc = has.webrtc && !now.webrtc;
      if (direct || webrtc) {
        has = { direct: has.direct.filter((each) => now.direct.includes(each)), webrtc: has.webrtc && now.webrtc };
        lost = { direct: direct || Boolean(asked) && lost.direct, webrtc: webrtc || Boolean(asked) && lost.webrtc, at: performance.now() };
        if (!leaves) ask();
      }
      look();
    },
    has: () => has,
    leaves: () => leaves > 0,
    takes: (message) => {
      // Another page of the app's came in the frame: by what is open now, but for one sent as it was shut.
      if (message.leafen === "page") {
        has = { direct: stands.direct, webrtc: stands.webrtc };
        if (!over && !leaves && (asked || performance.now() - lost.at < RACED_MS)) ask();
        return false;
      }
      if (message.leafen !== "narrowed") return false;
      if (over || !asked || message.of !== asked.of) return true;
      if (message.all === true) {
        asked = undefined;
        retell();
      } else leave();
      return true;
    },
    end: () => { over = true; },
  };
}

// When an app's screen, opened in a frame, is shown: unseen till it has been
// told where it is and how its person has Leafen — it starts in its own
// default colors, a white screen in a dark Leafen — and has drawn something,
// with a line that the app opens in its place meanwhile. One rule for the
// app's own page (platform-web/src/screen.ts) and for its places in Leafen's
// pages (web/src/components/apps/useAppFrameReveal.ts).

/** After the screen has been told, and has what it asked for, to draw itself. */
const AFTER_READY_MS = 80;
/** A screen that opens no channel shows this long after its page loaded. */
const WITHOUT_CHANNEL_MS = 1500;
/** How long the words the screen still asks for keep it unseen. */
const ASKING_MS = 1500;
/**
 * A screen that is to tell when it is drawn, and hasn't, shows this long after its page loaded and the last of what it
 * asked Leafen for came: what it draws may be nothing that can be told (a closed shadow tree), or nothing at all.
 */
const NOTHING_TOLD_MS = 1000;
/** From the screen's word that something of it is drawn to the next picture, which has it. */
const A_FRAME_MS = 20;

export type FrameReveal = {
  /** The screen's channel opened: it decides when the screen shows, not the frame's load. */
  opened: () => void;
  /** The screen has been told where it is. */
  ready: () => void;
  /** The screen asks for its words, without which it has nothing to say, and has them. */
  asked: () => void;
  answered: () => void;
  /** The screen asks Leafen for anything else, which it may draw from, and has it. */
  waits: () => void;
  came: () => void;
  /** The screen's page says it will tell when something of it is drawn (internal/appframe/drawn.go), and that it is. */
  draws: () => void;
  drawn: () => void;
  /** The frame's page loaded. */
  loaded: () => void;
  /** The frame is gone: it shows nothing more. */
  stop: () => void;
};

/**
 * Calls `show` once the screen is to be seen, whatever becomes of it: one
 * that never answers shows what it has once its page loaded — and, with
 * `most`, after that long even where it never finishes loading, or what it
 * asked for never comes.
 */
export function frameReveal(show: () => void, most = 0): FrameReveal {
  let timer = 0;
  let channel = false;
  let told = 0;
  let asking = 0;
  let waiting = 0;
  let whole = false;
  let undrawn = false;
  let tells = false;
  let done = false;
  const last = most > 0 ? window.setTimeout(() => finish(), most) : 0;
  const stop = () => {
    window.clearTimeout(timer);
    window.clearTimeout(last);
  };
  function finish() {
    if (done) return;
    done = true;
    stop();
    show();
  }
  const after = (wait: number) => {
    window.clearTimeout(timer);
    if (!done) timer = window.setTimeout(finish, wait);
  };
  const settle = () => {
    // Nothing is told a screen that opens no channel, and what it draws puts nothing off: it shows by its load.
    if (!told) return;
    window.clearTimeout(timer);
    if (undrawn) {
      if (whole && asking === 0 && waiting === 0) after(NOTHING_TOLD_MS);
      return;
    }
    const since = performance.now() - told;
    // One that tells when it is drawn needs no guess at how long that takes past what it was told.
    after(asking > 0 ? Math.max(0, ASKING_MS - since) : tells ? Math.max(A_FRAME_MS, AFTER_READY_MS - since) : AFTER_READY_MS);
  };
  return {
    opened: () => {
      channel = true;
      window.clearTimeout(timer);
    },
    ready: () => {
      told ||= performance.now();
      settle();
    },
    asked: () => {
      asking += 1;
      settle();
    },
    answered: () => {
      asking = Math.max(0, asking - 1);
      settle();
    },
    waits: () => {
      waiting += 1;
      if (undrawn) settle();
    },
    came: () => {
      waiting = Math.max(0, waiting - 1);
      if (undrawn) settle();
    },
    // Only where an end is set to the waiting: a screen that never draws would be covered for good.
    draws: () => {
      tells = undrawn = most > 0;
      settle();
    },
    drawn: () => {
      undrawn = false;
      settle();
    },
    loaded: () => {
      whole = true;
      if (!channel) after(WITHOUT_CHANNEL_MS);
      else if (undrawn) settle();
    },
    stop,
  };
}

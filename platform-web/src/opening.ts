// An app's screen as it opens in its frame — on the app's own page, in a
// place in a page, for a guest —: seen once it has drawn itself
// (shared-web frameReveal.ts), and opened again by itself where something it
// opens with didn't come (shared-web frameCame.ts): its page, a script or a
// style written in it, its first words (appWords.ts). Meanwhile the line
// stands over it that the app opens, and from the second try on that Leafen
// doesn't answer, with a button that tries at once: the words of an app whose
// info didn't come (main.ts).
//
// Only a screen that never opened is opened again: one that did may hold what
// its person is writing, and is left as it is whatever becomes of the network
// — nor is one opened anew by itself that they pressed in as it stood half
// open for long. An app of many pages opens at each it goes on to: the one
// before is gone then, with what was in it, and one that didn't come is opened
// again there.
import type { Reading } from "@leafen/shared-web/appWords";
import { frameCame, type Lost } from "@leafen/shared-web/frameCame";
import { frameReveal, type FrameReveal } from "@leafen/shared-web/frameReveal";
import { followFramePresses, onFramePress } from "@leafen/shared-web/framePresses";
import { askAgain, standingOf, type Asking } from "@leafen/shared-web/serverBack";
import type { OpenedFocus } from "./openedFocus";
import { element, failureLine } from "./parts";
import { wordsIn } from "./words";

/** The most a screen that never finishes loading, or waits for an answer that never comes, stays unseen once its page is there: what it has by then is shown. */
const OPENING_MOST_MS = 10_000;
/** How much longer one that has nothing to show by then is said to open: its code may never come, on a line that neither answers nor fails. */
const STILL_MS = 20_000;
/** How often in a row a screen is opened again that the server has all of, and its files still fail: its own code asks for one it hasn't. */
const MOST_ROUNDS = 3;
/** How soon the first of those is, each next twice as long after. */
const ROUND_MS = 500;
/** How often the server is asked for a file that alone doesn't come, the page and the rest there, before the screen is shown without it: something on this device may keep it from coming for good, as a blocker does. */
const MOST_ALONE = 3;
/** From the words a screen waited for to what it draws with them. */
const WORDED_MS = 100;

type Opens = {
  frame: HTMLIFrameElement;
  /** Where the screen opens, and the folder of the app's files there. */
  address: string;
  folder: string;
  language: () => string;
  /** The line that the app opens, which stands in the screen's place till it is seen; without one the screen is seen from the start. */
  note?: HTMLElement;
  /** Told as the screen, unseen till then, is seen, or what stands in its place for it is. */
  shown?: () => void;
  /** Told as it opened first, and each time it is opened again or goes on to another page of its own. */
  opened?: () => void;
  again?: (turn: number) => void;
  /** The keys, which the screen has as its person opened it by a press (openedFocus.ts). */
  focus: OpenedFocus;
};

export type ScreenOpening = {
  /** Takes a message of Leafen's own scripts in the screen's page, and says whether it was one. */
  takes: (message: { leafen?: unknown; file?: unknown }) => boolean;
  /** The screen's channel opened; and it has been told where it is, which one that opened none yet isn't. */
  hello: () => void;
  told: () => void;
  /** It asks for its words, read as `read` does, without which it has nothing to say. */
  words: <T>(read: (reading: Pick<Reading, "late" | "signal">) => Promise<T>) => Promise<T>;
  /** It asks for anything else, and has it. */
  asks: () => void;
  has: () => void;
  /** Which of its openings this is: what an earlier one asked for is told to no one. */
  turn: () => number;
};

/** The line that an app opens; one the server is making ready first, just installed, says that. */
export function openingLine(language: string, readying = false): HTMLElement {
  const { opening, readying: made } = wordsIn(language, "main");
  const line = element("p", readying ? made : opening);
  line.id = "note";
  line.setAttribute("role", "status");
  return line;
}

/** Follows a screen its frame has just been sent to. */
export function followOpening({ frame, address, folder, language, note, shown, opened, again, focus }: Opens): ScreenOpening {
  let turn = 0, rounds = 0, words = 0;
  // Whether it is seen, whether its code runs — it said hello, or its page loaded whole —, and both, with its words: it opened.
  let seen = false, begun = false, done = false;
  // Whether it opened its channel, and whether something of it is drawn.
  let speaks = false, drew = false;
  // Whether it is seen as it is, a file of it never having come.
  let lacks = false;
  // Its words are late, and whether it was to be seen meanwhile.
  let late = false, held = false;
  let pressed = false, told = false;
  let reveal: FrameReveal | undefined;
  let line: HTMLElement | undefined = note;
  let asking: Asking | undefined;
  let timer = 0;
  let over = new AbortController();
  const main = () => wordsIn(language(), "main");
  const covers = () => frame.classList.contains("unseen");
  /** Whether the line there says that something didn't come. */
  const failing = () => covers() && line?.className === "failure";
  /** Puts a line in the screen's place, over it. */
  const stands = (next: HTMLElement) => {
    frame.classList.add("unseen");
    if (line?.isConnected) line.replaceWith(next);
    else frame.after(next);
    line = next;
  };
  const opens = () => {
    if (covers() && line?.id === "note") return;
    stands(note ?? openingLine(language()));
  };
  const says = (said: string, run: () => void) => {
    focus.covered();
    stands(failureLine(said, { label: main().again, run }));
    shown?.();
  };
  const uncover = () => {
    seen = true;
    held = false;
    frame.classList.remove("unseen");
    line?.remove();
    shown?.();
    focus.seen();
    finish();
  };
  const show = () => {
    held = !done;
    release();
    if (!held) return;
    if (!covers()) opens();
    // It goes on coming under the line, for a slow line; its person may have it opened anew.
    const at = turn;
    window.setTimeout(() => { if (held && at === turn && !failing()) says(main().unreachable, open); }, STILL_MS);
  };
  /** Shows what was to be seen already: a screen that waits for its words, or whose code is still on its way and that has nothing drawn, has nothing to show. */
  function release(): void {
    if (held && !late && (begun || drew)) uncover();
  }
  function finish(): void {
    if (done || !seen || !begun || words > 0) return;
    done = true;
    rounds = 0;
    came.rest();
    if (!told) opened?.();
    told = true;
  }
  /** Another page of the app's is in the frame, or to be: nothing the one before it asked for is told to it. */
  const anew = () => {
    turn += 1;
    over.abort();
    over = new AbortController();
    asking?.stop();
    window.clearTimeout(timer);
    reveal?.stop();
    reveal = undefined;
    words = 0;
    begun = done = speaks = drew = lacks = late = held = pressed = false;
    again?.(turn);
  };
  const open = () => {
    anew();
    seen = false;
    focus.anew();
    opens();
    const at = came.at(), here = came.here();
    came.start(rounds, at);
    // One that is there without its script goes there by itself (internal/appframe/came.go).
    if (here && at.includes("#")) frame.contentWindow?.postMessage({ leafen: "anew" }, "*");
    else frame.src = at;
  };
  const lost = (why: Lost, look: () => Promise<Lost>, on = false) => {
    if (on) {
      anew();
      seen = false;
    }
    if (done) return;
    reveal?.stop();
    const waits = () => says(main().unreachable, () => {
      opens();
      if (pressed) open();
      else asking?.now();
    });
    // Seen half open for long and pressed in, it is opened anew as its person says.
    if (pressed) return waits();
    if (why === "there") {
      rounds += 1;
      if (rounds > MOST_ROUNDS) {
        // It has all it can have: what it makes of that is shown as it is.
        if (came.here()) uncover();
        else says(main().failed, () => window.location.reload());
        return;
      }
      opens();
      timer = window.setTimeout(open, ROUND_MS * 2 ** (rounds - 1));
      return;
    }
    if (why === "none") return says(main().failed, () => window.location.reload());
    if (!seen) opens();
    let alone = 0;
    asking = askAgain(async () => {
      const now = await look();
      if (now === "there" || now === "none") {
        // Seen as it is meanwhile, it is opened anew only where its code never ran and nobody used it.
        if (!lacks || !speaks && !pressed) open();
        return true;
      }
      if (lacks) return speaks;
      if (now === "part" && (alone += 1) >= MOST_ALONE) {
        lacks = true;
        uncover();
      } else if (now === "away" && !failing()) waits();
      return false;
    });
  };
  const came = frameCame({
    address, folder, lost,
    page: (on) => {
      if (on) anew();
      if (done) return;
      asking?.stop();
      window.clearTimeout(timer);
      if (covers()) opens();
      reveal?.stop();
      begun = drew = held = false;
      reveal = frameReveal(() => came.settled(show), OPENING_MOST_MS);
    },
    whole: () => {
      begun = true;
      reveal?.loaded();
      release();
      finish();
    },
  });
  if (note || shown) frame.classList.add("unseen");
  followFramePresses();
  onFramePress((of) => { pressed ||= of === frame && !covers(); });
  frame.addEventListener("load", came.loaded);
  came.start(rounds);
  return {
    takes: (message) => {
      if (came.takes(message)) return true;
      // Leafen's own script in its page tells that something of it is drawn (internal/appframe/drawn.go).
      if (message.leafen === "draws") reveal?.draws();
      else if (message.leafen === "drawn") {
        drew = true;
        reveal?.drawn();
        release();
      } else return false;
      return true;
    },
    hello: () => {
      begun = speaks = true;
      came.opened();
      reveal?.opened();
    },
    told: () => {
      if (!speaks) return;
      reveal?.ready();
      if (held) timer = window.setTimeout(release, WORDED_MS);
      finish();
    },
    words: (read) => {
      const { signal } = over;
      words += 1;
      reveal?.asked();
      return read({ signal, late: (tries, now) => {
        // One that opened, or is being used, hears its words as they come.
        if (signal.aborted || done || pressed) return;
        late = true;
        if (tries > 1 && !failing()) says(main().unreachable, () => {
          opens();
          now();
        });
      } }).finally(() => {
        if (signal.aborted) return;
        words -= 1;
        reveal?.answered();
        if (words > 0) return;
        const was = late;
        late = false;
        if (!was || !covers()) return finish();
        opens();
        // Else its reveal shows it, which waits for what it draws.
        held ||= seen;
        timer = window.setTimeout(release, WORDED_MS);
      });
    },
    asks: () => reveal?.waits(),
    has: () => reveal?.came(),
    turn: () => turn,
  };
}

/**
 * The line that Leafen didn't answer, in place of a page it was to tell what
 * the app is: `run` goes on as `answers` says that it does again — as the
 * page's own address is answered for, unless said —, or at once as the person
 * presses, while the line stands.
 */
export function unansweredLine(said: string, again: string, run: () => void, answers = async () =>
  (await standingOf(window.location.pathname + window.location.search)) !== "away"): HTMLElement {
  const goes = () => {
    asking.stop();
    run();
  };
  const line = failureLine(said, { label: again, run: goes });
  const asking = askAgain(async () => {
    if (!line.isConnected) return true;
    if (!(await answers())) return false;
    if (line.isConnected) goes();
    return true;
  });
  return line;
}

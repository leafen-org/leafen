import { type RefObject, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import type { Reading } from "../../../../shared-web/src/appWords";
import { frameCame, type Lost } from "../../../../shared-web/src/frameCame";
import { pressedInAt } from "../../../../shared-web/src/framePresses";
import { frameReveal } from "../../../../shared-web/src/frameReveal";
import { askAgain, standingOf, type Asking } from "../../../../shared-web/src/serverBack";
import { appFolder } from "./appFolder";

/** Reads an app's words as `read` does, told as they are late in coming. */
export type ReadsWords = <T>(read: (reading: Reading) => Promise<T>, signal?: AbortSignal) => Promise<T>;

/** Where a frame opens, a page plugin's or a service's screen's, and how it is opened again. */
type Opens = {
  /** Which app it is, or which service's screen. */
  of: string;
  frame: RefObject<HTMLIFrameElement | null>;
  /** The address of its page, "" while there is none yet. */
  address: string;
  /** Opens the app anew. */
  again: () => void;
  /** Says in the frame's place that Leafen doesn't answer, and opens the app anew once it does. */
  away: () => void;
  /** Its window holds changes that aren't saved: one that opened stays as it is, wherever it went. */
  holds?: () => boolean;
};

/** How often in a row it is opened again where the server answers and yet something of it fails, and how soon the first time. */
const MOST_ROUNDS = 2;
const ROUND_MS = 500;
/** And where a file alone doesn't come, the page and the rest there, how often it is asked for before the app is shown without it: something on this device may keep it from coming for good, as a blocker does. */
const MOST_ALONE = 3;

// An app's page starts in its own default colors and learns Leafen's theme
// when its channel opens, so until then a dark Leafen showed a white frame
// (2026-11-05, on a busy machine for seconds). The frame stays unseen until
// the app has had its theme; a page that opens no channel shows soon after
// it loads (shared-web frameReveal.ts). One whose page, scripts, styles or
// first words didn't come isn't shown at all but opened again (shared-web
// frameCame.ts), never one that opened: the person may be writing in it. One
// that went on to another page of its own, which didn't come, has nothing left
// of theirs, and is opened again at its first.
export function useAppFrameReveal(frame: string, opens: Opens) {
  const [shown, setShown] = useState("");
  const latest = useRef(opens);
  latest.current = opens;
  const rounds = useRef(0);
  // Whether what didn't come can be had is asked while the app isn't there: it goes on past the frame.
  const asking = useRef<Asking | null>(null);
  useEffect(() => () => asking.current?.stop(), [opens.of]);
  const { address } = opens;
  const opening = useMemo(() => {
    let begun = false, spoke = false, seen = false, done = false, once = false, asked = 0, timer = 0;
    // Since the page there came: the one before it had presses of its own.
    let since = 0;
    const pressed = () => {
      const at = latest.current.frame.current;
      return Boolean(at) && (pressedInAt(at as HTMLIFrameElement) ?? 0) > since;
    };
    const finish = () => {
      if (!seen || !begun || asked > 0) return;
      done = once = true;
      rounds.current = 0;
      came?.rest();
    };
    // Said from the second time on that it isn't had (`said`): it may be there again in a moment.
    const away = (look: () => Promise<Lost>, said = false) => {
      asking.current?.stop();
      asking.current = askAgain(async () => {
        const now = await look();
        if (now === "away" || now === "part") {
          if (!said) latest.current.away();
          said = true;
          return false;
        }
        latest.current.again();
        return true;
      });
      if (said) latest.current.away();
    };
    // It stays in its place meanwhile, unseen, and is seen without the file where that never comes; one whose code
    // never ran, and that nobody used, is opened anew where the file is there after all.
    const without = (look: () => Promise<Lost>) => {
      let times = 0;
      asking.current?.stop();
      asking.current = askAgain(async () => {
        const now = await look();
        if (now === "there" || now === "none") {
          if (!seen || !spoke && !pressed()) latest.current.again();
          return true;
        }
        if (now === "away" && !seen) {
          away(look, true);
          return true;
        }
        if (now === "part" && (times += 1) === MOST_ALONE) show();
        return seen && spoke;
      });
    };
    const show = () => {
      seen = true;
      setShown(frame);
      finish();
    };
    const reveal = frameReveal(() => (came ? came.settled(show) : show()));
    const came = address ? frameCame({
      address, folder: appFolder(address),
      page: (on) => {
        if (!on) return;
        begun = spoke = done = false;
        since = performance.now();
      },
      whole: () => {
        begun = true;
        reveal.loaded();
        finish();
      },
      lost: (why, look, on) => {
        if (once && latest.current.holds?.()) return;
        // The page it went on to, with nothing left of the one before.
        if (on) return away(look, why === "away");
        if (why === "part") return without(look);
        if (why === "away") return away(look);
        rounds.current += 1;
        if (rounds.current <= MOST_ROUNDS) timer = window.setTimeout(() => latest.current.again(), ROUND_MS * 2 ** (rounds.current - 1));
        // It has all it can have: what it makes of that is shown as it is.
        else if (came?.here()) show();
        else latest.current.away();
      },
    }) : null;
    const words: ReadsWords = (read, signal) => {
      asked += 1;
      reveal.asked();
      const late = (tries: number, _now: () => void, file: string) => {
        // One that opened, or is being used, hears its words as they come.
        if (tries > 1 && !done && !pressed()) away(() => standingOf(file), true);
      };
      return read({ late, signal }).finally(() => {
        asked -= 1;
        reveal.answered();
        finish();
      });
    };
    return {
      came, words,
      opened: () => {
        begun = spoke = true;
        came?.opened();
        reveal.opened();
      },
      ready: () => {
        reveal.ready();
        finish();
      },
      loaded: () => (came ?? reveal).loaded(),
      stop: () => {
        window.clearTimeout(timer);
        came?.stop();
        reveal.stop();
      },
    };
  }, [address, frame]);
  // Heard from the moment the frame is put in the page: one kept on this device is there, and has said its words, before a later effect runs.
  useLayoutEffect(() => {
    const heard = (event: MessageEvent) => {
      if (event.source !== null && event.source === latest.current.frame.current?.contentWindow && typeof event.data === "object" && event.data !== null) opening.came?.takes(event.data as object);
    };
    window.addEventListener("message", heard);
    if (opening.came) {
      asking.current?.stop();
      opening.came.start(rounds.current);
    }
    return () => {
      window.removeEventListener("message", heard);
      opening.stop();
    };
  }, [opening]);
  return {
    // Unseen by its opacity alone: a frame first laid out hidden or out of
    // reach of presses (visibility, pointer-events) never scrolled by a finger
    // in an iPhone's Safari, until its page was laid out anew (2026-11-14, the
    // drive's screen in Leafen's page; its full window scrolled). Its box
    // takes the presses while it opens (AppFrameBox).
    frameStyle: shown === frame ? undefined : { opacity: 0 },
    /** The frame is still unseen: its box says the app is opening (AppFrameBox). */
    waiting: shown !== frame,
    onChannelReady: opening.ready,
    /** The frame said hello: its channel, not its load, decides when it shows. */
    onChannelOpened: opening.opened,
    onFrameLoad: opening.loaded,
    /** Reads the words the app's screen asks for, without which it has nothing to say. */
    readWords: opening.words,
  };
}

import { type RefObject, useEffect, useRef, useState } from "react";
import { retryWhenServerMayAnswer, triesInRow } from "@/lib/serverReach";
import { serverSaysAwayNow } from "@/lib/serverAnswers";
import { ANSWERS, SLOW_MS, UNSAID_MS } from "../../../../shared-web/src/frameCame";
import { askAgain, standingOf } from "../../../../shared-web/src/serverBack";

// Whether a platform app's place in a page came: a page of Leafen's own (/a/<slug>/_/place/…), which says that it is
// ready as it begins. One that didn't come stood blank in the page, with no word of why: Chrome says that its frame
// loaded, Safari and Firefox nothing. So of one that isn't ready after a while the server is asked: where it doesn't
// answer for it the page says so in its place, and the place is opened again once it does; where it does, the place is
// given its time, longer at each round and where that answer was slow, and is opened again then. What the place holds that didn't come — the app's screen, its files — the
// place itself says and opens again (platform-web opening.ts).
const ROUND_MS = 500;
const AGAIN_MS = 1_000;
/** How often in a row it is opened again where the server answers for it all the same, before the page says that it doesn't come. */
const MOST_ROUNDS = 2;

/** Whether the server doesn't answer for the place's page. The phone app's page, of another origin, may read no answer of it, and hears whether the server answers at all. */
const isAway = async (address: string) => new URL(address, window.location.href).origin === window.location.origin
  ? await standingOf(address) === "away" : serverSaysAwayNow();

export function useSeatComes(open: boolean, address: string, frame: RefObject<HTMLIFrameElement | null>) {
  // Each opening of the place, and whether the page says that it doesn't come.
  const [turn, setTurn] = useState(0);
  const [away, setAway] = useState(false);
  const [tries] = useState(triesInRow);
  const ready = useRef(false);
  const rounds = useRef(0);
  const look = useRef<(sure: boolean) => void>(() => {});
  const shownAway = useRef(away);
  shownAway.current = away;
  useEffect(() => {
    if (!open) return undefined;
    let live = true, timer = 0;
    const waits = () => live && !ready.current;
    const again = () => {
      if ((rounds.current += 1) > MOST_ROUNDS) setAway(true);
      else setTurn((value) => value + 1);
    };
    // `sure` that it isn't there, by what the browser shows in its place.
    look.current = async (sure) => {
      window.clearTimeout(timer);
      let asked = performance.now(), isGone = await isAway(address);
      if (isGone && !shownAway.current) {
        // It may be there again in a moment.
        await new Promise((later) => { timer = window.setTimeout(later, AGAIN_MS); });
        asked = performance.now();
        isGone = await isAway(address);
        if (!isGone && waits()) return setTurn((value) => value + 1);
      }
      if (!waits()) return undefined;
      if (isGone) return setAway(true);
      const took = performance.now() - asked;
      timer = window.setTimeout(() => { if (waits()) again(); }, sure ? ROUND_MS : Math.max(SLOW_MS * 2 ** rounds.current, ANSWERS * took));
      return undefined;
    };
    timer = window.setTimeout(() => { if (waits()) look.current(false); }, UNSAID_MS);
    return () => {
      live = false;
      window.clearTimeout(timer);
    };
  }, [address, open, turn]);
  useEffect(() => {
    if (!away) return undefined;
    const again = () => setTurn((value) => value + 1);
    const stop = retryWhenServerMayAnswer(again, tries);
    const asking = rounds.current > MOST_ROUNDS ? null : askAgain(async () => {
      if (await isAway(address)) return false;
      again();
      return true;
    });
    return () => {
      stop();
      asking?.stop();
    };
  }, [address, away, tries, turn]);
  return {
    away,
    /** The frame's key: another at each opening. */
    turn,
    /** Whether the place in the frame now said that it is ready. */
    ready,
    onReady: () => {
      ready.current = true;
      rounds.current = 0;
      setAway(false);
    },
    /** The frame loaded. Where its page is of this page's origin, whether the place is in it can be read: one that loaded itself again may have gone. */
    onLoad: () => {
      const at = frame.current;
      const gone = at !== null && new URL(at.src, window.location.href).origin === window.location.origin && !at.contentDocument?.getElementById("place");
      if (gone) ready.current = false;
      if (!ready.current) look.current(gone);
    },
    /** Opens it again, as the person pressed for it. */
    again: () => {
      setAway(false);
      setTurn((value) => value + 1);
    },
  };
}

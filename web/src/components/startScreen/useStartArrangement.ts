import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { afterNextPaint } from "@/lib/afterPress";
import { onAppsChanged } from "@/lib/appsChangedEvents";
import { serverLacksApi } from "@/lib/earlierServer";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import type { Session } from "@/types";
import { hearServer } from "../../../../shared-web/src/openOnServer";
import type { OpenScreenHears } from "../../../../shared-web/src/openScreenWire.generated";
import { changeStartScreen, readStartScreen, type StartScreenAnswer, type StartScreenChange } from "./startScreenApi";
import { NO_ARRANGEMENT, type Arrangement } from "./startArrangement";

/** What the start screen hears its changes by on the socket it holds (contracts/open-screen-wire.json startScreen). */
const HEARS = "start-screen" satisfies OpenScreenHears;
/** A return to the screen within this of the last read reads nothing more. */
const REST_MS = 3_000;

const arrangementOf = ({ places, featured }: StartScreenAnswer): Arrangement => ({
  order: places.map(({ id }) => id),
  hidden: places.filter(({ hidden }) => hidden).map(({ id }) => id),
  unread: Object.fromEntries(places.filter(({ unread }) => unread).map(({ id, unread }) => [id, unread ?? 0])),
  featured: featured ?? null,
});

/** The unread counts kept of the places still here. */
function keptUnread(unread: Arrangement["unread"], order: readonly string[]): Arrangement["unread"] {
  return Object.fromEntries(order.filter((id) => unread[id]).map((id) => [id, unread[id]]));
}

/** What a change makes of an arrangement before the server has said so. */
function changed(from: Arrangement, { order, hide = [], show = [], setAside }: StartScreenChange): Arrangement {
  return {
    order: order ?? from.order,
    hidden: [...from.hidden.filter((id) => !show.includes(id) && !hide.includes(id)), ...hide],
    unread: from.unread,
    featured: setAside ? null : from.featured,
  };
}

/**
 * The person's own order of the start screen and what they hid on it, kept
 * with their account: first as this browser last had it (`first`), then as
 * the server says. A change shows at once and goes to the server after the
 * frame that shows it, one at a time, so the last one made is the one that
 * stays; one it refuses puts the screen back as the server has it, and
 * `failed` says so. The screen follows a change made elsewhere — on another
 * device, by the person's agent — and the unread counts as it comes back into
 * view; a change of the server's apps reads the places alone, the counts kept
 * as they are. `keep` is told each arrangement the server said. `known` says whether
 * there is one to draw by: kept here, or answered — or never to come, from a
 * server of an earlier release, which the app's window may be on and which
 * keeps none (`kept` is false there: its places stay as they are).
 */
export function useStartArrangement(session: Session, { first, keep, failed }: {
  first: Arrangement | undefined;
  keep(arrangement: Arrangement): void;
  failed(failure: unknown): void;
}): { arrangement: Arrangement; known: boolean; kept: boolean; change(change: StartScreenChange): void } {
  const [said, setSaid] = useState(first ?? NO_ARRANGEMENT);
  const [known, setKnown] = useState(first !== undefined);
  const [lacking, setLacking] = useState(false);
  // Changes made here the server hasn't answered yet, the oldest first.
  const [waiting, setWaiting] = useState<readonly StartScreenChange[]>([]);
  const queue = useRef<StartScreenChange[]>([]);
  const sending = useRef(false);
  const readings = useRef(0);
  const told = useRef({ keep, failed });
  told.current = { keep, failed };
  const saidNow = useRef(said);
  saidNow.current = said;
  // An answer of the places alone keeps the unread counts the screen has.
  const take = useCallback((answer: StartScreenAnswer, counted = true) => {
    const arrangement = arrangementOf(answer);
    if (!counted) arrangement.unread = keptUnread(saidNow.current.unread, arrangement.order);
    saidNow.current = arrangement;
    setSaid(arrangement);
    setKnown(true);
    setLacking(false);
    told.current.keep(arrangement);
  }, []);

  const readNow = useRef<() => void>(() => undefined);
  useEffect(() => {
    const controller = new AbortController();
    let readAt = 0;
    let stopRetry = () => {};
    // Whether a reading under way counts what waits unread: one that
    // replaces it counts too, so the counts it was to bring aren't lost.
    let counting = false;
    const read = (counted = true) => {
      const mine = ++readings.current;
      counted ||= counting;
      counting = counted;
      if (counted) readAt = Date.now();
      void readStartScreen(session, controller.signal, counted).then((answer) => {
        stopRetry();
        if (mine === readings.current) counting = false;
        // A change made meanwhile is answered by its own request.
        if (!controller.signal.aborted && mine === readings.current && !sending.current) take(answer, counted);
      }, (failure: unknown) => {
        if (mine === readings.current) counting = false;
        if (controller.signal.aborted || !serverLacksApi(failure)) return;
        stopRetry();
        setKnown(true);
        setLacking(true);
      });
    };
    readNow.current = () => read();
    stopRetry = retryWhenServerMayAnswer(() => read());
    const back = () => {
      if (document.visibilityState === "visible" && Date.now() - readAt > REST_MS) read();
    };
    document.addEventListener("visibilitychange", back);
    window.addEventListener("focus", back);
    const stopHearing = hearServer(HEARS, () => read());
    // The server's apps changed, for everyone with a screen open: the places
    // again, without counting anew what waits unread, which no app changed.
    const stopApps = onAppsChanged(() => read(false));
    read();
    return () => {
      controller.abort();
      stopRetry();
      stopHearing();
      stopApps();
      document.removeEventListener("visibilitychange", back);
      window.removeEventListener("focus", back);
    };
  }, [session, take]);

  const send = useCallback(async () => {
    if (sending.current) return;
    sending.current = true;
    try {
      while (queue.current.length) {
        const [next] = queue.current;
        try {
          const answer = await changeStartScreen(session, next);
          queue.current.shift();
          readings.current += 1;
          take(answer);
        } catch (failure) {
          // What comes after it was made on a screen the server doesn't have: all of it goes back.
          queue.current = [];
          told.current.failed(failure);
          sending.current = false;
          readNow.current();
        }
        setWaiting([...queue.current]);
      }
    } finally {
      sending.current = false;
    }
  }, [session, take]);

  const change = useCallback((next: StartScreenChange) => {
    queue.current.push(next);
    setWaiting([...queue.current]);
    afterNextPaint(() => void send());
  }, [send]);

  const arrangement = useMemo(() => waiting.reduce(changed, said), [said, waiting]);
  return { arrangement, known, kept: !lacking, change };
}

import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "@/api";
import type { BringInCreateRequest, BringInStartRequest } from "@/bringInWire.generated";
import { readAndFollow } from "@/lib/followAcrossTabs";
import type { Session } from "@/types";
import { bringInGoesOn, notTheirs, type BringInRead } from "./bringInModel";

const EVERY_MS = 1500;

/**
 * One import by a link as its window follows it: made from what was pasted,
 * read again while the server goes on with it — by one of the person's tabs
 * for all of them —, and each thing done to it answered with how it stands
 * then. A read that fails leaves the last answer where it was, said beside it.
 */
export function useBringIn(session: Session, id: string) {
  const [bringIn, setBringIn] = useState<BringInRead | null>(null);
  const [failed, setFailed] = useState<unknown>(null);
  const [again, setAgain] = useState(0);
  const following = id || bringIn?.id || "";
  const goesOn = bringIn ? bringInGoesOn(bringIn.state) : !notTheirs(failed);
  // A change under way answers after a read that began before it: the older one is let go.
  const changes = useRef(0);
  useEffect(() => {
    if (!following) return undefined;
    const controller = new AbortController();
    const before = changes.current;
    const stop = readAndFollow(`bring-in:${session.user.id}:${following}`, EVERY_MS, goesOn,
      () => api.readBringIn(session, following, { signal: controller.signal }).catch((failure: unknown) => {
        if (!controller.signal.aborted) setFailed(failure);
        throw failure;
      }),
      (value) => {
        if (!value || typeof value !== "object" || before !== changes.current) return;
        setFailed(null);
        setBringIn(value as BringInRead);
      });
    return () => {
      stop();
      controller.abort();
    };
  }, [again, following, goesOn, session]);

  const change = useCallback(async (call: () => Promise<unknown>) => {
    const answer = await call();
    changes.current += 1;
    setFailed(null);
    if (answer && typeof answer === "object" && "state" in answer) setBringIn(answer as BringInRead);
    setAgain((turn) => turn + 1);
  }, []);
  const at = bringIn?.id ?? id;
  return {
    bringIn, failed,
    readAgain: () => { setFailed(null); setAgain((turn) => turn + 1); },
    make: (from: BringInCreateRequest) => change(() => api.bringIn(session, from)),
    start: (chosen: BringInStartRequest) => change(() => api.startBringIn(session, at, chosen)),
    askAdministrator: () => change(() => api.askAdministratorForBringIn(session, at)),
    undo: () => change(() => api.undoBringIn(session, at)),
    stop: () => change(() => api.stopBringIn(session, at)),
    /** Lets go of one, for another link in its place. */
    forget: () => { changes.current += 1; setBringIn(null); setFailed(null); },
  };
}

export type BringInFollowed = ReturnType<typeof useBringIn>;

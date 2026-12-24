// The live line while the workspace is open: every event handed on, what was
// missed before it first came up (its hello says) and while it was down read
// again, and whether it is down after having been up. The reader is present
// while it stands.
import { useEffect, useRef, useState } from "react";

import { openLive, type LiveEvent } from "./live";
import { setSender } from "./liveBus";
import { sentSinceOpened } from "./unheard";
import { startPresence } from "./usePresence";

export function useLiveLine(o: { ready: boolean; onEvent: (event: LiveEvent) => void; onFirst: (hello: LiveEvent) => void; onBack: () => void }): boolean {
  const [connecting, setConnecting] = useState(false);
  const wasUp = useRef(false);
  const latest = useRef(o);
  latest.current = o;
  useEffect(() => {
    if (!o.ready) return;
    const live = openLive(
      (event) => latest.current.onEvent(event),
      (up, hello) => {
        setConnecting(!up && wasUp.current);
        if (!up || !hello) return;
        // What reads again as the line comes up asks which (unheard.ts).
        hello.unheard = wasUp.current ? null : sentSinceOpened(hello);
        if (wasUp.current) latest.current.onBack();
        else latest.current.onFirst(hello);
        wasUp.current = true;
      },
    );
    setSender(live.send);
    const still = startPresence();
    return () => {
      still();
      setSender(null);
      live.close();
    };
  }, [o.ready]);
  return connecting;
}

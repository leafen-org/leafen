// The live line while the workspace is open: every event handed on, what was
// missed while it was down read again as it comes back, and whether it is
// down after having been up. The reader is present while it stands.
import { useEffect, useRef, useState } from "react";

import { openLive, type LiveEvent } from "./live";
import { setSender } from "./liveBus";
import { startPresence } from "./usePresence";

export function useLiveLine(o: { ready: boolean; onEvent: (event: LiveEvent) => void; onBack: () => void }): boolean {
  const [connecting, setConnecting] = useState(false);
  const wasUp = useRef(false);
  const latest = useRef(o);
  latest.current = o;
  useEffect(() => {
    if (!o.ready) return;
    const live = openLive(
      (event) => latest.current.onEvent(event),
      (up) => {
        setConnecting(!up && wasUp.current);
        if (up && wasUp.current) latest.current.onBack();
        if (up) wasUp.current = true;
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

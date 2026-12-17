// The live line's events handed to whatever listens beside the App's own
// handling (the profile menu's Do Not Disturb, a paused person's banner),
// and the screens' own asks to each other (opening the preferences).
import { useEffect, useRef } from "react";

import type { LiveEvent } from "./live";

const listeners = new Set<(event: LiveEvent) => void>();

/** Hands an event to every listener. */
export function broadcast(event: LiveEvent) {
  for (const listener of listeners) listener(event);
}

/** Listens for good (a store outside any component); answers how to stop. */
export function listen(listener: (event: LiveEvent) => void): () => void {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

// What the open line sends with; nothing while there is none.
let sender: ((event: LiveEvent) => void) | null = null;

/** The open line's way out, for whatever tells the server something. */
export function setSender(send: ((event: LiveEvent) => void) | null) {
  sender = send;
}

/** Sends the server an event, let go when the line is down. */
export function sendLive(event: LiveEvent) {
  sender?.(event);
}

/** Listens while the component is there; the newest listener is called. */
export function useLive(listener: (event: LiveEvent) => void) {
  const latest = useRef(listener);
  latest.current = listener;
  useEffect(() => {
    const call = (event: LiveEvent) => latest.current(event);
    listeners.add(call);
    return () => void listeners.delete(call);
  }, []);
}

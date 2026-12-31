import { useCallback, useEffect, useSyncExternalStore } from "react";

/**
 * Where this tab has suggesting on: a page on the screen of its own (`page`)
 * or in a peek (`peek`). It stays on for as long as the tab's address names
 * the page there, the page drawn or not: one its reader lost the access to
 * goes from the screen, and comes back on its own as it is given back, still
 * suggesting, so what is typed then is suggested as before. Going to another
 * page, closing the peek and loading the page anew turn it off.
 */
export type SuggestingPlace = "page" | "peek";

let on: ReadonlySet<string> = new Set();
// The places the address names now, and those drawn (a peek no address names is one).
let named: ReadonlySet<string> = new Set();
const drawn = new Map<string, number>();
const listeners = new Set<() => void>();

const keyOf = (place: SuggestingPlace, pageId: string) => `${place}:${pageId}`;

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

function keep(next: ReadonlySet<string>) {
  if (next.size === on.size && [...next].every((key) => on.has(key))) return;
  on = next;
  for (const listener of [...listeners]) listener();
}

/** Lets go of what is neither named by the address nor drawn. */
function letGo() {
  keep(new Set([...on].filter((key) => named.has(key) || drawn.has(key))));
}

/** Whether suggesting is on for the page drawn at `place`, and what turns it on or off there. */
export function useSuggestingPlace(place: SuggestingPlace, pageId: string | null) {
  const key = pageId ? keyOf(place, pageId) : null;
  const suggesting = useSyncExternalStore(subscribe, () => key !== null && on.has(key), () => false);
  useEffect(() => {
    if (!key) return undefined;
    drawn.set(key, (drawn.get(key) ?? 0) + 1);
    return () => {
      const left = (drawn.get(key) ?? 1) - 1;
      if (left > 0) drawn.set(key, left);
      else drawn.delete(key);
      letGo();
    };
  }, [key]);
  const change = useCallback((next: boolean) => {
    if (!key) return;
    keep(new Set(next ? [...on, key] : [...on].filter((each) => each !== key)));
  }, [key]);
  return { suggesting, change };
}

/** The pages the tab's address names, as it changes: its own and its peek's. Another person signed in starts with none on. */
export function useSuggestingPlacesNamed(userId: string, pageId: string | null, peekId: string | null) {
  useEffect(() => () => { named = new Set(); keep(new Set()); }, [userId]);
  useEffect(() => {
    named = new Set([...(pageId ? [keyOf("page", pageId)] : []), ...(peekId ? [keyOf("peek", peekId)] : [])]);
    letGo();
  }, [userId, pageId, peekId]);
}

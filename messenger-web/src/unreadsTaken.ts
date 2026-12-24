// What the Unreads page holds: what waited as the page opened, or as the reader
// last asked for the new — nothing comes into it, or goes from it, under their
// eyes. What came since is counted for the button that brings it in.
import { useRef, useState } from "react";

import type { Conversation } from "./Frame";

/** A conversation with something unread, as the sidebar counts it. */
export type Waiting = { id: string; place: Conversation; latest: number; count: number; mentions: number; app: boolean; starred: boolean; code: boolean };
/** One on the page, with how far it had been read as it came there. */
export type Taken = Waiting & { from: string };

export function useTaken(waiting: Waiting[], lastRead: (id: string) => string) {
  const take = () => waiting.map((one): Taken => ({ ...one, from: lastRead(one.id) }));
  const [taken, setTaken] = useState(take);
  // Read here; and how often the page was filled, for its messages to be read anew.
  const [done, setDone] = useState<ReadonlySet<string>>(new Set());
  const [filled, setFilled] = useState(0);
  // Those just marked read here are counted unread until the sidebar has it so.
  const settled = useRef(new Set<string>());
  for (const id of done) if (!waiting.some((one) => one.id === id)) settled.current.add(id);
  const fresh = waiting.reduce((sum, one) => {
    const here = taken.find((other) => other.id === one.id);
    if (!here) return sum + one.count;
    if (done.has(one.id)) return settled.current.has(one.id) ? sum + one.count : sum;
    return sum + Math.max(0, one.count - here.count);
  }, 0);
  return {
    taken,
    done,
    filled,
    fresh,
    read: (id: string) => (settled.current.delete(id), setDone((now) => new Set([...now, id]))),
    /** Unread again, one of them or all. */
    undo: (ids: string[]) => setDone((now) => new Set([...now].filter((id) => !ids.includes(id)))),
    fill: () => (settled.current.clear(), setTaken(take()), setDone(new Set()), setFilled(filled + 1)),
  };
}

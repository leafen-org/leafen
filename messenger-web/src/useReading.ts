// How far the reader has read each conversation, told to the server as they
// see it (seen.ts): only ever on — a late word never takes them back — and
// back on one way alone, marking a message unread, which then stays until
// they open the conversation again.
import { useRef } from "react";

import { act, acted } from "./act";
import { callMethod } from "./api";
import { broadcast } from "./liveBus";
import type { Counts } from "./raw";

type Put = (how: (now: Counts) => Counts) => void;

export function useReading(o: {
  setUnread: Put;
  setMentioned: Put;
  // Keeps where one was read to, or that all were read ("").
  setRead: (channel: string, ts?: string) => void;
}) {
  const marked = useRef(new Map<string, string>());
  const held = useRef(new Set<string>());
  const clear = (channel: string) => {
    const none = (now: Counts) => (now[channel] ? { ...now, [channel]: 0 } : now);
    o.setUnread(none);
    o.setMentioned(none);
  };
  return {
    /** A conversation opened anew: what was marked unread in it is read again. */
    opened: (channel: string) => {
      held.current.delete(channel);
      marked.current.delete(channel);
    },
    /** A message marked unread: the conversation, with so many unread, waits to be opened again; what undoes it. */
    hold: (channel: string, unread: number) => {
      let before = 0;
      held.current.add(channel);
      o.setUnread((now) => ((before = now[channel] ?? 0), { ...now, [channel]: Math.max(1, unread) }));
      return () => {
        held.current.delete(channel);
        o.setUnread((now) => ({ ...now, [channel]: before }));
      };
    },
    /** A conversation's newest message, seen. */
    seen: (channel: string, ts: string) => {
      if (held.current.has(channel)) return;
      clear(channel);
      if (Number(ts) <= Number(marked.current.get(channel) ?? 0)) return;
      marked.current.set(channel, ts);
      o.setRead(channel, ts);
      void callMethod("conversations.mark", { channel, ts, forward: "true" }).then((answer) => {
        // Not told: told again as the next one is seen.
        if (!answer.ok && marked.current.get(channel) === ts) marked.current.delete(channel);
      });
    },
    /** A thread's newest reply, seen. */
    seenThread: (channel: string, thread: string, ts: string) => {
      const key = `${channel}|${thread}`;
      broadcast({ type: "thread_seen", channel, thread_ts: thread, ts });
      if (Number(ts) <= Number(marked.current.get(key) ?? 0)) return;
      marked.current.set(key, ts);
      void callMethod("subscriptions.thread.mark", { channel, thread_ts: thread, ts }).then((answer) => {
        if (!answer.ok && marked.current.get(key) === ts) marked.current.delete(key);
      });
    },
    /** Esc: one conversation read to its newest message (latest). */
    toEnd: (channel: string, latest: string) => {
      held.current.delete(channel);
      clear(channel);
      o.setRead(channel, latest);
      void act("conversations.mark", { channel, ts: latest, forward: "true" });
    },
    /** ⇧Esc: every conversation read to its end, and all that called on the reader; what takes it back. */
    all: () => {
      let before: [Counts, Counts] = [{}, {}];
      o.setUnread((now) => ((before = [now, before[1]]), {}));
      o.setMentioned((now) => ((before = [before[0], now]), {}));
      o.setRead("");
      const went = acted("conversations.markAll");
      return () => {
        o.setUnread(() => before[0]);
        o.setMentioned(() => before[1]);
        void went.then((answer) => answer.ok && act("conversations.markAll", { undo: answer.undo ?? "" }));
      };
    },
  };
}

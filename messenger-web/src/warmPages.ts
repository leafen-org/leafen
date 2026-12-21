// The conversations the reader is likely to open next, read before they are:
// the last messages of each, one after another while nothing else is asked
// of the server and the screen has nothing to do, so that opening one shows
// them at once (keptPages.ts). Few and short: those with something unread
// first, then those written in latest, and one something new comes to; none
// on a connection told to save.
import { useCallback, useEffect, useRef } from "react";

import { callMethod, list, settled } from "./api";
import { hasPage, keepPage } from "./keptPages";
import type { ShownMessage } from "./Message";
import type { Counts, RawChannel, RawMessage } from "./raw";

const CONVERSATIONS = 15;
// About as many as a tall screen shows.
const MESSAGES = "20";

const idle = () =>
  new Promise<void>((done) => {
    if (typeof window.requestIdleCallback === "function") window.requestIdleCallback(() => done(), { timeout: 5_000 });
    else window.setTimeout(done, 500);
  });
const saves = () => Boolean((navigator as { connection?: { saveData?: boolean } }).connection?.saveData);

/** Which those are, the likeliest first. */
export function likely(channels: RawChannel[], unread: Counts): string[] {
  const waits = (one: RawChannel) => Number((unread[one.id] ?? 0) > 0);
  return channels
    .filter((one) => one.latest_ts && !one.is_archived && one.is_open !== false && (one.is_member || one.is_im || one.is_mpim))
    .sort((a, b) => waits(b) - waits(a) || Number(b.latest_ts) - Number(a.latest_ts))
    .slice(0, CONVERSATIONS)
    .map((one) => one.id);
}

export function useWarmPages(o: { ready: boolean; channels: RawChannel[]; unread: Counts; shown: (raw: RawMessage) => ShownMessage; openID: () => string | undefined }) {
  const latest = useRef(o);
  latest.current = o;
  // Those still to read, and whether one is being read: never two at a time.
  const due = useRef<string[]>([]);
  const busy = useRef(false);
  const run = useCallback(async () => {
    if (busy.current || saves()) return;
    busy.current = true;
    for (let id = due.current.shift(); id; id = due.current.shift()) {
      await settled();
      await idle();
      if (hasPage(id) || latest.current.openID() === id) continue;
      const answer = await callMethod("conversations.history", { channel: id, limit: MESSAGES });
      // A server that has no answer now is asked nothing more ahead of time.
      if (!answer.ok && /^(network|http_)/.test(answer.error)) due.current = [];
      const messages = list<RawMessage>(answer, "messages");
      if (messages && !hasPage(id)) keepPage(id, messages.reverse().map(latest.current.shown));
    }
    busy.current = false;
  }, []);
  useEffect(() => {
    if (!o.ready) return;
    due.current = likely(latest.current.channels, latest.current.unread);
    void run();
  }, [o.ready, run]);
  // Something new came to one not read ahead: it may well be opened next.
  const counted = useRef(o.unread);
  useEffect(() => {
    const before = counted.current;
    counted.current = o.unread;
    if (!o.ready) return;
    const came = Object.keys(o.unread).filter((id) => (o.unread[id] ?? 0) > (before[id] ?? 0) && !hasPage(id) && !due.current.includes(id));
    if (came.length === 0) return;
    due.current.unshift(...came.slice(0, CONVERSATIONS));
    void run();
  }, [o.unread, o.ready, run]);
}

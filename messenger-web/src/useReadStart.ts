// Where a conversation opens, as the reader chose (환경설정 › 읽음으로 표시,
// Slack's): where they last read, its new messages under the "새 항목" line,
// the conversation read at once (as it comes); at the newest, read at once;
// or at the newest with what they haven't seen kept unread until the line
// has been on screen.
import { useEffect, useRef, useState } from "react";

import { keptFrom } from "./keptPages";
import { prefNow } from "./myPrefs";
import type { RawChannel } from "./raw";
import { useInFront } from "./seen";
import type { NewFrom } from "./MessageList";
import { HALF } from "./useHistory";

export function useReadStart(o: {
  history: { messages: { ts: string }[]; first: (channel: string) => Promise<unknown | null>; fromRead: (channel: string, read: string) => Promise<string | null> };
  raw: (channel: string) => RawChannel | undefined;
  waiting: (channel: string) => number;
  openID: () => string | undefined;
  setJump: (jump: { ts: string; n: number; top?: boolean }) => void;
  seen: (channel: string, ts: string) => void;
  toEnd: (channel: string, ts: string) => void;
  hold: (channel: string, unread: number) => () => void;
}) {
  // The line: in which conversation, after which message read.
  const [line, setLine] = useState<{ channel: string; after: string; marked?: boolean } | null>(null);
  // Conversations kept unread until their line is seen.
  const held = useRef(new Set<string>());
  // Opened while the messenger isn't before the reader (a tab brought back
  // behind others): read once it is.
  const here = useInFront();
  const behind = useRef<{ channel: string; ts: string } | null>(null);
  useEffect(() => {
    const opened = behind.current;
    if (!here || !opened) return;
    behind.current = null;
    if (o.openID() === opened.channel) o.seen(opened.channel, opened.ts);
  }, [here]);
  const hereNow = useRef(here);
  hereNow.current = here;
  const open = async (channel: string) => {
    const how = prefNow("read_start");
    const raw = o.raw(channel);
    const read = raw?.last_read ?? "";
    const after = o.waiting(channel) > 0 && Number(read) > 0 ? read : "";
    setLine(after ? { channel, after } : null);
    // Kept unread from the press on: what was kept of it shows before the server answers.
    if (how === "newest_keep" && after) held.current.add(channel);
    else held.current.delete(channel);
    behind.current = null;
    const toLine = () => o.setJump({ ts: "new-line", n: Date.now(), top: true });
    // Kept from before, its new messages show under the line at once: there already as the page comes.
    const there = how === "" && Boolean(after) && keptFrom(channel, after, HALF).length > 0;
    if (there) toLine();
    let came: unknown = how === "" && after ? await o.history.fromRead(channel, after) : "";
    if (came && !there) toLine();
    if (!came && came !== null) came = await o.history.first(channel);
    // What didn't come, and what the reader went past, they haven't seen.
    if (came === null || o.openID() !== channel) return;
    const latest = raw?.latest_ts;
    if (how === "newest_keep" && after) return;
    if (latest && hereNow.current) o.seen(channel, latest);
    else if (latest) behind.current = { channel, ts: latest };
  };
  return {
    open,
    /** The read message the open conversation's line comes after, if it has
     * one, and whether the reader put it there, marking a message unread. */
    lineIn: (channel?: string): NewFrom | undefined =>
      channel && line?.channel === channel ? { ...line, onRead: () => (setLine(null), o.toEnd(channel, o.raw(channel)?.latest_ts ?? line.after)) } : undefined,
    /** The conversation one was marked unread in, its line still there. */
    marked: line?.marked ? line.channel : undefined,
    /** A message marked unread: everything after that time waits again, their
     * own messages too, under the line where it is open; what undoes it. */
    mark: (channel: string, after: string) => {
      const here = o.openID() === channel;
      const undo = o.hold(channel, here ? o.history.messages.filter((one) => Number(one.ts) > Number(after)).length : 1);
      if (here) setLine({ channel, after, marked: true });
      return () => (undo(), setLine((now) => (now?.channel === channel && now.marked ? null : now)));
    },
    /** Whether the conversation stays unread for now. */
    holds: (channel: string) => held.current.has(channel),
    /** The line taken away (Esc read the conversation, as Slack's). */
    clearLine: () => setLine(null),
    /** Its line seen: read from now on. */
    lineSeen: (channel: string) => {
      if (!held.current.delete(channel)) return;
      const latest = o.raw(channel)?.latest_ts;
      if (latest) o.seen(channel, latest);
    },
  };
}

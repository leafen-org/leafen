// Where a conversation opens, as the reader chose (환경설정 › 읽음으로 표시,
// Slack's): where they last read, its new messages under the "새 항목" line,
// the conversation read at once (as it comes); at the newest, read at once;
// or at the newest with what they haven't seen kept unread until the line
// has been on screen.
import { useEffect, useRef, useState } from "react";

import { prefNow } from "./myPrefs";
import type { RawChannel } from "./raw";
import { useInFront } from "./seen";

export function useReadStart(o: {
  history: { first: (channel: string) => Promise<unknown | null>; fromRead: (channel: string, read: string) => Promise<string | null> };
  raw: (channel: string) => RawChannel | undefined;
  waiting: (channel: string) => number;
  openID: () => string | undefined;
  setJump: (jump: { ts: string; n: number; top?: boolean }) => void;
  seen: (channel: string, ts: string) => void;
}) {
  // The line: in which conversation, after which message read.
  const [line, setLine] = useState<{ channel: string; after: string } | null>(null);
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
    held.current.delete(channel);
    behind.current = null;
    let came: unknown = how === "" && after ? await o.history.fromRead(channel, after) : "";
    if (came) o.setJump({ ts: "new-line", n: Date.now(), top: true });
    else if (came !== null) came = await o.history.first(channel);
    // What didn't come, and what the reader went past, they haven't seen.
    if (came === null || o.openID() !== channel) return;
    const latest = raw?.latest?.ts;
    if (how === "newest_keep" && after) held.current.add(channel);
    else if (latest && hereNow.current) o.seen(channel, latest);
    else if (latest) behind.current = { channel, ts: latest };
  };
  return {
    open,
    /** The read message the open conversation's line comes after, if it has one. */
    lineIn: (channel?: string) => (channel && line?.channel === channel ? line.after : undefined),
    /** Whether the conversation stays unread for now. */
    holds: (channel: string) => held.current.has(channel),
    /** The line taken away (Esc read the conversation, as Slack's). */
    clearLine: () => setLine(null),
    /** Its line seen: read from now on. */
    lineSeen: (channel: string) => {
      if (!held.current.delete(channel)) return;
      const latest = o.raw(channel)?.latest?.ts;
      if (latest) o.seen(channel, latest);
    },
  };
}

// How many items of the reader's activity wait unread, as the rail's badge and
// the browser tab say it. What calls on them the server counts, and tells of as
// it changes; a channel they hear every post of counts one while it has posts
// they haven't read, which the screen knows by the channel's own unread count —
// so one being read never counts for a moment.
import { useEffect, useRef, useState } from "react";

type Counts = Record<string, number>;
type Told = { type?: string; ok?: boolean; unread_count?: unknown; unread_posts?: unknown };

/** unread, mentioned: each conversation's unread messages, and those that name the reader; hears: whether they hear every post of one. */
export function useUnreadActivity(o: { unread: Counts; mentioned: Counts; hears: (channel: string) => boolean; onCome: () => void }) {
  const [calls, setCalls] = useState(0);
  const [posts, setPosts] = useState<ReadonlySet<string>>(new Set());
  const before = useRef<{ unread: Counts; mentioned: Counts } | null>(null);
  const latest = useRef(o);
  latest.current = o;
  useEffect(() => {
    const was = before.current;
    before.current = { unread: o.unread, mentioned: o.mentioned };
    if (!was || was.unread === o.unread || Object.keys(was.unread).length === 0) return;
    const more = (now: Counts, then: Counts, id: string) => (now[id] ?? 0) > (then[id] ?? 0);
    // One that names the reader is an item of its own.
    const come = Object.keys(o.unread).filter((id) => more(o.unread, was.unread, id) && !more(o.mentioned, was.mentioned, id) && latest.current.hears(id));
    const read = Object.keys(was.unread).filter((id) => was.unread[id] > 0 && !(o.unread[id] > 0));
    if (come.length + read.length === 0) return;
    setPosts((now) => new Set([...now, ...come].filter((id) => !read.includes(id))));
    if (come.length) latest.current.onCome();
  }, [o.unread, o.mentioned]);
  return {
    count: calls + posts.size,
    /** The count as the server says it. */
    told: (answer: Told) => {
      const ids = Array.isArray(answer.unread_posts) ? answer.unread_posts.map(String) : [];
      setPosts(new Set(ids));
      setCalls(Math.max(0, (Number(answer.unread_count) || 0) - ids.length));
    },
  };
}

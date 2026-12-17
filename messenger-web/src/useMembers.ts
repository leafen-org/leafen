// Who is in the open conversation, and what the reader does about being in
// it: the people its header names, a channel looked at from outside, joining
// (for good or until a time), keeping a timed stay, leaving, bringing an
// archived channel back, and the star.
import { useEffect, useState, type Dispatch, type MutableRefObject, type SetStateAction } from "react";

import { callMethod, list } from "./api";
import type { Conversation } from "./Frame";

export function useMembers(o: {
  current: Conversation | null;
  currentRef: MutableRefObject<Conversation | null>;
  setCurrent: Dispatch<SetStateAction<Conversation | null>>;
  /** How many are in the open channel, as it was last read: it is read
   * again as someone comes or goes. */
  counted?: number;
  reload: () => Promise<unknown>;
  /** Left: what Slack shows next, the first of the sidebar's channels. */
  onLeft: () => void;
  failed: (why: string) => void;
}) {
  const { current, currentRef, setCurrent } = o;
  // Who is in the open channel, for its header's "includes …" (a group's
  // people are known already).
  const [ids, setIDs] = useState<string[]>([]);
  // The same of a channel looked at from outside, for its join band.
  const [outsiders, setOutsiders] = useState<string[]>([]);
  useEffect(() => {
    setIDs([]);
    if (current?.kind !== "channel") return;
    const id = current.id;
    // Not read: asked again shortly, never shown as nobody.
    const read = () =>
      void callMethod("conversations.members", { channel: id }).then((answer) => {
        if (currentRef.current?.id !== id) return;
        const found = list<string>(answer, "members");
        if (found) setIDs(found);
        else window.setTimeout(read, 5000);
      });
    read();
  }, [current?.id, current?.kind === "channel" ? current.members : 0]);

  const { counted } = o;
  useEffect(() => {
    if (counted !== undefined) setCurrent((now) => (now?.kind === "channel" && now.members !== counted ? { ...now, members: counted } : now));
  }, [counted]);

  const channel = () => (currentRef.current?.kind === "channel" ? currentRef.current : null);

  return {
    ids,
    outsiders,
    /** A channel opened: the people of one looked at from outside. */
    lookedAt: async (id: string, member: boolean) => {
      setOutsiders([]);
      if (member) return;
      for (let wait = 0; ; wait = Math.min(wait * 2 || 2000, 30_000)) {
        if (wait) await new Promise((done) => window.setTimeout(done, wait));
        if (currentRef.current?.id !== id) return;
        const answer = await callMethod("conversations.members", { channel: id });
        const found = list<string>(answer, "members");
        if (found) return void (currentRef.current?.id === id && setOutsiders(found));
      }
    },
    /** Joining the open channel, for good or until a time (unix seconds). */
    join: async (until?: number) => {
      const open = channel();
      if (!open) return;
      const answer = await callMethod("conversations.join", { channel: open.id, ...(until ? { until: String(until) } : {}) });
      if (!answer.ok) {
        o.failed(answer.error);
        return;
      }
      setCurrent({ ...open, member: true, members: open.members + 1 });
      await o.reload();
    },
    /** A timed stay made a lasting one. */
    keep: async () => {
      const open = channel();
      if (!open) return;
      const answer = await callMethod("conversations.join", { channel: open.id });
      if (answer.ok) void o.reload();
      else o.failed(answer.error);
    },
    leave: async () => {
      const open = currentRef.current;
      if (!open) return;
      const answer = await callMethod("conversations.leave", { channel: open.id });
      if (answer.ok) o.onLeft();
      else o.failed(answer.error);
    },
    unarchive: async () => {
      const open = channel();
      if (!open) return;
      const answer = await callMethod("conversations.unarchive", { channel: open.id });
      if (answer.ok) setCurrent({ ...open, archived: false });
      else o.failed(answer.error);
      void o.reload();
    },
    star: async (add: boolean) => {
      const open = currentRef.current;
      if (!open) return;
      const answer = await callMethod(add ? "stars.add" : "stars.remove", { channel: open.id });
      if (!answer.ok) o.failed(answer.error);
    },
  };
}

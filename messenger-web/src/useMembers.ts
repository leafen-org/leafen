// Who is in the open conversation, and what the reader does about being in
// it: the people its header names, a channel looked at from outside, joining
// (for good or until a time), keeping a timed stay, leaving, bringing an
// archived channel back, and the star.
import { useEffect, useState, type Dispatch, type MutableRefObject, type SetStateAction } from "react";

import { callMethod, list } from "./api";
import { leaveConversation, starConversation } from "./channelDrawn";
import type { Conversation } from "./Frame";
import type { RawChannel } from "./raw";

export function useMembers(o: {
  current: Conversation | null;
  currentRef: MutableRefObject<Conversation | null>;
  setCurrent: Dispatch<SetStateAction<Conversation | null>>;
  /** How many are in the open channel, as it was last read: it is read
   * again as someone comes or goes. */
  counted?: number;
  reload: () => Promise<unknown>;
  /** Left: what Slack shows next, the first of the sidebar's channels. */
  /** Takes the reader on from the channel they leave; to which. */
  onLeft: () => string | undefined;
  /** Draws a channel on the sidebar before it is read; what takes it off again. */
  draw: (channel: RawChannel) => () => void;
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

  // A public channel looked at from outside — opened so, or the reader taken
  // out of it while it is open —: its people, for its join card, read once
  // it is the open one; not read, asked again a while later.
  const outside = current?.kind === "channel" && current.member === false ? current.id : "";
  useEffect(() => {
    setOutsiders([]);
    if (!outside) return;
    void (async () => {
      for (let wait = 0; ; wait = Math.min(wait * 2 || 2000, 30_000)) {
        if (wait) await new Promise((done) => window.setTimeout(done, wait));
        if (currentRef.current?.id !== outside) return;
        const answer = await callMethod("conversations.members", { channel: outside });
        const found = list<string>(answer, "members");
        if (found) return void (currentRef.current?.id === outside && setOutsiders(found));
      }
    })();
  }, [outside]);

  const channel = () => (currentRef.current?.kind === "channel" ? currentRef.current : null);

  return {
    ids,
    outsiders,
    /** Joining the open channel, for good or until a time (unix seconds). */
    join: async (until?: number) => {
      const open = channel();
      if (!open) return;
      // In it at once, its box there and its row on the sidebar; refused, as it was.
      const there = (member: boolean) => setCurrent((now) => (now?.id === open.id && now.kind === "channel" ? { ...now, member, members: open.members + (member ? 1 : 0) } : now));
      there(true);
      const takeOff = o.draw({ id: open.id, name: open.name, is_channel: true, is_member: true, num_members: open.members + 1 } as RawChannel);
      const answer = await callMethod("conversations.join", { channel: open.id, ...(until ? { until: String(until) } : {}) });
      if (!answer.ok) {
        there(false);
        takeOff();
        o.failed(answer.error);
        return;
      }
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
      // On to another at once; refused (said), back in it — unless they went elsewhere meanwhile.
      const to = o.onLeft();
      if (!(await leaveConversation(open.id))) setCurrent((now) => (!now || now.id === to ? open : now));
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
      if (open) await starConversation(open.id, add);
    },
  };
}

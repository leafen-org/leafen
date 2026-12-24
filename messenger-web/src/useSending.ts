// Writing into the open conversation: a message, a reply in its open thread
// and one sent later. Each answers why it wasn't taken, or null. What was
// just sent stands in its list at once (outgoing.ts).
import { useEffect, useMemo, type Dispatch, type MutableRefObject, type SetStateAction } from "react";

import { sayWhy } from "./act";
import { failure, type Contracted } from "./api";
import type { Conversation, Person, ShownMessage } from "./Frame";
import type { useLeftSends } from "./leftSends";
import { newestThere, useOutgoing, whyNotSent, withWaiting } from "./outgoing";
import type { RawMessage, Thread } from "./raw";
import { scheduleAt, type Said, type To } from "./scheduled";
import { onFilesPosted } from "./sendFiles";
import type { useDrafts } from "./useDrafts";
import type { useHistory } from "./useHistory";
import type { useUnsend } from "./Unsend";

export function useSending(o: {
  me: Person | null;
  current: Conversation | null;
  currentRef: MutableRefObject<Conversation | null>;
  thread: Thread | null;
  threadRef: MutableRefObject<Thread | null>;
  setThread: Dispatch<SetStateAction<Thread | null>>;
  history: ReturnType<typeof useHistory>;
  shown: (raw: RawMessage) => ShownMessage;
  unsender: ReturnType<typeof useUnsend>;
  loadScheduled: () => unknown;
  // What an earlier page left on its way, and the drafts, whose words it may be.
  sends: ReturnType<typeof useLeftSends>;
  drafts: ReturnType<typeof useDrafts>;
}) {
  const { current, currentRef, thread, threadRef, history, sends, drafts } = o;
  const outgoing = useOutgoing(o.me);
  const { waiting } = outgoing;
  // The server's message for one sent here, where its conversation and its thread are open.
  const posted = (to: { channel: string; thread?: string; broadcast?: boolean }, answer: Pick<Contracted["chat.postMessage"], "message">) => {
    const message = o.shown(answer.message as RawMessage);
    // The live line counts a reply on its parent, and may have put it here already.
    if (to.thread) o.setThread((now) => (!now || now.parent.ts !== to.thread || now.replies.some((one) => one.ts === message.ts) ? now : { ...now, replies: [...now.replies, message] }));
    // One that reached the server long before its answer stands further up, not at the end.
    const last = Number(newestThere(history.messages)?.ts ?? 0);
    if (currentRef.current?.id === to.channel && (!to.thread || to.broadcast) && !history.behind && Number(message.ts) > last) history.append(message);
  };
  onFilesPosted((to, message) => posted(to, { message: message as never }));
  sends.doing.current = { ready: drafts.known, arrived: posted, giveBack: drafts.takeIn, beside: drafts.beside, gone: drafts.letGoOf };
  useEffect(() => {
    if (drafts.known) void sends.run();
  }, [drafts.known, sends.run]);
  // Read on from further back than the newest, the list ends before what is sent now.
  const messages = useMemo(
    () => (history.behind ? history.messages : withWaiting(history.messages, waiting.filter((one) => one.channel === current?.id && (!one.thread || one.broadcast)))),
    [history.messages, history.behind, waiting, current?.id],
  );
  const shownThread = useMemo(() => {
    const replies = thread && withWaiting(thread.replies, waiting.filter((one) => one.channel === current?.id && one.thread === thread.parent.ts));
    return thread && replies !== thread.replies ? { ...thread, replies: replies ?? [] } : thread;
  }, [thread, waiting, current?.id]);
  return {
    /** The open conversation's messages and its open thread, with what is on its way to them. */
    messages,
    thread: shownThread,
    send: async (text: string, blocks?: string): Promise<string | null> => {
      const open = currentRef.current;
      if (!open) return "channel_not_found";
      // ⌘Z in the empty box unsends this one from the press on.
      const unsendable = o.unsender.sending({ channel: open.id, text, blocks, at: Date.now() });
      const told = await outgoing.send({ channel: open.id }, text, blocks, (answer) => {
        unsendable(answer.ts);
        // Sent from further back than the newest, the newest page comes;
        // another conversation open by now reads it as it opens.
        if (history.behind && currentRef.current?.id === open.id) void history.first(open.id);
        else posted({ channel: open.id }, answer);
      });
      if (!told.ok) unsendable(null);
      return whyNotSent(told);
    },
    /** Sends to a conversation being opened; refused (said), its words are the draft there. */
    sendIn: async (channel: string, text: string, blocks?: string) => {
      const unsendable = o.unsender.sending({ channel, text, blocks, at: Date.now() });
      const told = await outgoing.send({ channel }, text, blocks, (answer) => (unsendable(answer.ts), posted({ channel }, answer)));
      if (!told.ok) unsendable(null);
      const why = whyNotSent(told);
      if (!why) return;
      sayWhy(why);
      await drafts.save(channel, "", text, blocks ?? "", true);
    },
    reply: async (text: string, alsoChannel: boolean, blocks?: string): Promise<string | null> => {
      const open = currentRef.current;
      const parent = threadRef.current?.parent;
      if (!open || !parent) return "channel_not_found";
      const to = { channel: open.id, thread: parent.ts, broadcast: alsoChannel };
      return whyNotSent(await outgoing.send(to, text, blocks, (answer) => posted(to, answer)));
    },
    /** Has a message sent later, in whichever conversation or thread is shown. */
    schedule: async (to: To, said: Said, at: Date): Promise<string | null> => {
      const answer = await scheduleAt(to, said, at);
      void o.loadScheduled();
      return failure(answer);
    },
  };
}

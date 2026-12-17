// Writing into the open conversation: a message, a reply in its open thread
// and one sent later. Each answers why it wasn't taken, or null.
import type { MutableRefObject } from "react";

import { callMethod, failure } from "./api";
import type { Conversation, Person, ShownMessage } from "./Frame";
import type { RawMessage, Thread } from "./raw";
import type { useHistory } from "./useHistory";
import type { useUnsend } from "./Unsend";

export function useSending(o: {
  me: Person | null;
  currentRef: MutableRefObject<Conversation | null>;
  threadRef: MutableRefObject<Thread | null>;
  history: ReturnType<typeof useHistory>;
  shown: (raw: RawMessage) => ShownMessage;
  unsender: ReturnType<typeof useUnsend>;
  loadScheduled: (channel: string) => unknown;
}) {
  const { currentRef, threadRef, history } = o;
  const written = (text: string, blocks?: string) => ({ text, ...(blocks ? { blocks } : {}) });
  return {
    send: async (text: string, blocks?: string): Promise<string | null> => {
      const open = currentRef.current;
      if (!open) return "channel_not_found";
      const answer = await callMethod("chat.postMessage", { channel: open.id, ...written(text, blocks), client_msg_id: crypto.randomUUID() });
      if (!answer.ok) return answer.error;
      o.unsender.sent({ channel: open.id, ts: answer.ts, text, blocks, at: Date.now(), name: o.me?.name ?? "" });
      // Sent from further back than the newest, the newest page comes, as
      // Slack's does.
      if (history.behind) void history.first(open.id);
      else history.append(o.shown(answer.message as RawMessage));
      return null;
    },
    reply: async (text: string, alsoChannel: boolean, blocks?: string): Promise<string | null> => {
      const open = currentRef.current;
      const parent = threadRef.current?.parent;
      if (!open || !parent) return "channel_not_found";
      const answer = await callMethod("chat.postMessage", {
        channel: open.id,
        ...written(text, blocks),
        thread_ts: parent.ts,
        reply_broadcast: alsoChannel ? "true" : "false",
        client_msg_id: crypto.randomUUID(),
      });
      // The reply comes back on the live line, where the thread and its
      // parent's count take it.
      return failure(answer);
    },
    schedule: async (text: string, at: Date, blocks?: string): Promise<string | null> => {
      const open = currentRef.current;
      if (!open) return "channel_not_found";
      const answer = await callMethod("chat.scheduleMessage", {
        channel: open.id,
        ...written(text, blocks),
        post_at: String(Math.floor(at.getTime() / 1000)),
      });
      void o.loadScheduled(open.id);
      return failure(answer);
    },
  };
}

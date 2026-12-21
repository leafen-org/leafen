// One message changed wherever it shows — the open conversation's list and
// its open thread —, taken away, or put back where it stood (a reply in the
// conversation as one also sent there, out of it as one not).
import { useCallback, type Dispatch, type SetStateAction } from "react";

import type { ShownMessage } from "./Message";
import type { Change } from "./messageActions";
import type { Thread } from "./raw";

// A list with a message back in it by its time, in place of its mark where one stands.
export const backIn = (list: ShownMessage[], message: ShownMessage): ShownMessage[] =>
  [...list.filter((one) => one.ts !== message.ts), message].sort((a, b) => Number(a.ts) - Number(b.ts));

export function useMessageChange(setMessages: Dispatch<SetStateAction<ShownMessage[]>>, setThread: Dispatch<SetStateAction<Thread | null>>) {
  const change = useCallback<Change>((ts, how) => {
    const apply = (list: ShownMessage[]) =>
      list.flatMap((message) => {
        if (message.ts !== ts) return [message];
        const next = how(message);
        return next ? [next] : [];
      });
    setMessages(apply);
    setThread((open) => {
      if (!open) return open;
      const parent = open.parent.ts === ts ? how(open.parent) : open.parent;
      if (!parent) return null;
      return { ...open, parent, replies: apply(open.replies) };
    });
  }, []);
  const putBack = useCallback((message: ShownMessage) => {
    const reply = Boolean(message.thread) && message.thread !== message.ts;
    // A reply stands in the conversation only as one also sent there.
    if (!reply || message.subtype === "thread_broadcast") setMessages((now) => backIn(now, message));
    else setMessages((now) => (now.some((one) => one.ts === message.ts) ? now.filter((one) => one.ts !== message.ts) : now));
    setThread((now) => {
      if (!now) return now;
      if (reply && now.parent.ts === message.thread) return { ...now, replies: backIn(now.replies, message) };
      return now.parent.ts === message.ts ? { ...now, parent: message } : now;
    });
  }, []);
  return { change, putBack };
}

// Opening a message's thread beside its conversation: the pane opens at once
// with the message as the list has it, and its replies come into it as they
// are read, page by page. One whose first message isn't in the list (a link
// to a reply, a thread of before) opens once it is read.
import { useCallback, useRef, type Dispatch, type MutableRefObject, type SetStateAction } from "react";

import type { Conversation, ShownMessage } from "./Frame";
import type { RawMessage, Thread } from "./raw";
import { readThread } from "./useHistory";

export function useThreadOpen(o: {
  currentRef: MutableRefObject<Conversation | null>;
  threadRef: MutableRefObject<Thread | null>;
  setThread: Dispatch<SetStateAction<Thread | null>>;
  shown: (raw: RawMessage) => ShownMessage;
  /** A message of the open conversation's list. */
  inList: (ts: string) => ShownMessage | undefined;
  /** The pane opened: what stood in its place gives way. */
  opened: () => void;
  failed: (why: string) => void;
}) {
  const latest = useRef(o);
  latest.current = o;
  return useCallback(async (ts: string) => {
    const { currentRef, threadRef, setThread, shown, inList, opened, failed } = latest.current;
    const open = currentRef.current;
    if (!open) return;
    const parent = inList(ts);
    const standing = threadRef.current?.parent.ts === ts;
    if (parent && !standing) {
      setThread({ parent, replies: [], reading: true });
      opened();
    }
    const here = Boolean(parent) || standing;
    // What was read so far; replies the live line brought since stay after it.
    // A pane closed meanwhile, or another thread opened in it, stays so.
    const put = (read: Thread) =>
      setThread((now) => {
        if (now?.parent.ts !== ts) return here ? now : read;
        const last = Number(read.replies.at(-1)?.ts ?? 0);
        return { ...read, replies: [...read.replies, ...now.replies.filter((one) => Number(one.ts) > last)] };
      });
    const read = await readThread(open.id, ts, shown, here ? put : undefined);
    if (currentRef.current?.id !== open.id) return;
    if (read.thread) {
      put(read.thread);
      if (!here) opened();
    } else if (read.why) {
      // Not read at all: said in the pane, where reading it again is offered.
      if (here) setThread((now) => (now?.parent.ts === ts ? { ...now, reading: undefined, stopped: read.why } : now));
      else failed(read.why);
    } else if (here) setThread((now) => (now?.parent.ts === ts ? null : now));
  }, []);
}

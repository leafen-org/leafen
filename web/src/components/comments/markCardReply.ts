import { type RefObject, useEffect, useLayoutEffect, useRef } from "react";
import { keyCameLast } from "@/lib/lastPress";
import type { NativeComment } from "@/lib/commentService";
import { isReactionThread } from "./commentModel";
import { focusReplyBox, REPLY_BOX_FRAMES } from "./replyRowCaret";

/**
 * A block's card opened by the block's 💬 mark (`asked`) with one discussion
 * in it: its reply field takes the caret once the card is drawn at its place
 * (`placed`), and what is typed from the press until then goes in there. With
 * several, or for one who may only read, the mark keeps the focus.
 *
 * The one it gave the caret to closes with the focus on nothing where a press
 * opened it, and back on the mark where the keys did: `leaves` says so as the
 * card goes.
 */
export function useMarkCardReply({ asked, placed, loading, threads, panel }: {
  asked: boolean; placed: boolean; loading: boolean; threads: readonly NativeComment[]; panel: RefObject<HTMLElement | null>;
}) {
  const one = threads.length === 1 && !isReactionThread(threads[0]);
  const box = useRef<HTMLElement | null>(null);
  const callOff = useRef<(() => void) | null>(null);
  const leaves = useRef(false);
  useLayoutEffect(() => { box.current = placed && !loading && one ? panel.current : null; });
  useEffect(() => {
    if (!asked) return undefined;
    const pressed = !keyCameLast();
    callOff.current = focusReplyBox(() => {
      if (box.current && pressed) leaves.current = true;
      return box.current;
    }, { frames: REPLY_BOX_FRAMES });
    return () => { callOff.current?.(); callOff.current = null; };
  }, [asked]);
  // Read, and not the one: what was typed goes on where it was.
  const several = asked && !loading && !one;
  useEffect(() => { if (several) callOff.current?.(); }, [several]);
  return leaves;
}

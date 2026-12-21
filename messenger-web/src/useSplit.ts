// A list over the whole width — the activity's, a search's results — and
// what one of it leads to beside it, as Slack's: nothing beside it until one
// is pressed; then its conversation, its thread or someone's profile in the
// right half, the list staying, until its ✕ (⌘., Esc) closes that half.
import { useEffect, useRef, useState, type ReactNode } from "react";

import { keep, useKept } from "./kept";

const WIDTH = "split-width";

export type Split = ReturnType<typeof useSplit>;

/** opened: the conversation open now. Gone on to another, that one shows beside
 * the list; the first one settled on as the messenger opens does not. */
export function useSplit(opened: string | undefined) {
  const [on, setOn] = useState(false);
  // A thread beside the list: one the list led to ("list"), or opened in the
  // conversation beside it ("conversation"), which ← goes back to.
  const [thread, setThread] = useState<"" | "list" | "conversation">("");
  const keeping = useRef(false);
  const before = useRef(opened);
  useEffect(() => {
    if (before.current && opened && before.current !== opened) setOn(true);
    before.current = opened;
  }, [opened]);
  return {
    on,
    thread,
    /** Runs what opens something from the list, which stays meanwhile. */
    beside: (run: () => void) => {
      keeping.current = true;
      setOn(true);
      setThread("");
      try {
        run();
      } finally {
        keeping.current = false;
      }
    },
    /** Whether what is opened now is opened from the list. */
    keeping: () => keeping.current,
    show: () => setOn(true),
    hide: () => (setOn(false), setThread("")),
    threadFrom: setThread,
    /** What the frame draws of it: the list's head over both halves, whether
     * the list stands alone (no pane beside it either), and closing what is
     * beside it, whatever it is, or going back from a thread to its conversation. */
    frame: (head: ReactNode, pane: boolean, closeThread: () => void, close: () => void) => ({
      head,
      alone: !on && !pane,
      thread,
      onClose: () => (closeThread(), close()),
      onBack: () => (closeThread(), setThread("")),
    }),
  };
}

/** How wide the list is beside what it opened: half, or as it was dragged. */
export function useSplitWidth(): [number, (width: number) => void] {
  const kept = Number(useKept(WIDTH)) || 0;
  return [kept, (width) => keep(WIDTH, String(width))];
}

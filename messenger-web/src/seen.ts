// What the reader has seen: a conversation's (or a thread's) newest message
// counts as read only while it is really before them — the messenger's tab
// in front, its list drawn and at its end. A tab left behind, a page over
// the conversation or an older message being read leaves what comes unread,
// counted and notified, until the reader is back at the end.
import { useEffect, useRef, useState } from "react";

function inFront() {
  return document.visibilityState === "visible" && document.hasFocus();
}

/** Whether the messenger is in front of the reader. */
export function useInFront(): boolean {
  const [here, setHere] = useState(inFront);
  useEffect(() => {
    const look = () => setHere(inFront());
    window.addEventListener("focus", look);
    window.addEventListener("blur", look);
    document.addEventListener("visibilitychange", look);
    return () => {
      window.removeEventListener("focus", look);
      window.removeEventListener("blur", look);
      document.removeEventListener("visibilitychange", look);
    };
  }, []);
  return here;
}

// Whether the open conversation's end is being watched now, for what comes
// on the live line before the list has drawn it.
let watched = false;

export function isWatched(): boolean {
  return watched && inFront();
}

/**
 * Says a list's newest message (its ts) is seen while the list is in front
 * and at its end. Answers what to call when the list is scrolled.
 * watch: this is the open conversation's own list (isWatched).
 */
export function useSeen(newest: string | undefined, atEnd: () => boolean, onSeen: ((ts: string) => void) | undefined, watch = false) {
  const here = useInFront();
  const latest = useRef({ newest, atEnd, onSeen, here });
  latest.current = { newest, atEnd, onSeen, here };
  const look = () => {
    const now = latest.current;
    const end = now.atEnd();
    if (watch) watched = end;
    if (now.here && end && now.newest) now.onSeen?.(now.newest);
  };
  useEffect(look, [newest, here]);
  useEffect(
    () => () => {
      if (watch) watched = false;
    },
    [],
  );
  return look;
}

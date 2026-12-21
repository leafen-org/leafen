// The place beside a file opened large (ViewerFrame.tsx) where its message's
// thread stands while it is asked for there: the pane itself is the one
// beside the conversation (ThreadPane.tsx), drawn in this place instead, so
// a reply is the same one written anywhere.
import { useSyncExternalStore } from "react";

let place: HTMLElement | null = null;
const listeners = new Set<() => void>();

export function setViewerSide(next: HTMLElement | null) {
  if (place === next) return;
  place = next;
  listeners.forEach((listener) => listener());
}

/** Where the thread is drawn now, null for beside its conversation. */
export function useViewerSide(): HTMLElement | null {
  return useSyncExternalStore(
    (heard) => (listeners.add(heard), () => void listeners.delete(heard)),
    () => place,
  );
}

import { useSyncExternalStore } from "react";
import { motionSafeScrollBehavior } from "@/lib/motion";

/**
 * A page's own thread pressed in "모든 토론" shows its place: under the page's title the thread opens its
 * replies and its reply row, the caret left where it was, and the page goes
 * back to its top (300px down, it went to 0). Pressing another opens that one
 * too, the first staying open, and closing the panel leaves them open — as a
 * thread's "↩" leaves its reply row (CommentCard). A thread nobody pressed
 * is not opened.
 *
 * One reopened away from the title ("모든 토론", a view of its own) comes
 * back under the title opened the same way, the page left where it is: it was
 * not drawn there while resolved, so that ask waits for it to be drawn.
 */
const asks = new Map<string, number>();
// How many of a thread's asks the thread under the title has followed.
const followed = new Map<string, number>();
const listeners = new Set<() => void>();

function ask(threadId: string) {
  asks.set(threadId, (asks.get(threadId) ?? 0) + 1);
  listeners.forEach((listener) => listener());
}

export function revealTitleThread(threadId: string) {
  const thread = document.querySelector<HTMLElement>(
    `[data-comments-mode="page-inline"] [data-comment-thread="${CSS.escape(threadId)}"]`);
  // A resolved one pressed is not under the title: nothing waits to open it.
  if (!thread) return;
  ask(threadId);
  thread.closest<HTMLElement>("[data-page-scroll]")?.scrollTo({ top: 0, behavior: motionSafeScrollBehavior() });
}

/** A page's own thread reopened: under the title it shows its replies and its reply row once drawn there. */
export function reopenTitleThread(threadId: string) {
  ask(threadId);
}

/**
 * A block's or a value's thread, its words pressed in the page while "모든
 * 토론" is docked beside it: there it opens its replies and its reply row, the
 * caret left in the words (useDockedDiscussions).
 */
export function revealListedThread(threadId: string) {
  ask(threadId);
}

/**
 * How many times a thread has been asked to show itself where it follows them (`follows`): a page's own
 * under the page's title, another's in "모든 토론". None counted elsewhere.
 */
export function useThreadAsks(threadId: string, follows: boolean) {
  return useSyncExternalStore((listener) => {
    listeners.add(listener);
    return () => listeners.delete(listener);
  }, () => follows ? asks.get(threadId) ?? 0 : 0, () => 0);
}

/**
 * Whether the thread has an ask it has not followed — as it
 * is drawn, or as one comes — and it follows them now. Drawn again later,
 * the page opened again, it follows none it followed before.
 */
export function followThreadAsks(threadId: string, count: number) {
  if (count <= (followed.get(threadId) ?? 0)) return false;
  followed.set(threadId, count);
  return true;
}

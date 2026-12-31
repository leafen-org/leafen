import { useSyncExternalStore } from "react";

/** The block whose discussion card is open, and whether it writes a new comment. */
export type OpenCommentCard = { blockId: string; composing: boolean };

let open: OpenCommentCard | null = null;
const listeners = new Set<() => void>();

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

/** A block's card says it opened; the card closing clears only itself. */
export function showOpenCommentCard(card: OpenCommentCard) {
  open = card;
  listeners.forEach((listener) => listener());
  return () => {
    if (open !== card) return;
    open = null;
    listeners.forEach((listener) => listener());
  };
}

const kept = new Map<string, { takeUp(): void }>();

/** Says a new comment is kept on a block, its card closed; its mark takes it up. Gives what lets it go. */
export function showKeptNewComment(blockId: string, takeUp: () => void) {
  const mine = { takeUp };
  kept.set(blockId, mine);
  listeners.forEach((listener) => listener());
  return () => {
    if (kept.get(blockId) !== mine) return;
    kept.delete(blockId);
    listeners.forEach((listener) => listener());
  };
}

/** The new comment kept on this block, for the block's mark. */
export function useKeptNewCommentMark(blockId: string) {
  return useSyncExternalStore(subscribe, () => kept.get(blockId) ?? null, () => null);
}

/** The open card when it belongs to this block, for the block's mark. */
export function useOpenCommentCard(blockId: string) {
  return useSyncExternalStore(subscribe, () => (open?.blockId === blockId ? open : null), () => null);
}

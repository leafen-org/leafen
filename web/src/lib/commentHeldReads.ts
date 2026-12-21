import { afterPageHold, isPageBusyRefusal } from "./pageBusy";

// A page's comments a hold refused are read again after this, or once the hold
// the page shows is over (afterPageHold); refused again, after twice as long, up
// to the most: a move of a few lines holds a page under a second.
const READ_AGAIN_MS = 500;
const READ_AGAIN_MAX_MS = 4_000;

type Waiting = { times: number; at: number; stop: () => void };
// By comment service, each page whose comments wait for a hold to end.
const waiting = new WeakMap<object, Map<string, Waiting>>();

/**
 * Whether a read of a page's comments was refused because an operation holds
 * the page for a while (lib/pageBusy.ts): its blocks being moved — the
 * person's own move, its ⌘Z and its ⌘⇧Z too — its copy, a wiki's change.
 * That is no failure to say: what shows of the comments stays, the page says
 * a hold not the person's own once it has lasted (usePageBodyEditing), and
 * `again` reads them once more when it is over. Said as a
 * failure, the room telling of the comments a move took along had each read
 * show the hold's words as an error at once, though the move was only the
 * person's own and over a moment later ("/페이지 위치:" or
 * ⌘⇧P, then ⌘Z, "이 페이지의 블록을 옮기는 중이라…" as an error in over a
 * third of the tries, NAS, CPU ×2).
 */
export function heldCommentRead(service: object, pageId: string, error: unknown, again: () => void): boolean {
  if (!isPageBusyRefusal(error)) return false;
  let pages = waiting.get(service);
  if (!pages) waiting.set(service, pages = new Map());
  const before = pages.get(pageId);
  before?.stop();
  // Refused again while the hold lasts, it waits longer; a later hold begins anew.
  const times = before && Date.now() - before.at < READ_AGAIN_MAX_MS * 2 ? before.times + 1 : 1;
  const stop = afterPageHold([pageId], Math.min(READ_AGAIN_MAX_MS, READ_AGAIN_MS * 2 ** (times - 1)), again);
  pages.set(pageId, { times, at: Date.now(), stop });
  return true;
}

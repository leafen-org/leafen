import { useSyncExternalStore } from "react";
import { errorField } from "./errorField";
import { followAcrossTabs } from "./followAcrossTabs";

// A page an operation holds for a while — copied, its blocks moved, turned
// into a wiki, deleted for good — takes no edits until it is done. The page
// on screen says which, rather than that the person may no longer edit, and
// offers no edit request (2026-10-16).
let busy: { pageId: string; reason: string } | null = null;
const listeners = new Set<() => void>();
const follow = (listener: () => void) => {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
};

// Pages an operation of the person's from this tab holds while it runs — a
// move or copy of blocks (lib/blockMoveService.ts) — by how many; and pages
// whose hold, heard while one ran, is that operation's own till the page
// shows no hold. The person's own hold is not said (usePageBodyEditing), as
// a move of a line needs no word: said, a line sent to another page and
// taken back with ⌘Z at once, or then ⌘⇧Z, said "이 페이지의 블록을 옮기는
// 중이라…" a second on, its move over by then (NAS, CPU ×2, in 7 of 24 tries).
const ownOperations = new Map<string, number>();
const ownHolds = new Set<string>();

/**
 * An operation of the person's from this tab holds these pages till the
 * returned call, which a page shown held here then asks after at once
 * (followPageHold): it knew its hold was over only at its next look, up to
 * three seconds on, its marks staying till then.
 */
export function holdingHere(pageIds: Iterable<string>): () => void {
  const ids = [...new Set(pageIds)].filter(Boolean);
  for (const id of ids) ownOperations.set(id, (ownOperations.get(id) ?? 0) + 1);
  let holding = true;
  return () => {
    if (!holding) return;
    holding = false;
    for (const id of ids) {
      const left = (ownOperations.get(id) ?? 1) - 1;
      if (left > 0) ownOperations.set(id, left);
      else { ownOperations.delete(id); void holdLooks.get(id)?.(); }
    }
  };
}

// How often a page an operation holds asks whether it is done: soon at first, as most holds last a moment, then
// every second — a copy's top fills in as soon as its own body is made — or every minute for a workspace moved to
// another server, which takes edits again only if the move failed, and for a move stuck on its way back, for hours. Asked every three seconds from the start, a hold
// over within the first second was known over only at the next look, its notice said after it and the page's marks
// staying till then (2026-11-30, NAS condition: a hold over at 2.36 s, said at 2.99 s, looked at again at 5.11 s).
const HOLD_FIRST_LOOK_MS = 500;
const HOLD_LOOK_MS = 1_000;
const WORKSPACE_MOVED_LOOK_MS = 60_000;
// A hold is said once it has lasted this long, and only if a look then finds it held still.
export const HOLD_SAID_AFTER_MS = 1_000;

// For each page shown held, a look at once whether it is held still (followPageHold): its hold, or null.
const holdLooks = new Map<string, () => Promise<string | null>>();
// And what waits for that hold to be over (afterPageHold), by page.
const holdWaits = new Map<string, Set<() => void>>();
const holdWaitsOver = (pageId: string) => {
  const waits = [...holdWaits.get(pageId) ?? []];
  holdWaits.delete(pageId);
  for (const over of waits) over();
};

/**
 * Runs `again` — what a hold of one of `pageIds` refused — once, `wait` ms on
 * at the soonest: a page shown here as held still then is asked after already
 * (followPageHold), so it waits for that to hear the hold over, or for the
 * page to be shown no more, and asks nothing meanwhile. Asked again by the
 * clock alone, a page held for a minute had its comments refused every four
 * seconds and its visit five times, each a failed request in the console.
 * Returns what calls it off.
 */
export function afterPageHold(pageIds: readonly string[], wait: number, again: () => void): () => void {
  let stopWaiting = () => {};
  const look = () => {
    const held = pageIds.find((id) => holdLooks.has(id));
    if (held === undefined) return again();
    const waits = holdWaits.get(held) ?? new Set();
    holdWaits.set(held, waits.add(look));
    stopWaiting = () => { waits.delete(look); };
  };
  const timer = setTimeout(look, wait);
  return () => {
    clearTimeout(timer);
    stopWaiting();
  };
}

/**
 * Follows a page's hold for the reason it is held by (followAcrossTabs, one
 * of the person's tabs asking for all, `read` asking the server and telling
 * the tabs, `heard` hearing each answer), till the returned stop: half a
 * second, then a second between looks (WORKSPACE_MOVED_LOOK_MS for a
 * workspace moved away or a move stuck on its way back); a hold of a kind not told is looked at at once. The
 * page asks at once as this tab's own operation holding it ends
 * (holdingHere), and before it says the hold (sayWhenHeldLong).
 */
export function followPageHold(pageId: string, reason: string, topic: string, read: () => Promise<unknown>,
  heard: (value: unknown, here: boolean) => void): () => void {
  const every = reason === "workspaceMoved" || reason === "workspaceSending" || heldBackReason(reason) ? WORKSPACE_MOVED_LOOK_MS : HOLD_LOOK_MS;
  let wait = Math.min(every, HOLD_FIRST_LOOK_MS), live = true, held: string | null = reason;
  let stopFollowing = () => {};
  const follow = (now: boolean) => {
    stopFollowing();
    stopFollowing = followAcrossTabs(topic, wait, read, hear, { now });
  };
  // Held still, the looks that follow come a while apart, up to the reason's own wait.
  const hear = (value: unknown, here: boolean) => {
    held = (value as { busy?: string | null } | null)?.busy || null;
    heard(value, here);
    if (!live || !held || wait >= every) return;
    wait = Math.min(every, wait * 2);
    queueMicrotask(() => { if (live) follow(false); });
  };
  const look = () => read().then(() => held, () => held);
  holdLooks.set(pageId, look);
  follow(reason === "other");
  return () => {
    live = false;
    stopFollowing();
    if (holdLooks.get(pageId) === look) holdLooks.delete(pageId);
    // Over, or the page shown no more — unless it goes on being followed, held for another reason.
    setTimeout(() => { if (!holdLooks.has(pageId)) holdWaitsOver(pageId); });
  };
}

/**
 * Says a page's hold (`say`) once it has lasted a second, if a look then finds
 * it held still (followPageHold): a hold over within it, told only at a later
 * look, was said after it was over. Answers the timer, cleared as the hold is.
 */
export function sayWhenHeldLong(pageId: string, say: () => void): number {
  return window.setTimeout(() => {
    const look = holdLooks.get(pageId);
    if (!look) say();
    else void look().then((still) => { if (still && busy?.pageId === pageId) say(); });
  }, HOLD_SAID_AFTER_MS);
}

/** Whether the page's hold is the person's own: heard while an operation of theirs from this tab held it (holdingHere). */
export function pageHeldByOwnOperation(pageId: string): boolean {
  return ownHolds.has(pageId);
}

/** Says the page is held by an operation (a reason), or no longer (null). */
export function setPageBusy(pageId: string, reason: string | null) {
  if (!reason) ownHolds.delete(pageId);
  else if (ownOperations.has(pageId)) ownHolds.add(pageId);
  const next = reason ? { pageId, reason } : busy?.pageId === pageId ? null : busy;
  if (next?.pageId === busy?.pageId && next?.reason === busy?.reason) return;
  busy = next;
  for (const listener of listeners) listener();
}

/** The operation holding the page, if any. */
export function usePageBusy(pageId: string | null | undefined): string | null {
  return useSyncExternalStore(follow, () => (pageId && busy?.pageId === pageId ? busy.reason : null), () => null);
}

/** Whether the page shows closed to edits by an operation now, and each time that changes till the returned stop, as usePageBusy says it. */
export function followPageHeld(pageId: string, heard: (held: boolean) => void): { held: () => boolean; stop: () => void } {
  const held = () => busy?.pageId === pageId && busy.reason !== pageBusyDatabaseMovingBack;
  let was = held();
  const stop = follow(() => { if (held() !== was) heard(was = held()); });
  return { held, stop };
}

/**
 * A body copy's own databases being copied into the page, after the rest of
 * it (lib/pageDatabaseCopies.ts): its body shows as being filled until then.
 */
export const pageBusyCopyingDatabases = "copyingDatabases";

/**
 * Whether a request was refused because an operation holds its page for a
 * while (the server's 423, page_busy.go): what it asked goes again once the
 * operation is done, rather than as for a page not found. The one rule that
 * parts a 423 by its code: any other is a page's or a database's lock's
 * refusal (lock_refusal.go), which stands until someone unlocks it, so what
 * it refused is told and goes no more.
 */
export function isPageBusyRefusal(error: unknown): boolean {
  const code = errorField(error, "code");
  return errorField(error, "status") === 423 && (code === "LEAFEN_PAGE_BUSY" || code === "LEAFEN_WORKSPACE_MOVING");
}

/** How soon a page held for a while is read again to open, or to open to edits. */
export const HELD_READ_AGAIN_MS = 1_000;

// A read of a page open here refused while an operation holds it — one
// following its changes, one reading it again — holds the page as its own
// read's refusal does (useLocalFirstContentGraph): it asks whether the
// operation is done and is read again once then. Each such read asked again
// as the page's room told of the operation's changes, every refusal an
// error nobody caught (2026-11-14: a page button adding 203 blocks drew more
// than ten refused reads in half a second, each an error in the console).
const holdsHeard = new Set<(pageId: string) => void>();

/** Hears the pages a read was refused for while an operation holds them; returns what stops it. */
export function hearPageHeld(listener: (pageId: string) => void): () => void {
  holdsHeard.add(listener);
  return () => { holdsHeard.delete(listener); };
}

/** A read of a page refused while an operation holds it: the page is told it is held, and the read comes to nothing (null); any other refusal stays one. */
export function heldRead(pageId: string, error: unknown): null {
  if (!isPageBusyRefusal(error)) throw error;
  for (const listener of holdsHeard) listener(pageId);
  return null;
}

/**
 * A read whose refusal for a hold is kept: a read the page's writes settle
 * first (readSettled) turns that refusal into nothing (heldRead), and a page
 * opening read so would say it couldn't open, its server unknown, rather than
 * wait for the hold as it opens (2026-11-23: a page whose blocks were being
 * moved said "열지 못했습니다. 연결이 돌아오면 엽니다." beside a red "원인을
 * 확인할 수 없습니다"); a page already shown, read again so, said the same red
 * line with its reference beside the hold's own notice, logged as an error
 * (a line moved to another page by ⌘⇧P, then ⌘Z and ⌘⇧Z at
 * once), its hold no new one to follow to its end. Kept, the page waits the
 * hold out (useLocalFirstContentGraph): one opening as it opens, one read
 * again as it is — its text as writable as it was; its writing taken away
 * while the hold lasted, the title, read-only as the caret came back to it,
 * lost the letter typed and the caret (2026-11-23: a line sent to another
 * page with "/페이지 위치:", then ⌘Z and a letter at once). `kept()` is the
 * refusal met, or null.
 */
export function keepingHeldRefusal<Value>(read: () => Promise<Value>): { read: () => Promise<Value>; kept: () => unknown } {
  let refused: unknown = null;
  return {
    read: () => read().catch((error: unknown) => {
      if (isPageBusyRefusal(error)) refused = error;
      throw error;
    }),
    kept: () => refused,
  };
}

// A move that failed and is stuck being taken back holds its pages for as long
// as it is, open to read and closed to changes (the server's
// undo_hold_reading.go): the page says so in a band while it lasts
// (components/page/PageHeldBackBand.tsx), where any other hold, over in a
// moment, is said once.
// "databaseMovingBack" is a page whose own blocks are all back and only one of
// whose databases is not: it is edited as ever, that database alone read only
// (lib/heldDatabases.ts), and nothing takes the page whole meanwhile.
const HELD_BACK = ["movingBack", "workspaceMovingBack", "databaseMovingBack"] as const;
/** The hold of a page that takes edits, all but of the database being moved back. */
export const pageBusyDatabaseMovingBack = "databaseMovingBack";

/** The reason, where it is a move stuck on its way back; null for any other hold, or none. */
export function heldBackReason(reason: string | null | undefined): (typeof HELD_BACK)[number] | null {
  return HELD_BACK.find((each) => each === reason) ?? null;
}

/**
 * The move stuck on its way back that refused a request, or null for any other
 * failure. Such a hold lasts till a later try works, or an update or an
 * administrator ends it, so what it refused is told, as a lock's is, and
 * doesn't wait for it (nativePageMutationFailure.ts).
 */
export function heldBackRefusal(error: unknown): (typeof HELD_BACK)[number] | null {
  const cause = isPageBusyRefusal(error) ? errorField(error, "causeKey") : null;
  return typeof cause === "string" ? heldBackReason(cause) : null;
}

/**
 * Whether a change was refused because its workspace moved to another server
 * (the server's workspace_moved_answer.go), a page's or the workspace's own.
 * It takes none here again unless its owner uses it here after all, so what it
 * refused is told, with what was written to copy, and doesn't wait: waiting,
 * it held every later change of this device's, in any workspace, behind it.
 */
export function movedAwayRefusal(error: unknown): boolean {
  return errorField(error, "status") === 423 && (errorField(error, "code") === "LEAFEN_WORKSPACE_MOVED"
    || isPageBusyRefusal(error) && errorField(error, "causeKey") === "workspaceMoved");
}

/** The page's notice for a reason. */
export function pageBusyNoticeKey(reason: string): string {
  if (reason === pageBusyCopyingDatabases) return "syncStatusBadge:pageBusy.copying";
  return ["copying", "moving", "replacing", "importing", "adding", "wiki", "deleting", "workspaceMoved", "workspaceSending", "workspaceMoving", ...HELD_BACK].includes(reason) ? `syncStatusBadge:pageBusy.${reason}` : "syncStatusBadge:pageBusy.other";
}

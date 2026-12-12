// Unlocking a locked page "for me" lasts as long as the tab that did it
// (kept while going to another page and back, gone after a reload or in
// another tab), so a lock comes back on its own. The server keeps one unlock per
// person, with when it was made (page_unlock_for_me.go); the tabs that
// unlocked a page say so here, so a tab opening a page no tab of its person
// holds open locks it for them again, and one made elsewhere since the tab
// showed the page — in another tab, another session or by an agent — stands
// for them, out of this tab.

// Each page this tab unlocked for its person, with when the server made that unlock (0 until it says).
const unlockedHere = new Map<string, number>();
// The unlock this tab last let go of each page, by when it was made: locking it again ends that one alone.
const letGoHere = new Map<string, number>();
// The person's unlock of each page as this tab first read the page locked:
// when it was made (1 when the read doesn't say), 0 for none — or once this
// tab made, let go or ended one, any later being made elsewhere.
const foundFirst = new Map<string, number>();
const CHANNEL = "leafen-page-unlocks";
const ANSWER_WITHIN_MS = 150;

type Message = { kind: "ask"; pageId: string; question: string } | { kind: "held"; question: string };

/** A read of a page's lock for the person: whether locked, whether unlocked for them and when that unlock was made. */
export type PersonalUnlockRead = { locked: boolean; unlockedForMe: boolean; unlockedAt?: number };

let channel: BroadcastChannel | null = null;
function openChannel() {
  if (channel || typeof BroadcastChannel === "undefined") return channel;
  channel = new BroadcastChannel(CHANNEL);
  channel.addEventListener("message", (event: MessageEvent<Message>) => {
    const message = event.data;
    if (message?.kind === "ask" && unlockedHere.has(message.pageId)) channel?.postMessage({ kind: "held", question: message.question } satisfies Message);
  });
  return channel;
}

/** Whether this tab unlocked the page for its person. */
export function unlockedInThisTab(pageId: string) {
  return unlockedHere.has(pageId);
}

/** When the server made this tab's own unlock of the page, once it said. */
export function ownUnlockTime(pageId: string): number | undefined {
  return unlockedHere.get(pageId) || undefined;
}

/**
 * Whether a page's lock stops the person's changes in this tab: it is locked
 * and this tab did not unlock it for them. A move reads its pages' locks so,
 * as the server reads them for the mover (pageLockedFor).
 */
export function lockedForMeHere(page: { id: string; isLocked?: boolean } | undefined) {
  return Boolean(page?.isLocked) && !unlockedHere.has(page?.id ?? "");
}

/** Notes this tab's own unlock or lock again of a page, and when the server made the unlock (`at`) once it says. */
export function noteUnlockedInThisTab(pageId: string, unlocked: boolean, at = 0) {
  openChannel();
  foundFirst.set(pageId, 0);
  const was = unlockedHere.get(pageId);
  if (unlocked) {
    unlockedHere.set(pageId, at || was || 0);
    letGoHere.delete(pageId);
    return;
  }
  unlockedHere.delete(pageId);
  if (was) letGoHere.set(pageId, was);
}

/**
 * Whether the person's unlock a read of the page's lock shows, not this
 * tab's, is one a tab since closed or reloaded left: it stood when this tab
 * first read the page locked — made before this tab showed the page, or
 * while it showed it unlocked for everyone, by a tab pressing "잠금 해제" in
 * that moment, which holds it. This tab then ends it, unless another tab
 * holds it open (heldInAnotherTab). One made since
 * — in another tab, another session or by an agent, or again over the one
 * found, which gives it a later time — stands, and stays out of this tab, as
 * an unlock lasts in the tab that made it. Every read of the page locked is
 * told here, its first deciding.
 */
export function unlockLeftBehind(pageId: string, read: PersonalUnlockRead): boolean {
  if (!read.locked) return false;
  const at = read.unlockedForMe ? Math.max(read.unlockedAt ?? 1, 1) : 0;
  if (!foundFirst.has(pageId)) foundFirst.set(pageId, at);
  const found = foundFirst.get(pageId) ?? 0;
  if (!at || !found || unlockedHere.has(pageId)) return false;
  return found === 1 || read.unlockedAt === undefined || at <= found;
}

/**
 * The unlock locking the page again here ends, by when it was made: this
 * tab's own (or the one it just let go), or one a closed tab left, as found
 * (unlockLeftBehind). No time when the server hasn't said one, which ends
 * whichever stands.
 */
export function unlockToEnd(pageId: string): { unlockedAt?: number; own: boolean } {
  const own = unlockedHere.get(pageId) ?? letGoHere.get(pageId);
  if (own !== undefined) {
    letGoHere.delete(pageId);
    return { unlockedAt: own || undefined, own: true };
  }
  const found = foundFirst.get(pageId) ?? 0;
  return { unlockedAt: found > 1 ? found : undefined, own: false };
}

/** Whether another open tab holds the page unlocked for this person. */
export function heldInAnotherTab(pageId: string): Promise<boolean> {
  const open = openChannel();
  if (!open) return Promise.resolve(false);
  const question = `${pageId}:${Math.random().toString(36).slice(2)}`;
  return new Promise((resolve) => {
    const listen = (event: MessageEvent<Message>) => {
      if (event.data?.kind !== "held" || event.data.question !== question) return;
      open.removeEventListener("message", listen);
      window.clearTimeout(timer);
      resolve(true);
    };
    const timer = window.setTimeout(() => { open.removeEventListener("message", listen); resolve(false); }, ANSWER_WITHIN_MS);
    open.addEventListener("message", listen);
    open.postMessage({ kind: "ask", pageId, question } satisfies Message);
  });
}

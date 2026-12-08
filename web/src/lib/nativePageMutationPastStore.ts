import type { LeavingPageChange, NativePageLeavingChanges } from "./nativePageMutationLeaving";
import type { NativeGraphLaneEvent, NativeGraphMutationDelivery } from "./nativePageMutationOutbox";
import { pageLeaving } from "./pageLeaving";
import { pageSendingHold } from "./pageSending";

// A change made while another tab keeps this device's store (deviceStoreLock.ts)
// and the server can't take it is kept all the same: written down beside the
// store, as a change made as the page goes is (nativePageMutationLeaving.ts),
// and sent from there once the server can take it, or moved into the store
// once this tab can open it, whichever comes first — tried again a while
// later, less often each time, and at once as the browser comes back online
// (2026-11-19: with a tab left holding the store, a table pasted while the
// server was out of reach drew on screen and was gone once it came back).
// One that can't even be written down (no room) stays on screen, its save
// still pending, and is sent again until the store or the server takes it.
//
// What another tab writes down — the changes on their way as its window
// closed, or one past the store — is taken from here too, a moment after
// its last write (a tab going writes all it has at once), by one of the tabs
// open, and what a tab gone left in the store goes with it: nothing else
// would take them until a tab opened the store again (2026-12-06: 3,003
// lines deleted and their tab closed at once, the tab beside it left the
// server as it was for minutes, until it was reloaded; 3,000 pasted lines
// taken back with ⌘Z, kept in the store, waited so too).
//
// What other tabs left goes past the store only once it stayed written down
// so long that the tab keeping the store may be stopped: the tabs take it
// into the store, in turn behind the changes the store holds for the same
// pages, as they open the store and as they hear a tab go — one that can't
// have the store for a moment (another tab moving things into it) takes the
// rest at its next turn. Sent past it meanwhile, a change went ahead of an
// older one of its page that the store held, the server refused it for a
// block that older one makes, and a change refused is gone (2026-12-07:
// 30,000 lines pasted and the tab reloaded at once, the reloaded tab moving
// what it left into the store and the tab beside sending the rest past it —
// 8,000 lines refused for their place, gone from the server, the device and
// the screen). What this tab itself wrote down past the store goes past it
// as before: no other tab has it.

const AGAIN_FIRST_MS = 2_000;
const AGAIN_MOST_MS = 30_000;
const WRITTEN_ELSEWHERE_MS = 1_000;
// How long what other tabs left may stay written down here before it goes past the store.
const LEFT_PAST_STORE_AFTER_MS = 90_000;

export interface NativePageMutationPastStore {
  /**
   * What became of a change whose sending (`attempt`) failed with `error`:
   * kept past the store when the server can't take it now, `attempt` made
   * again meanwhile while it can't even be written down; a refusal throws.
   */
  keep(change: LeavingPageChange, error: unknown, attempt: () => Promise<NativeGraphMutationDelivery>): Promise<NativeGraphMutationDelivery>;
  /**
   * Another tab kept the store past the wait as this tab opened it: what is
   * written down goes past it now when this tab wrote some of it, or once it
   * stayed written down so long; else it is tried again a while later.
   */
  storeHeld(): void;
  dispose(): void;
}

/** The changes the store keeps, then those kept past it that it doesn't hold yet. */
export function keptPastStoreAfter<Change extends { mutationId: string }>(kept: readonly Change[], past: readonly Change[]): Change[] {
  return [...kept, ...past.filter((change) => !kept.some(({ mutationId }) => mutationId === change.mutationId))];
}

export function createNativePageMutationPastStore(options: {
  leaving: NativePageLeavingChanges;
  /**
   * Puts what tabs gone left on this device — written down as their pages
   * went or past the store, and kept as typed — into the store this tab has
   * open, as it does as the store opens, and sends what the store holds
   * once another tab went (`went`); nothing while another tab keeps the
   * store or there is none. Whether the store holds more to send after: a
   * turn of it stops at a change the server didn't answer in time.
   */
  takeIntoStore(went: boolean): Promise<boolean>;
  /** Hears a change kept nowhere ("unsaved"), once, to say so. */
  onGraphLane(event: NativeGraphLaneEvent): void;
  waitsForServer(error: unknown): boolean;
}): NativePageMutationPastStore {
  let disposed = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let wait = AGAIN_FIRST_MS;
  let trying: Promise<void> | null = null;
  // Whether another tab went since this one last took what tabs left, or what it took isn't all sent yet.
  let went = false;
  // Whether what is written down holds a change this tab wrote past the store, and since when it stays written down
  // after this tab looked at it.
  let ownWritten = false;
  let leftSince: number | null = null;
  // While what tabs left waits here to be taken or sent, the Mac app keeps this page going though no window shows it
  // (pageSending.ts): heard as a tab goes, its first look a second later waited far longer behind other windows.
  const hold = pageSendingHold();
  const holdWhileWaiting = () => hold(!disposed && (timer !== undefined || trying !== null));
  const mayGoPast = () => {
    leftSince ??= Date.now();
    return ownWritten || Date.now() - leftSince >= LEFT_PAST_STORE_AFTER_MS;
  };
  const allTaken = () => {
    if (options.leaving.hasKept()) return false;
    ownWritten = false;
    leftSince = null;
    return true;
  };
  // Another tab taking the list now takes it whole; one still left is looked at again later, and so is what a tab gone
  // left in the store and a turn of it didn't send (2026-12-07: 30,000 lines pasted in a window of the Windows app,
  // the window closed at once, the window beside sent 22,000 and kept the rest in its store, sent by nothing).
  const tryAgain = () => trying ??= options.leaving.oneTabAtATime(async () => {
    const tabWent = went;
    went = false;
    if (!tabWent && !options.leaving.hasKept()) return;
    went = await options.takeIntoStore(tabWent).catch(() => false);
    if (!allTaken() && mayGoPast()) await options.leaving.sendPastStore();
    allTaken();
  }).finally(() => { trying = null; });
  const later = (after: number) => {
    if (disposed || timer !== undefined) return;
    timer = setTimeout(() => {
      timer = undefined;
      void tryAgain().then(() => {
        if (!options.leaving.hasKept() && !went) {
          wait = AGAIN_FIRST_MS;
          return;
        }
        wait = Math.min(wait * 2, AGAIN_MOST_MS);
        later(wait);
      }).finally(holdWhileWaiting);
    }, after);
    holdWhileWaiting();
  };
  const online = () => {
    wait = AGAIN_FIRST_MS;
    void tryAgain().then(() => { if (options.leaving.hasKept()) later(wait); }).finally(holdWhileWaiting);
  };
  if (typeof window !== "undefined") window.addEventListener("online", online);
  // What an earlier page left written down goes too, and what another tab writes down.
  if (options.leaving.hasKept()) later(AGAIN_FIRST_MS);
  const stopHearing = options.leaving.onWrittenElsewhere((tabWent) => {
    if (disposed || pageLeaving()) return;
    hold(true);
    went ||= tabWent;
    clearTimeout(timer);
    timer = undefined;
    wait = AGAIN_FIRST_MS;
    later(WRITTEN_ELSEWHERE_MS);
  });
  return {
    async keep(change, error, attempt) {
      for (let pause = AGAIN_FIRST_MS; ; pause = Math.min(pause * 2, AGAIN_MOST_MS)) {
        if (!options.waitsForServer(error)) throw error;
        if (await options.leaving.writeDown(change)) {
          ownWritten = true;
          later(AGAIN_FIRST_MS);
          return { state: "kept" };
        }
        if (disposed) throw error;
        if (pause === AGAIN_FIRST_MS) options.onGraphLane({ kind: "unsaved", pageId: change.input.pageId });
        await new Promise((resolve) => setTimeout(resolve, pause));
        try {
          return await attempt();
        } catch (next) {
          error = next;
        }
      }
    },
    storeHeld() {
      if (pageLeaving() || allTaken()) return;
      if (mayGoPast()) void options.leaving.sendPastStore();
      // A turn under way looks again itself.
      else if (trying === null) later(AGAIN_FIRST_MS);
    },
    dispose() {
      disposed = true;
      clearTimeout(timer);
      hold(false);
      stopHearing();
      if (typeof window !== "undefined") window.removeEventListener("online", online);
    },
  };
}

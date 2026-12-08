import { isDeviceStoreLockWaitExceeded } from "./deviceStoreLock";
import type { NativePageMutation, NativePageMutationDelivery } from "./nativePageMutationOutbox";

// How long a text neither the store nor the server can take waits before both are tried again, doubling.
const AGAIN_FIRST_MS = 2_000;
const AGAIN_MOST_MS = 30_000;

/**
 * Sends a page's plain text written while another tab keeps this device's
 * store past the wait (deviceStoreLock.ts), so it can't be kept first: it goes
 * to the server by itself, in its turn among the page's texts (`send`), as a
 * structure change does then (nativeLaneSending.ts sendUnkept); the server
 * unable to take it now, it is kept as soon as the store is free (`keep`, the
 * outbox sending it from there), both tried again a while later, less often
 * each time, the person told meanwhile that it is on the screen only
 * (`unsaved`). Before, its keep failed and it went nowhere: the words stayed
 * on the screen only, under an error, and never reached the server
 * (2026-12-08: a tab beside holding the store 8 s, "xyz" typed in a page's
 * plain-text field; graph changes made so went). A request given up at its
 * wait goes on for the answer, and once heard the text leaves the store
 * if it was kept meanwhile (`heard`).
 */
export async function sendTextPastHeldStore<TResult, Kept>(text: NativePageMutation, owner: {
  send(text: NativePageMutation, heard: () => void): Promise<{ result: TResult } | null>;
  /** Keeps it, what the store gave back; refused while another tab still keeps the store past the wait. */
  keep(text: NativePageMutation): Promise<Kept>;
  /** It left the store once heard after it was kept. */
  leave(kept: Kept): void;
  unsaved(pageId: string): void;
  waitsForServer(error: unknown): boolean;
}): Promise<NativePageMutationDelivery<TResult>> {
  let kept: { value: Kept } | null = null, heard = false;
  const onHeard = () => {
    heard = true;
    if (kept) owner.leave(kept.value);
  };
  for (let pause = AGAIN_FIRST_MS; ; pause = Math.min(pause * 2, AGAIN_MOST_MS)) {
    let error: unknown;
    try {
      const went = await owner.send(text, onHeard);
      return went ? { result: went.result, state: "committed" } : { state: "superseded" };
    } catch (failed) {
      if (!owner.waitsForServer(failed)) throw failed;
      error = failed;
    }
    try {
      kept = { value: await owner.keep(text) };
      if (heard) owner.leave(kept.value);
      return { error, state: "deferred" };
    } catch (keepError) {
      if (!isDeviceStoreLockWaitExceeded(keepError)) throw keepError;
    }
    if (pause === AGAIN_FIRST_MS) owner.unsaved(text.pageId);
    await new Promise((resolve) => setTimeout(resolve, pause));
  }
}

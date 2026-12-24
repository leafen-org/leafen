import { changeAnswer } from "./leavingSendsOnce";
import type { NativeGraphMutationOutbox } from "./nativePageMutationBrowser";

/**
 * Settles once a change the outbox kept went, with the server's answer where
 * this tab heard it, and throws once the server refused it, whichever tab's
 * turn of the lane sent it: the lane tells of its answer, another tab's
 * refusal of it too (refusedElsewhere.ts). With no word of it, the lane
 * drained of what it kept by then, this change no longer counted as on its
 * way, or its page no longer waiting says the server has it — another tab
 * sent it, or it went before this was asked. The lane's own word of a refusal
 * says why (useContentGraphWrites.ts), so what is thrown carries the server's
 * refusal as its cause, for its writer not to say the same again.
 */
export function whenKeptChangeWent(outbox: Pick<NativeGraphMutationOutbox, "graphPagesWaiting" | "subscribeGraphLane">,
  pageId: string, mutationId: string): Promise<unknown> {
  return new Promise((settle, refuse) => {
    let finished = false, stopLane = () => {}, stopWaiting = () => {};
    const done = (refused?: { error?: unknown }) => {
      if (finished) return;
      finished = true;
      stopLane();
      stopWaiting();
      if (refused) refuse(new Error("The server refused a change kept on this device.", { cause: refused.error }));
      else settle(changeAnswer(mutationId));
    };
    stopLane = outbox.subscribeGraphLane((event) => {
      if (event.kind === "answered" && event.mutationId === mutationId) done(event.refused ? event : undefined);
      else if (event.kind === "drained" && !outbox.graphPagesWaiting.ownUnanswered(pageId).includes(mutationId)) done();
    });
    stopWaiting = outbox.graphPagesWaiting.subscribe(() => { if (!outbox.graphPagesWaiting.has(pageId)) done(); });
    if (!outbox.graphPagesWaiting.has(pageId)) done();
    if (finished) { stopLane(); stopWaiting(); }
  });
}

/**
 * Tells `heard` the server's answer to a change handed to the outbox, taken
 * or refused, as the lane hears it, whichever turn of it sent the change: its
 * sender's, or that of one behind it. What a change makes is there from then
 * on: told only as its sender heard, a row made here held the request of the
 * change behind it, whose turn of the lane its sender was waiting for. What
 * it gives stops it.
 */
export function hearFromLane(outbox: Pick<NativeGraphMutationOutbox, "subscribeGraphLane">, mutationId: string,
  heard: (taken: boolean) => void): () => void {
  const stop = outbox.subscribeGraphLane((event) => {
    if (event.kind !== "answered" || event.mutationId !== mutationId) return;
    stop();
    heard(event.refused !== true);
  });
  return stop;
}

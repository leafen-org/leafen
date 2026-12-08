import type { NativePageMutation } from "./nativePageMutationOutbox";
import type { LateAnswer } from "./nativeLaneLateAnswers";
import { noteTextLetGo, noteTextTaken, noteTextWritten } from "./pagePlainTextUnsent";

// The most cursors of one page's texts written here that are remembered.
const MAX_CHAIN_CURSORS = 64;

type Chain = {
  tail: Promise<unknown>;
  /** When the newest text written here for the page was written. */
  newest: number;
  /** When the text the server last took for the page was written. */
  takenAt: number;
  /** The cursors this device's texts of the page were made on or answered with, and the last answered. */
  cursors: Set<number>;
  cursor: number | null;
};

export interface NativePageTextChains<TResult> {
  /**
   * Sends a page's text in its turn among the page's texts, `live` for one
   * just written here; null when it goes no more, a newer text being whole.
   * `transport` sends it, and tells `late` of one it gave up waiting for
   * whose request goes on for the answer (nativeLaneLateAnswers.ts).
   */
  send(
    text: NativePageMutation,
    transport: (text: NativePageMutation, late: LateAnswer) => Promise<TResult>,
    live?: boolean,
  ): Promise<{ result: TResult } | null>;
}

/**
 * A page's plain text (its '페이지 내용' field) goes whole each time, checked
 * against the cursor the page had when the text was written. Written fast,
 * each text was made on the cursor the screen had, the same one, so the
 * server took the first and refused the rest as stale and the words typed
 * after the first letter were gone (2026-11-13: on a NAS-class server 100 ms
 * away); kept while away, every one waited on that cursor and only the first
 * went. A page's texts now go one at a time: one made on a cursor this
 * device's own texts of the page went through goes on the cursor the last
 * answer gave, as the next of them, so a text written elsewhere meanwhile is
 * still refused; one written before the text the server last took is let go;
 * and one just written here that a newer one written meanwhile replaces is
 * let go before it goes. Kept on the device, the newest goes in its turn.
 * One given up at its wait whose request goes on for the answer is still the
 * one going: the next waits for that request, and goes on the cursor its
 * answer gives, as after any answer. Each text going, until the server took
 * it or refused it for good (not `waitsForServer`), is the device's over what the
 * page list reads of its page (pagePlainTextUnsent.ts).
 */
export function createNativePageTextChains<TResult>(
  answeredCursor: (result: TResult) => number | null | undefined = () => null,
  waitsForServer?: (error: unknown) => boolean,
): NativePageTextChains<TResult> {
  const chains = new Map<string, Chain>();
  const chainOf = (pageId: string) => {
    let chain = chains.get(pageId);
    if (!chain) {
      chain = { tail: Promise.resolve(), newest: -1, takenAt: -1, cursors: new Set(), cursor: null };
      chains.set(pageId, chain);
    }
    return chain;
  };
  const remember = (chain: Chain, cursor: number) => {
    chain.cursors.delete(cursor);
    chain.cursors.add(cursor);
    if (chain.cursors.size > MAX_CHAIN_CURSORS) chain.cursors.delete(chain.cursors.values().next().value!);
  };
  // The server took `text`, answering `result`: the page's next text goes on the cursor it gave.
  const took = (chain: Chain, text: NativePageMutation, result: TResult) => {
    chain.takenAt = Math.max(chain.takenAt, text.createdAt);
    const cursor = answeredCursor(result);
    noteTextTaken(text.pageId, text.createdAt, cursor);
    if (typeof cursor === "number" && Number.isSafeInteger(cursor)) {
      remember(chain, text.baseCursor);
      remember(chain, cursor);
      chain.cursor = cursor;
    }
  };
  return {
    send(text, transport, live = false) {
      const chain = chainOf(text.pageId);
      if (live) chain.newest = Math.max(chain.newest, text.createdAt);
      // The request of one given up at its wait, while it goes on for the answer.
      let out: Promise<void> | null = null;
      const run = chain.tail.then(async () => {
        if (text.createdAt < chain.takenAt || (live && text.createdAt < chain.newest)) return null;
        noteTextWritten(text);
        const onChain = chain.cursor !== null && chain.cursors.has(text.baseCursor);
        let ended = () => {};
        const late: LateAnswer = {
          outlives: () => { out = new Promise((resolve) => { ended = () => resolve(); }); },
          heard: (result) => { took(chain, text, result as TResult); ended(); },
          lost: () => ended(),
        };
        const result = await transport(onChain ? { ...text, baseCursor: chain.cursor! } : text, late).catch((error: unknown) => {
          if (waitsForServer && !waitsForServer(error)) noteTextLetGo(text.pageId, text.createdAt);
          throw error;
        });
        took(chain, text, result);
        return { result };
      });
      chain.tail = run.catch(() => out);
      return run;
    },
  };
}

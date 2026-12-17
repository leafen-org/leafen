import { LeafenApiError, LeafenTransportError, REMOTE_ERROR_CODE, statusSaysServerAway } from "@/apiTransport";
import { retryWhenServerMayAnswer, triesInRow, type TriesInRow } from "./serverReach";

/**
 * Whether a request that asks the server to do something went unanswered:
 * it never reached the server, or the connection went before the answer
 * came back — given up on after the wait a write gets too (apiTransport.ts
 * writeDeadline) — or a proxy in front of the server says it is away. The
 * server may have done it, so it is no refusal: sent again under the same
 * request ID once the server may answer (serverMayAnswerAgain), the server
 * answers what it did with the first. A refusal the server answered (its
 * own error, its "busy" after the asking again it names) is no such thing.
 * One rule for what is sent so: a deletion for good (nativeTrashLifecycle.ts),
 * a block move's or copy's start (blockMoveService.ts), and through
 * sentUntilAnswered a page's or a row's copy, a page's move to another
 * workspace and a data source's move and its undoing.
 */
export function requestUnanswered(error: unknown) {
  if (error instanceof LeafenTransportError) return true;
  return error instanceof LeafenApiError && error.code === REMOTE_ERROR_CODE && statusSaysServerAway(error.status, "");
}

/**
 * Once the server may answer again (retryWhenServerMayAnswer); refused with `aborted()` as the signal aborts. A send
 * that waits again after each try gives its `tries` (triesInRow), so its pause goes on doubling.
 */
export function serverMayAnswerAgain(signal: AbortSignal | undefined, aborted: () => unknown, tries?: TriesInRow) {
  return new Promise<void>((resolve, reject) => {
    if (signal?.aborted) {
      reject(aborted());
      return;
    }
    const stop = retryWhenServerMayAnswer(() => {
      end();
      resolve();
    }, tries);
    const onAbort = () => {
      end();
      reject(aborted());
    };
    function end() {
      stop();
      signal?.removeEventListener("abort", onAbort);
    }
    signal?.addEventListener("abort", onAbort, { once: true });
  });
}

/**
 * Sends what `send` asks the server to do until the server answers it: gone
 * unanswered (requestUnanswered), the same request — under its same request
 * ID, which the server answers with what it did of the first — goes again
 * once the server may answer (serverMayAnswerAgain). The server's own
 * refusal, or the signal aborting, ends it as it came. Meanwhile the screen
 * keeps what the press showed, and the connection's notice says it is lost.
 */
export async function sentUntilAnswered<Answer>(send: () => Promise<Answer>, signal?: AbortSignal): Promise<Answer> {
  const tries = triesInRow();
  for (;;) {
    try {
      return await send();
    } catch (error) {
      if (signal?.aborted || !requestUnanswered(error)) throw error;
    }
    await serverMayAnswerAgain(signal, () => new DOMException("Aborted", "AbortError"), tries);
  }
}

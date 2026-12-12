import { LeafenTransportError } from "@/apiTransport";
import { organizationErrorCodes } from "@/organizationWire.generated";
import { WAITING_NOTE_MS } from "./pendingChoice";
import { onUncertainWritesSettled } from "./uncertainWrites";

// The retries of a workspace file's requests (storage.ts): a write the
// server didn't answer waited out, and storage reconciliation asked again.

const NATIVE_FILE_UPLOAD_RETRY_DELAYS_MS = [100, 400] as const;
// An upload the server doesn't answer waits for it, as other writes do
// (2026-11-07: on a network that stopped, a custom emoji's save showed only
// a dimmed button for almost 100 seconds, then failed). Its request says it
// is waiting once it goes ten seconds unanswered after its last byte went
// out, as they are heard going (bodyBytesSent.ts) — never while they still
// go, however slow the link — or, before any is heard, ten seconds and what
// its bytes would take at a good link's speed; and it goes again — the same
// request, which the server answers once — when the server answers again,
// or every while.
const UPLOAD_WAITING_BYTES_PER_SECOND = 1024 * 1024;
const UPLOAD_SEND_AGAIN_EVERY_MS = 15_000;
const STORAGE_RECONCILIATION_RETRY_BASE_DELAY_MS = 100;
const STORAGE_RECONCILIATION_MAX_ATTEMPTS = 30;
const STORAGE_RECONCILIATION_MAX_ELAPSED_MS = 25_000;

export type RetryContext = {
  assertCurrentSession(): void;
  signal?: AbortSignal;
  wait: (delayMs: number, signal?: AbortSignal) => Promise<void>;
  /** An upload's: it waits for the server rather than failing, and says when it is waiting. */
  untilAnswered?: { bytes: number; onWaiting(waiting: boolean): void };
};

/** Told as the request's body goes out (bodyBytesSent.ts): how many of its bytes went. */
export type BytesWent = (sent: number) => void;

export function defaultWait(delayMs: number, signal?: AbortSignal) {
  return new Promise<void>((resolve, reject) => {
    if (signal?.aborted) {
      reject(signal.reason);
      return;
    }
    const complete = () => {
      signal?.removeEventListener("abort", abort);
      resolve();
    };
    const timer = setTimeout(complete, delayMs);
    const abort = () => {
      clearTimeout(timer);
      reject(signal?.reason ?? new Error("Workspace file operation was aborted."));
    };
    signal?.addEventListener("abort", abort, { once: true });
  });
}

function storageReconciliationPending(error: unknown) {
  return !!error && typeof error === "object" && "code" in error
    && error.code === organizationErrorCodes.storageReconciliationPending;
}

function storageReconciliationExhaustedError(
  cause: unknown,
  attempts: number,
  elapsedMs: number,
) {
  return Object.assign(
    new Error(`Storage reconciliation remained pending after ${attempts} attempt(s) and ${elapsedMs} ms.`),
    {
      code: "LEAFEN_STORAGE_RECONCILIATION_EXHAUSTED" as const,
      cause,
      attempts,
      elapsedMs,
      maxAttempts: STORAGE_RECONCILIATION_MAX_ATTEMPTS,
      maxElapsedMs: STORAGE_RECONCILIATION_MAX_ELAPSED_MS,
    },
  );
}

export async function runStorageReconciliation<T>(
  request: () => Promise<T>,
  options: {
    now: () => number;
    signal?: AbortSignal;
    wait: (delayMs: number, signal?: AbortSignal) => Promise<void>;
  },
) {
  const startedAt = options.now();
  for (let attempt = 1; ; attempt += 1) {
    try {
      return await request();
    } catch (error) {
      if (!storageReconciliationPending(error)) throw error;
      const elapsedMs = Math.max(0, options.now() - startedAt);
      if (
        attempt >= STORAGE_RECONCILIATION_MAX_ATTEMPTS
        || elapsedMs >= STORAGE_RECONCILIATION_MAX_ELAPSED_MS
      ) throw storageReconciliationExhaustedError(error, attempt, elapsedMs);
      const delayMs = Math.min(
        1_000,
        STORAGE_RECONCILIATION_RETRY_BASE_DELAY_MS * (2 ** Math.min(attempt - 1, 4)),
        STORAGE_RECONCILIATION_MAX_ELAPSED_MS - elapsedMs,
      );
      await options.wait(delayMs, options.signal);
    }
  }
}

export async function runResponseLossRetry<T>(request: (bytesWent?: BytesWent) => Promise<T>, context: RetryContext) {
  const until = context.untilAnswered;
  let waiting = false;
  const sayWaiting = () => {
    if (waiting) return;
    waiting = true;
    until?.onWaiting(true);
  };
  let timer: ReturnType<typeof setTimeout> | undefined;
  const sayAfter = (ms: number) => {
    clearTimeout(timer);
    timer = setTimeout(sayWaiting, ms);
  };
  if (until) sayAfter(WAITING_NOTE_MS + (until.bytes / UPLOAD_WAITING_BYTES_PER_SECOND) * 1000);
  // Bytes going out are no silence: what was said is taken back, and the wait starts again from them.
  const bytesWent: BytesWent | undefined = until ? () => {
    if (waiting) {
      waiting = false;
      until.onWaiting(false);
    }
    sayAfter(WAITING_NOTE_MS);
  } : undefined;
  try {
    for (let attempt = 0; ; attempt += 1) {
      try {
        const value = await request(bytesWent);
        context.assertCurrentSession();
        if (waiting) until?.onWaiting(false);
        return value;
      } catch (error) {
        context.assertCurrentSession();
        if (!(error instanceof LeafenTransportError)) throw error;
        const delayMs = NATIVE_FILE_UPLOAD_RETRY_DELAYS_MS[attempt];
        if (delayMs !== undefined) {
          await context.wait(delayMs, context.signal);
        } else if (until) {
          sayWaiting();
          await serverAnswersOrWhile(context);
        } else {
          throw error;
        }
        context.assertCurrentSession();
      }
    }
  } finally {
    clearTimeout(timer);
  }
}

/** Waits until the server answers again after a write it didn't answer, or a while. */
async function serverAnswersOrWhile(context: RetryContext) {
  let stop = () => {};
  const answered = new Promise<void>((resolve) => { stop = onUncertainWritesSettled(resolve); });
  const ended = new AbortController();
  const forward = () => ended.abort(context.signal?.reason);
  if (context.signal?.aborted) forward();
  else context.signal?.addEventListener("abort", forward, { once: true });
  const awhile = context.wait(UPLOAD_SEND_AGAIN_EVERY_MS, ended.signal);
  awhile.catch(() => undefined);
  try {
    await Promise.race([answered, awhile]);
  } finally {
    stop();
    context.signal?.removeEventListener("abort", forward);
    ended.abort();
  }
}

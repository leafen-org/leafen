import { api } from "@/api";
import type { GraphOperation } from "@/contentGraph";
import {
  blockMoveBounds,
  blockMoveErrorCodes,
  blockMoveOperationValues,
  blockMovePhases,
  blockMoveStatuses,
  type BlockMoveInput,
  type BlockMoveOperation,
  type BlockMoveResponse,
} from "@/blockMoveWire.generated";
import { createDurableJobMemory } from "@/lib/durableJobMemory";
import { waitForDurableJob } from "@/lib/durableJobPolling";
import { serverReadsNoField } from "@/lib/earlierServer";
import { newId } from "@/lib/ids";
import { blocksMovingHere } from "@/lib/blocksMoving";
import { holdingHere } from "@/lib/pageBusy";
import { pageTextStored } from "@/lib/pageTextStored";
import { startRefused } from "@/lib/startRefused";
import { requestUnanswered, serverMayAnswerAgain } from "@/lib/unansweredRequests";
import { triesInRow } from "@/lib/serverReach";
import type { Session } from "@/types";

type RememberedBlockMoveIntent = {
  destinationPageId: string;
  operation: BlockMoveOperation;
  requestId: string;
  withoutContent?: boolean;
};

type BlockMoveIntentMemory = {
  clear: (identity: readonly string[], requestId: string) => boolean;
  read: (identity: readonly string[]) => RememberedBlockMoveIntent | null;
  remember: (identity: readonly string[], intent: RememberedBlockMoveIntent) => boolean;
};

type BlockMoveTransport = {
  start: (
    session: Session,
    sourcePageId: string,
    blockId: string,
    input: BlockMoveInput,
    signal: AbortSignal,
    askedBefore?: boolean,
  ) => Promise<BlockMoveResponse>;
  read: (session: Session, jobId: string, signal: AbortSignal) => Promise<BlockMoveResponse>;
};

type BlockMoveWait = (options: {
  initial: BlockMoveResponse;
  isSameJob: (next: BlockMoveResponse) => boolean;
  isTerminal: (next: BlockMoveResponse) => boolean;
  onProgress: (next: BlockMoveResponse) => void;
  read: () => Promise<BlockMoveResponse>;
  signal: AbortSignal;
}) => Promise<BlockMoveResponse>;

type BlockMoveServiceDependencies = {
  createRequestId: () => string;
  memory: BlockMoveIntentMemory;
  transport: BlockMoveTransport;
  waitForJob: BlockMoveWait;
};

export type BlockMoveRequest = {
  /** The request it is asked under, where another names what it makes before it is asked for (lib/pagesToCome.ts); one of its own otherwise. */
  requestId?: string;
  blockId: string;
  destinationPageId: string;
  // A copied database brings its properties, views and settings but no rows.
  withoutContent?: boolean;
  // A copy goes right after this block, under its parent, while it stands there; at the page's end otherwise.
  placeAfter?: string;
  placeParent?: string;
  /**
   * The change of the page it goes to that the move makes as it lands, its
   * last step on the server (block_move_arrival.go): where it stands there, a
   * line made a page taken back as that line again, its link gone.
   */
  arrivalChange?: GraphOperation[];
  /**
   * The change of the page it leaves, made with its arrival change
   * (block_move_departure.go): a line made a page there leaves its link here.
   */
  departureChange?: GraphOperation[];
  /** Blocks of the same page that go with it, after it in this order, as one move: all of them or none. */
  followingBlockIds?: readonly string[];
  /** Those of a copy's blocks that stand inside another where they go: their copies keep their names. */
  carriedBlockIds?: readonly string[];
  /**
   * Into a database as its rows: its data source, the page holding it the
   * destination (block_move_rows.go); the checkbox a to-do's check makes when it has none.
   */
  dataSourceId?: string;
  checkedPropertyId?: string;
  /** Once the server has taken the move in: it goes on there whatever this tab does. */
  onAccepted?: () => void;
  onProgress?: (progress: BlockMoveResponse) => void;
  signal?: AbortSignal;
  sourcePageId: string;
};

// A move of a few blocks is done on the server a moment after it starts;
// these looks come before the job's regular ones, which start 250 ms in
// (2026-11-11: a database turned into a page waited for that first look).
const EARLY_LOOKS_MS = [20, 40, 80];

/** Waits for the move's job, looking early first, then as every durable job is waited for. */
const waitForBlockMove: BlockMoveWait = async (options) => {
  let current = options.initial;
  for (const delay of EARLY_LOOKS_MS) {
    if (options.isTerminal(current)) return current;
    await new Promise((resolve) => { globalThis.setTimeout(resolve, delay); });
    if (options.signal.aborted) throw new DOMException("Aborted", "AbortError");
    const next = await options.read().catch(() => null);
    if (!next) break;
    if (!options.isSameJob(next)) break;
    current = next;
    options.onProgress(current);
  }
  return waitForDurableJob({ ...options, initial: current });
};

const volatileIntents = new Map<string, RememberedBlockMoveIntent>();
const VOLATILE_INTENT_LIMIT = 32;
const durableIntents = createDurableJobMemory<RememberedBlockMoveIntent>({
  bounds: {
    maxIdentityCharacters: 1_024,
    maxSerializedCharacters: 1_024,
    maxStorageKeyCharacters: 2_400,
  },
  decode(value) {
    const parsed: unknown = JSON.parse(value);
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return null;
    const intent = parsed as Record<string, unknown>;
    return typeof intent.destinationPageId === "string"
      && intent.destinationPageId.length > 0
      && intent.destinationPageId.length <= 512
      && typeof intent.requestId === "string"
      && intent.requestId.length > 0
      && Array.from(intent.requestId).length <= blockMoveBounds.requestIdRunes
      ? {
          destinationPageId: intent.destinationPageId,
          operation: intent.operation === blockMoveOperationValues.copy
            ? blockMoveOperationValues.copy
            : blockMoveOperationValues.move,
          requestId: intent.requestId,
          ...(intent.withoutContent === true ? { withoutContent: true } : {}),
        }
      : null;
  },
  encode(value) {
    return value.destinationPageId.length > 0
      && value.destinationPageId.length <= 512
      && Object.values(blockMoveOperationValues).includes(value.operation)
      && value.requestId.length > 0
      && Array.from(value.requestId).length <= blockMoveBounds.requestIdRunes
      ? JSON.stringify(value)
      : null;
  },
  identityPartCount: 4,
  storagePrefix: "leafen:block-move-start",
});

function intentKey(identity: readonly string[]) {
  return durableIntents.storageKey(identity);
}

const blockMoveIntentMemory: BlockMoveIntentMemory = {
  clear(identity, requestId) {
    const key = intentKey(identity);
    const current = this.read(identity);
    if (!key || current?.requestId !== requestId) return false;
    volatileIntents.delete(key);
    durableIntents.clear(identity);
    return true;
  },
  read(identity) {
    const key = intentKey(identity);
    if (!key) return null;
    const durable = durableIntents.read(identity);
    if (durable) {
      volatileIntents.delete(key);
      return durable;
    }
    return volatileIntents.get(key) ?? null;
  },
  remember(identity, intent) {
    const key = intentKey(identity);
    if (!key) return false;
    if (durableIntents.remember(identity, intent)) {
      volatileIntents.delete(key);
      return true;
    }
    volatileIntents.delete(key);
    volatileIntents.set(key, { ...intent });
    while (volatileIntents.size > VOLATILE_INTENT_LIMIT) {
      const oldest = volatileIntents.keys().next().value as string | undefined;
      if (!oldest) break;
      volatileIntents.delete(oldest);
    }
    return true;
  },
};

const utf8 = new TextEncoder();
const bytesOf = (value: string) => utf8.encode(value).length;

/**
 * A request's text in parts that each go as a request (move/parts): cut
 * where a part, written as a request's string, fits; never between the two
 * halves of a character outside the basic plane.
 */
export function blockMoveRequestParts(
  text: string,
  // What a part's text may take of a request (blockMoveBounds.bodyBytes), its request ID and part number the rest.
  partBytes = blockMoveBounds.bodyBytes - 4_096,
): string[] {
  const parts: string[] = [];
  for (let start = 0; start < text.length;) {
    let end = Math.min(text.length, start + Math.max(1, partBytes));
    for (;;) {
      const code = text.charCodeAt(end - 1);
      if (end < text.length && end - start > 1 && code >= 0xd800 && code <= 0xdbff) end -= 1;
      const bytes = end - start <= 1 ? 0 : bytesOf(JSON.stringify(text.slice(start, end)));
      if (bytes <= partBytes) break;
      // Cut again by how much it was over, a little more.
      end = start + Math.max(1, Math.floor((end - start) * (partBytes / bytes) * 0.98));
    }
    parts.push(text.slice(start, end));
    start = end;
  }
  return parts;
}

/**
 * Starts a move of any size as one move: a request larger than the server
 * takes in one (blockMoveBounds.bodyBytes) — the blocks of a long page chosen
 * whole, lines made pages with their words — goes as its text in parts, and
 * then the move naming them (block_move_parts.go), which is the request they
 * make: all its blocks or, refused, none, and nothing at all if the tab is
 * left before it goes. Sent whole, a move of 1,000 blocks or more, or past
 * 1 MiB, was refused with no reason said. Parts the server no longer has are sent once more. Asked before
 * with no answer, the move goes named alone first: one the server took it answers as taken, its parts let go
 * of then (block_move_taken_before.go), with no part sent again.
 */
async function startBlockMoveInParts(session: Session, sourcePageId: string, blockId: string, input: BlockMoveInput, signal: AbortSignal,
  askedBefore = false) {
  const text = JSON.stringify(input);
  if (bytesOf(text) <= blockMoveBounds.bodyBytes) return api.startBlockMove(session, sourcePageId, blockId, input, signal);
  const parts = blockMoveRequestParts(text);
  const named: BlockMoveInput = { requestId: input.requestId, destinationPageId: "", operation: input.operation, withoutContent: false,
    placeAfter: "", placeParent: "", arrivalChange: "", departureChange: "", followingBlockIds: [], dataSourceId: "", checkedPropertyId: "",
    parts: parts.length };
  for (let round = askedBefore ? -1 : 0; ; round += 1) {
    for (const [part, partText] of round >= 0 ? parts.entries() : []) {
      await api.sendBlockMovePart(session, sourcePageId, blockId, { requestId: input.requestId, part, text: partText }, signal);
    }
    try {
      return await api.startBlockMove(session, sourcePageId, blockId, named, signal);
    } catch (error) {
      const missing = typeof error === "object" && error !== null && "code" in error && error.code === blockMoveErrorCodes.partsMissing;
      if (!missing || round > 0) throw error;
    }
  }
}

const defaultTransport: BlockMoveTransport = {
  start: startBlockMoveInParts,
  read: (session, jobId, signal) => api.readBlockMove(session, jobId, signal),
};

// The message is diagnostic only: every caller shows its own translated
// notice for a failed move or copy.
function blockMoveError(code: string, message: string) {
  return Object.assign(new Error(message), { code });
}

function aborted(signal: AbortSignal) {
  if (signal.aborted) throw new DOMException("Aborted", "AbortError");
}

function exactResponse(
  response: BlockMoveResponse,
  request: BlockMoveRequest,
  operation: BlockMoveOperation,
  jobId?: string,
) {
  return response.sourcePageId === request.sourcePageId
    && response.destinationPageId === request.destinationPageId
    && response.blockId === request.blockId
    && response.operation === operation
    && response.targetBlockId.length > 0
    && (operation === blockMoveOperationValues.copy || response.targetBlockId === request.blockId)
    && (!jobId || response.jobId === jobId);
}

export function createBlockMoveService(
  session: Session,
  overrides: Partial<BlockMoveServiceDependencies> = {},
) {
  const dependencies: BlockMoveServiceDependencies = {
    createRequestId: newId,
    memory: blockMoveIntentMemory,
    transport: defaultTransport,
    waitForJob: waitForBlockMove,
    ...overrides,
  };
  const active = new Map<string, {
    controller: AbortController;
    promise: Promise<BlockMoveResponse>;
  }>();

  function transfer(
    operation: BlockMoveOperation,
    request: BlockMoveRequest,
  ): Promise<BlockMoveResponse> {
    const identity = [
      session.user.id,
      session.sessionId ?? "sessionless",
      request.sourcePageId,
      request.blockId,
    ];
    const key = JSON.stringify([...identity, request.destinationPageId, operation]);
    const current = active.get(key);
    if (current) return current.promise;
    const controller = new AbortController();
    const abort = () => controller.abort();
    request.signal?.addEventListener("abort", abort, { once: true });

    const run = async () => {
      const retryIntent = dependencies.memory.read(identity);
      const withoutContent = request.withoutContent === true;
      if (retryIntent && (
        retryIntent.destinationPageId !== request.destinationPageId
        || retryIntent.operation !== operation
        || (retryIntent.withoutContent === true) !== withoutContent
      )) {
        throw blockMoveError(
          "LEAFEN_BLOCK_MOVE_INTENT_PENDING",
          "The previous move of this block is still unresolved.",
        );
      }
      const requestId = retryIntent?.requestId ?? request.requestId ?? dependencies.createRequestId();
      // The intent is the fence: noted before waiting for the page's text, so
      // another destination for this block is refused all the while; a wait
      // that ends without the text sent nothing, and lets the intent go.
      dependencies.memory.remember(identity, {
        destinationPageId: request.destinationPageId,
        operation,
        requestId,
        ...(withoutContent ? { withoutContent } : {}),
      });
      if (!retryIntent) {
        let stored = false;
        try {
          stored = await pageTextStored(session, request.sourcePageId, controller.signal);
          aborted(controller.signal);
        } catch (error) {
          dependencies.memory.clear(identity, requestId);
          throw error;
        }
        if (!stored) {
          dependencies.memory.clear(identity, requestId);
          throw blockMoveError("LEAFEN_BLOCK_MOVE_TEXT_UNSAVED", "The page's text has not reached the server yet.");
        }
      }
      aborted(controller.signal);
      // Refused by the server, the start began nothing and its intent goes: the block may go elsewhere or another way,
      // and the same move again is sent again and says the same (startRefused.ts).
      // Unanswered (requestUnanswered), it may have begun the move: it is sent again, under the same request ID, once
      // the server may answer, which answers the move it took or takes it then — never told refused while the server
      // moves the blocks (2026-12-10, NAS-class server under load: a long page's start taken in 35.6 s after it went,
      // past the 30 s a write's answer is waited for; its lines came back with "couldn't move", then went with the move).
      let askedBefore = Boolean(retryIntent), carried = request.carriedBlockIds;
      const unansweredTries = triesInRow();
      const start = (): Promise<BlockMoveResponse> => dependencies.transport.start(
        session,
        request.sourcePageId,
        request.blockId,
        { destinationPageId: request.destinationPageId, operation, requestId, withoutContent,
          placeAfter: request.placeAfter ?? "", placeParent: request.placeParent ?? "",
          arrivalChange: request.arrivalChange?.length ? JSON.stringify(request.arrivalChange) : "",
          departureChange: request.departureChange?.length ? JSON.stringify(request.departureChange) : "",
          followingBlockIds: [...request.followingBlockIds ?? []], dataSourceId: request.dataSourceId ?? "",
          checkedPropertyId: request.checkedPropertyId ?? "", parts: 0, ...(carried?.length ? { carriedBlockIds: [...carried] } : {}) },
        controller.signal,
        askedBefore,
      ).catch(async (error: unknown) => {
        // A server of an earlier release names every copy as one.
        if (carried?.length && serverReadsNoField(error, "carriedBlockIds")) {
          carried = undefined;
          return start();
        }
        if (controller.signal.aborted || !requestUnanswered(error)) throw error;
        askedBefore = true;
        await serverMayAnswerAgain(controller.signal, () => new DOMException("Aborted", "AbortError"), unansweredTries);
        return start();
      });
      const initial = await start().catch((error: unknown) => {
        if (startRefused(error)) dependencies.memory.clear(identity, requestId);
        throw error;
      });
      aborted(controller.signal);
      if (!exactResponse(initial, request, operation)) {
        throw blockMoveError("LEAFEN_BLOCK_MOVE_RESPONSE_INVALID", "The block move response does not match the request.");
      }
      request.onAccepted?.();
      const terminal = await dependencies.waitForJob({
        initial,
        isSameJob: (next) => exactResponse(next, request, operation, initial.jobId),
        isTerminal: (next) => next.status !== blockMoveStatuses.pending,
        onProgress: (next) => {
          if (controller.signal.aborted) return;
          counting.heard(next.progress.percent, next.phase === blockMovePhases.rollingBack);
          request.onProgress?.(next);
        },
        read: async () => {
          const next = await dependencies.transport.read(session, initial.jobId, controller.signal);
          aborted(controller.signal);
          return next;
        },
        signal: controller.signal,
      });
      aborted(controller.signal);
      dependencies.memory.clear(identity, requestId);
      if (terminal.status === blockMoveStatuses.completed) return terminal;
      // Its blocks are back where they stood, or else in two places, which it says (moveRefusalWords.ts).
      throw Object.assign(blockMoveError(
        terminal.errorCode || "LEAFEN_BLOCK_MOVE_UNAVAILABLE",
        "The block could not be moved or copied.",
      ), terminal.split ? { split: terminal.split } : {});
    };

    // The pages it goes between are held by the person's own move while it runs (lib/pageBusy.ts holdingHere).
    const letGo = holdingHere([request.sourcePageId, request.destinationPageId]);
    // And count on both, where it lasts (lib/blocksMoving.ts).
    const counting = blocksMovingHere(operation === blockMoveOperationValues.copy, [request.sourcePageId, request.destinationPageId]);
    let promise: Promise<BlockMoveResponse>;
    promise = run().then((terminal) => {
      counting.ended(true);
      return terminal;
    }).finally(() => {
      letGo();
      counting.ended(false);
      request.signal?.removeEventListener("abort", abort);
      if (active.get(key)?.promise === promise) active.delete(key);
    });
    active.set(key, { controller, promise });
    return promise;
  }

  return {
    cancel() {
      const current = [...active.values()];
      active.clear();
      for (const operation of current) operation.controller.abort();
    },
    copy(request: BlockMoveRequest) {
      return transfer(blockMoveOperationValues.copy, request);
    },
    move(request: BlockMoveRequest) {
      return transfer(blockMoveOperationValues.move, request);
    },
  };
}

export type BlockMoveService = ReturnType<typeof createBlockMoveService>;

/**
 * Moves blocks to another page, or last on their own, in their order, as one
 * move on the server: all of them or, refused, none (block_move_roots.go). One
 * move a block, the tab left before the last was taken in left only the first
 * there (2026-11-30, NAS-class server: two lines, the tab closed 0.3 s after
 * the press, three of three).
 */
export async function moveBlocksInOrder(service: BlockMoveService, request: {
  blockIds: readonly string[];
  destinationPageId: string;
  sourcePageId: string;
  signal?: AbortSignal;
  /** What each block's move makes as it lands, here and there. */
  landing?: (blockId: string) => Pick<BlockMoveRequest, "arrivalChange" | "departureChange">;
  /** Once the server has taken them in. */
  accepted?: () => void;
}) {
  const [blockId, ...followingBlockIds] = request.blockIds;
  if (!blockId) return;
  const landings = request.blockIds.map((id) => request.landing?.(id));
  await service.move({
    blockId, followingBlockIds, destinationPageId: request.destinationPageId, sourcePageId: request.sourcePageId, signal: request.signal,
    arrivalChange: landings.flatMap((landing) => landing?.arrivalChange ?? []),
    departureChange: landings.flatMap((landing) => landing?.departureChange ?? []), onAccepted: request.accepted,
  });
}

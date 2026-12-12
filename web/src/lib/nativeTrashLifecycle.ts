import {
  pagePermanentDeleteErrorCodes,
  type PagePermanentDeleteResponse,
} from "@/pagePermanentDeleteWire.generated";
import { LeafenApiError } from "@/apiTransport";
import { requestUnanswered, serverMayAnswerAgain } from "./unansweredRequests";

export const nativeTrashLifecycleErrorCodes = {
  responseInvalid: "LEAFEN_TRASH_LIFECYCLE_RESPONSE_INVALID",
} as const;

/** Whether a permanent delete was refused because an active legal hold keeps it. */
export function isLegalHoldPermanentDeleteError(error: unknown) {
  if (!error || typeof error !== "object") return false;
  const record = error as Record<string, unknown>;
  return record.code === pagePermanentDeleteErrorCodes.legalHold || record.status === 412;
}

type RequestInput = { requestId: string };
type LifecycleRequest<T> = (input: RequestInput, signal?: AbortSignal) => Promise<T>;

function abortError() {
  return new DOMException("Trash lifecycle aborted.", "AbortError");
}

function responseError() {
  return Object.assign(new Error("Trash lifecycle returned an invalid response."), {
    code: nativeTrashLifecycleErrorCodes.responseInvalid,
  });
}

function nonnegativeInteger(value: number) {
  return Number.isSafeInteger(value) && value >= 0;
}

function assertNotAborted(signal?: AbortSignal) {
  if (signal?.aborted) throw abortError();
}

/**
 * Whether a deletion for good went unanswered (requestUnanswered). The
 * server may have done it: it holds the page's 30 days once asked
 * (2026-12-09: the server stopped a second after the press had held the
 * page, and the trash said it couldn't delete it).
 */
export function deletionUnanswered(error: unknown) {
  return requestUnanswered(error);
}

/**
 * Sends a deletion for good until the server answers it, never saying it
 * failed for an answer that didn't come (deletionUnanswered): it is sent
 * again once the server may answer, and its answer said then. The server
 * answers one it took with the same request ID as it did (a page's); one it
 * can't tell from a new one (a row's, a database's) it finds gone, which
 * then is the deletion done with the first, ending it with no answer
 * (undefined). The wait goes until the server answers or the signal aborts:
 * the screen meanwhile says the deletion is under way (useDeletionUnderWay),
 * and the connection's notice that it is lost.
 */
export async function sendUntilAnswered<Answer>(send: () => Promise<Answer>, signal?: AbortSignal): Promise<Answer | undefined> {
  let unanswered = false;
  for (;;) {
    try {
      return await send();
    } catch (error) {
      if (signal?.aborted) throw error;
      if (unanswered && error instanceof LeafenApiError && error.status === 404) return undefined;
      if (!deletionUnanswered(error)) throw error;
    }
    unanswered = true;
    await serverMayAnswerAgain(signal, abortError);
  }
}

const deletePhases = ["discovering", "authorizing", "cleaning", "publishing", "completed"];

export async function drainPagePermanentDelete({
  pageId,
  requestId,
  request,
  signal,
}: {
  pageId: string;
  requestId: string;
  request: LifecycleRequest<PagePermanentDeleteResponse>;
  signal?: AbortSignal;
}) {
  let jobId = "";
  let previousRevision = 0;
  let previousDiscovered = 0;
  let previousAuthorized = 0;
  let previousCleaned = 0;
  let previousPhase = -1;
  for (;;) {
    assertNotAborted(signal);
    // Asked again with the same request ID, the server answers the deletion
    // it took (page_permanent_delete_storage.go).
    const response = await sendUntilAnswered(() => request({ requestId }, signal), signal);
    assertNotAborted(signal);
    if (!response) throw responseError();
    const phase = deletePhases.indexOf(response.phase);
    const progress = response.progress;
    if (
      !response.jobId
      || (jobId && response.jobId !== jobId)
      || response.rootPageId !== pageId
      || (response.status !== "pending" && response.status !== "completed")
      || phase < previousPhase
      || phase < 0
      || !nonnegativeInteger(progress.revision)
      || progress.revision <= previousRevision
      || !nonnegativeInteger(progress.discovered)
      || !nonnegativeInteger(progress.authorized)
      || !nonnegativeInteger(progress.cleaned)
      || progress.discovered < previousDiscovered
      || progress.authorized < previousAuthorized
      || progress.cleaned < previousCleaned
      || progress.authorized > progress.discovered
      || progress.cleaned > progress.authorized
      || response.counts.pages !== progress.discovered
      || (response.status === "completed") !== (response.phase === "completed")
      || typeof response.duplicate !== "boolean"
      || typeof response.alreadyDeleted !== "boolean"
    ) throw responseError();
    jobId = response.jobId;
    previousRevision = progress.revision;
    previousDiscovered = progress.discovered;
    previousAuthorized = progress.authorized;
    previousCleaned = progress.cleaned;
    previousPhase = phase;
    if (response.status === "completed") return response;
  }
}

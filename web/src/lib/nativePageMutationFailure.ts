import { LeafenTransportError } from "../apiTransport";
import { i18next } from "@/i18n";
import { workspaceMembershipErrorCodes } from "@/workspaceMembershipWire.generated";
import { isDeviceStoreOut } from "./deviceStoreLock";
import { heldBackRefusal, isPageBusyRefusal, movedAwayRefusal } from "./pageBusy";
import { heldBackText, laterChangeStandsText } from "./productErrorHeldMeaning";
import { productErrorMessage, productErrorPresentation, productLockRefusalReason, type ProductErrorContext } from "./productErrorPresentation";
import type { ProductStatusSink } from "./productStatus";
import { appToastStack } from "./productToast";
import { errorField } from "@/lib/errorField";
import { joinSentences } from "./sentenceGap";

/**
 * Whether a write that failed waits in the outbox for the server, the one
 * rule for every kind kept there (a page's structure, text, settings, a page
 * made here; a page's text since 2026-11-13, when one whose page was gone
 * waited for good under "connection lost"): when
 * it couldn't be reached, was busy or unavailable (502–504: its store locked,
 * a restart, a proxy), or signed the reader out, or the server was restored
 * from a backup since this device's copies (the write stays here until its
 * person lets the copies go — lib/dataEpoch.ts), or the page is held by an
 * operation for now (isPageBusyRefusal — it takes the write once done; not
 * one a move stuck on its way back holds, heldBackRefusal: that lasts a day
 * and more, and while one change to such a page waited, every change made
 * after it on this device, on any page, waited with it; nor one in a workspace
 * that moved to another server, movedAwayRefusal).
 * Not reached means no answer came: the request failed on its way, was
 * given up at the wait for its answer or by its signal, or its outcome is
 * not known (requestGivenUp) — and so does one this device's store failed,
 * which the server was never asked (isDeviceStoreOut): only the server's
 * answer and this device's own checks refuse a change (2026-12-13: the
 * browser closed the store's connection, and every change after it was
 * undone on the screen, the server never hearing of it).
 * Any other refusal is final, and the write is dropped and told — a page's
 * or a database's lock's 423 too, which stands until someone unlocks it (a
 * write kept while away from a page locked meanwhile was sent again every
 * two seconds, unsaid, and every change kept after it waited with it); a 500 too:
 * the server took that write and failed on it, and would again, while the
 * writes kept behind it waited with it (2026-11-07: one image resize the
 * server failed on held every later change on the device, a new page's
 * title among them, under "connection lost"); and a refusal of this
 * device's own, which has no status — a check of the outbox's that the
 * write doesn't meet (a RangeError of its bounds, which are the server's)
 * — as no wait changes it: it was kept past the store and went seconds
 * later, out of its turn (2026-12-13: a row's copy of 1,200 lines went
 * 2,149 ms after its press).
 */
export function graphWriteWaitsForServer(error: unknown): boolean {
  if (error instanceof LeafenTransportError || requestGivenUp(error) || isDeviceStoreOut(error)) return true;
  const status = errorField(error, "status");
  if (typeof status !== "number") return false;
  if (status === 409 && errorField(error, "code") === workspaceMembershipErrorCodes.dataEpochChanged) return true;
  return status === 401 || status === 408 || isPageBusyRefusal(error) && !heldBackRefusal(error) && !movedAwayRefusal(error) || status === 429 || status >= 502;
}

/**
 * A request with no answer for now: given up at the wait for its answer
 * ("TimeoutError") or by its
 * signal ("AbortError"), or a write whose outcome isn't known (apiTransport.ts
 * marks it writeUncertain) — the server may still take it.
 */
function requestGivenUp(error: unknown): boolean {
  const name = errorField(error, "name");
  return name === "TimeoutError" || name === "AbortError" || errorField(error, "writeUncertain") === true;
}

/**
 * What is said of a change kept on this device that the server refused for
 * good, dropped from it with no writer there to hear: what the outbox did and
 * why the server refused (2026-11-13: one whose page was gone kept saying
 * "connection lost" instead). One the same was changed after elsewhere
 * wasn't refused for anything wrong with it: what stands is said, in the
 * words of its page's own notice.
 */
export function keptChangeRefusedMessage(error: unknown): string {
  return laterChangeStandsText(error)
    || joinSentences([i18next.t("syncStatusBadge:keptChangeRefused"), heldBackText(error) || productErrorPresentation(error, "contentGraph.update").cause]);
}

/**
 * Why what holds a page till someone or something lets it go refused a change
 * kept here (`written`): a lock, or a move stuck on its way back; "" for any
 * other failure. What was written goes with it and is said once, to copy
 * (refusedEditsNotice.ts) — but a form's, which the hold leaves with its
 * draft (formDraftsRefused.ts). One of a workspace moved to another server is
 * told with the page's text (pageGoneNotice.ts).
 */
export function keptChangeHeldOffReason(error: unknown, written: unknown): string {
  if (movedAwayRefusal(error)) return "";
  return productLockRefusalReason(error) || (errorField(written, "formSave") ? "" : heldBackText(error));
}

/**
 * Where a kept change's refusal is said: the sink given, but one a later
 * change of the same elsewhere overtook stays on screen until it is closed.
 * It comes as the server is reached again, often while nobody is at the
 * screen, and nothing else shows the change went: text let go is told until
 * closed too (refusedEditsNotice.ts).
 */
export function keptChangeRefusalSink(say: ProductStatusSink, error: unknown): ProductStatusSink {
  const stack = laterChangeStandsText(error) ? appToastStack() : null;
  return stack ? (message, tone) => { if (message) stack.notify(message, tone ?? "error", undefined, undefined, undefined, undefined, true); } : say;
}

/** What is said of a page's change that failed, in the words of what it was doing (`context`). */
export function nativePageMutationFailure(
  error: unknown,
  context: ProductErrorContext,
): string {
  return productErrorMessage(error, context);
}

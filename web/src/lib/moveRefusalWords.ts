import { i18next } from "@/i18n";
import { errorField } from "@/lib/errorField";
import { isPageBusyRefusal, pageBusyNoticeKey } from "@/lib/pageBusy";
import { productRefusalReason } from "@/lib/productErrorPresentation";
import { undoPartWords, undoPlaceSaid } from "@/lib/undoSplitWords";
import type { UndoHoldSplit } from "@/undoHoldApi";

/**
 * What a refused move or copy says, on every screen that sends something
 * somewhere — the move windows, "페이지 위치:", a row's "옮기기", the
 * sidebar's drops, a move to another workspace: why the server refused, as
 * its screens say a reason one can act on (a place one may only view or
 * comment on, a lock, another workspace, a database's page without full
 * access to it, what holds the page now: a copy, files being imported into
 * it), or `failed`, the screen's own words, when it named none.
 * One that couldn't all be taken back (blockMoveService.ts) says what is
 * still where it went: "couldn't move" alone has it all back where it stood.
 */
export function moveRefusalWords(error: unknown, failed: string): string {
  const split = moveLeftSplit(error);
  if (split) {
    return i18next.t(split.copy ? "topBar:splitBand.copyStopped" : "topBar:splitBand.moveStopped",
      { ...undoPlaceSaid(i18next.t, split.away), parts: undoPartWords(i18next.t, split.awayParts) });
  }
  const holds = isPageBusyRefusal(error) ? errorField(error, "causeKey") : null;
  if (typeof holds === "string" && holds) return i18next.t(pageBusyNoticeKey(holds));
  // One kept on this device and refused as it went at last carries why as its cause (keptChangeWent.ts), in the words the
  // outbox says it with.
  return productRefusalReason(error, "contentGraph.update") || productRefusalReason(errorField(error, "cause"), "contentGraph.update") || failed;
}

/** What a failed move or copy left where it went, when it couldn't all be taken back. */
function moveLeftSplit(error: unknown): UndoHoldSplit | null {
  const split = typeof error === "object" && error !== null && "split" in error ? error.split as UndoHoldSplit | undefined : undefined;
  return split?.awayParts?.length ? split : null;
}

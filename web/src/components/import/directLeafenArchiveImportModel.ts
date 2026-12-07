import { i18next } from "@/i18n";
import { countText } from "@/lib/i18n";
import { isDiagnosticReference } from "@/lib/diagnosticTrace";
import { productErrorCause, productErrorReceiptPresentation } from "@/lib/productErrorPresentation";
import {
  workspaceImportBatchItemStates,
  workspaceImportFormats,
  workspaceImportPhases,
  workspaceImportStatuses,
  type WorkspaceImportBatchItem,
  type WorkspaceImportJob,
} from "@/workspaceImportWire.generated";

export const LEAFEN_ARCHIVE_ACCEPT = ".leafen.zip,application/vnd.leafen.archive+zip,application/zip";
export const LEGACY_JSON_READ_BOUNDS = {
  maxJsonBytes: 4 * 1024 * 1024,
  parser: {
    maxTextCharacters: 4 * 1024 * 1024,
  },
} as const;

export function workspaceImportIsTerminal(status: WorkspaceImportJob["status"]) {
  return status === workspaceImportStatuses.completed
    || status === workspaceImportStatuses.cancelled
    || status === workspaceImportStatuses.failed;
}

export function workspaceImportIsCancellable(job: WorkspaceImportJob) {
  return job.phase !== workspaceImportPhases.publishCleanup
    && (job.status === workspaceImportStatuses.queued
      || job.status === workspaceImportStatuses.running);
}

/** A job's count of items, or that it is getting ready while it has not
 * counted them yet, or nothing for one that ended before it counted any:
 * "0 / 0 items" said nothing true of a job just begun or refused. A
 * Leafen bundle says its pages, as the export that made it said them, and
 * its bar alone the steps of putting them in (2026-11-13: "112 / 112 항목"
 * for a bundle exported as "항목 81개"). */
export function workspaceImportJobItems(job: WorkspaceImportJob) {
  if (job.pageCount) return i18next.t("importDialog:job.pages", { count: job.pageCount });
  if (job.totalItems <= 0) return workspaceImportIsTerminal(job.status) ? "" : i18next.t("importDialog:preparingImport");
  return i18next.t("importDialog:job.items", { count: job.totalItems, processed: countText(job.processedItems), total: countText(job.totalItems) });
}

export function workspaceImportJobHeading(job: WorkspaceImportJob) {
  const heading = (key: string) => i18next.t(`importDialog:job.${key}`);
  if (job.status === workspaceImportStatuses.completed) return heading("completed");
  if (job.status === workspaceImportStatuses.cancelled) return heading("cancelled");
  if (job.status === workspaceImportStatuses.failed) return heading("failed");
  if (job.status === workspaceImportStatuses.cancelling) return heading("cancelling");
  if (
    job.phase === workspaceImportPhases.cleanup
    || job.phase === workspaceImportPhases.publishCleanup
  ) return heading("cleaningUp");
  return heading("running");
}

/**
 * How an import that ended ended, as every screen says it: a batch of files
 * the server ran to its end with none of them in failed, as its window says
 * ("가져오기에 실패했습니다") and as Notion's "완료됨" shows such an import
 * (2026-11-21: a broken Word file alone read "완료 · 0 / 1 항목" there).
 * Null while it goes on.
 */
export function workspaceImportEndedAs(job: WorkspaceImportJob): "completed" | "failed" | "cancelled" | null {
  if (!workspaceImportIsTerminal(job.status)) return null;
  if (job.status === workspaceImportStatuses.completed && job.format === workspaceImportFormats.fileBatch
    && job.totalItems > 0 && job.processedItems === 0) return "failed";
  return job.status === workspaceImportStatuses.completed ? "completed"
    : job.status === workspaceImportStatuses.cancelled ? "cancelled" : "failed";
}

/**
 * How many of a batch of files that ended with some of them in didn't come
 * in: every screen saying how it ended says so, with why, never that it
 * succeeded (2026-12-06: 94 of 600 in and the other 506 failed as in the
 * trash read "파일 가져오기에 성공했습니다", here and in "완료됨"). One that
 * failed on the way, as when the page its files go into was deleted for good,
 * says it the same way, its own reason as why (workspaceImportBatchShortfallWhy).
 * 0 for one with all or none of them in, or one cancelled or still going.
 */
export function workspaceImportBatchShortfall(job: WorkspaceImportJob) {
  const ended = job.status === workspaceImportStatuses.completed || job.status === workspaceImportStatuses.failed;
  return job.format === workspaceImportFormats.fileBatch && ended && job.processedItems > 0
    ? Math.max(0, job.totalItems - job.processedItems) : 0;
}

/**
 * Why a batch's shortfall: the batch's own refusal where it failed on the
 * way, else the reason most of its files that failed give
 * (workspaceImportBatchFailedNote).
 */
export function workspaceImportBatchShortfallWhy(job: WorkspaceImportJob, itemNote: string) {
  return (job.status === workspaceImportStatuses.failed ? workspaceImportFailure(job)?.message : "") || itemNote;
}

/**
 * Why one file of a batch ended unfinished, as the batch's rows say it: the
 * words it was sent with (a file that could not be read), or its refusal's
 * reason; "" when there is none. The reason is what its stored code means,
 * read again on every draw of the rows, the end window and "완료됨", so it is
 * not logged as a failure of its own: the server ended the file, and a batch
 * whose page went to the trash on the way logged one line per file at every
 * draw, thousands in all.
 */
export function workspaceImportBatchItemNote(item: Pick<WorkspaceImportBatchItem, "errorCode" | "message">) {
  return item.message || (item.errorCode ? productErrorCause(item.errorCode, "workspaceImport.job", 500) : "");
}

/**
 * Why a batch's files didn't come in, as its rows say it: the reason most of
 * them give, which its log page lists first (the first met of those as
 * many); "" when none says why.
 */
export function workspaceImportBatchFailedNote(items: readonly WorkspaceImportBatchItem[]) {
  const counts = new Map<string, number>();
  let most = "";
  for (const item of items) {
    const note = item.state === workspaceImportBatchItemStates.failed ? workspaceImportBatchItemNote(item) : "";
    if (!note) continue;
    counts.set(note, (counts.get(note) ?? 0) + 1);
    if (counts.get(note)! > (counts.get(most) ?? 0)) most = note;
  }
  return most;
}

/**
 * What an end that left some of a batch's files out says in place of
 * "succeeded": how many of how many didn't come in, and why
 * (workspaceImportBatchShortfall).
 */
export function workspaceImportBatchShortfallText(job: WorkspaceImportJob, why: string) {
  const said = i18next.t("importDialog:batch.someFailed", {
    count: workspaceImportBatchShortfall(job), failed: countText(workspaceImportBatchShortfall(job)), total: countText(job.totalItems),
  });
  return why ? `${said} ${why}` : said;
}

// The reference a failed import the server ended without one of its own is
// said under, by import and code: logged the first time its failure is said,
// then said again under it, as its window, its progress and "완료됨" say it
// on every draw (each draw logged it anew, under a new reference).
const toldImportFailures = new Map<string, string>();

/** Why an import failed and what to do, under the server's reference or the one its first saying logged. */
export function workspaceImportFailure(job: WorkspaceImportJob) {
  if (!job.errorCode) return null;
  const told = `${job.id}:${job.errorCode}`;
  const presentation = productErrorReceiptPresentation({
    code: job.errorCode,
    reference: isDiagnosticReference(job.diagnosticReference) ? job.diagnosticReference : toldImportFailures.get(told) ?? null,
    status: 500,
  }, "workspaceImport.job");
  if (!isDiagnosticReference(job.diagnosticReference) && isDiagnosticReference(presentation.reference)) {
    toldImportFailures.set(told, presentation.reference);
  }
  return presentation;
}

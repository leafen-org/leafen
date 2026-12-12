import type { WorkspaceImportJob } from "@/workspaceImportWire.generated";
import {
  workspaceImportBatchFailedNote, workspaceImportBatchShortfall, workspaceImportBatchShortfallText, workspaceImportBatchShortfallWhy,
  workspaceImportFailure,
} from "./directLeafenArchiveImportModel";
import historyStyles from "./ImportHistory.module.css";

/**
 * Why a finished import in "완료됨" failed and what to do, under its status,
 * as its window said it: the import's own refusal, or for a batch whose files
 * all failed on their own, the reason most of them give, as its end window
 * names it (2026-11-21: a broken Word file alone said only its count here) —
 * counted by the server over all its rows and given with the job, so the
 * line reads none of them (workspaceImportBatchFailedNote).
 * A batch that ended with only some of its files in says how many didn't
 * come in and why, as its window does (workspaceImportBatchShortfall).
 * Nothing when no reason is known.
 */
export function ImportFailureLine({ job }: { job: WorkspaceImportJob }) {
  const shortfall = workspaceImportBatchShortfall(job) > 0;
  // A batch that failed with some of its files in says how many didn't, its refusal as why.
  const own = shortfall ? "" : workspaceImportFailure(job)?.message ?? "";
  const itemNote = workspaceImportBatchFailedNote(job);
  const message = own || (shortfall ? workspaceImportBatchShortfallText(job, workspaceImportBatchShortfallWhy(job, itemNote)) : itemNote);
  if (!message) return null;
  return (
    <span className={historyStyles.details}>
      <small data-import-history-failure={job.errorCode || (shortfall ? "some-files" : "files")}>{message}</small>
    </span>
  );
}

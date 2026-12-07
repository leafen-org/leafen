import { useEffect, useState } from "react";
import { api } from "@/api";
import type { Session } from "@/types";
import {
  workspaceImportFormats,
  type WorkspaceImportBatchItem,
  type WorkspaceImportJob,
} from "@/workspaceImportWire.generated";
import {
  workspaceImportBatchFailedNote, workspaceImportBatchShortfall, workspaceImportBatchShortfallText, workspaceImportBatchShortfallWhy,
  workspaceImportFailure,
} from "./directLeafenArchiveImportModel";
import historyStyles from "./ImportHistory.module.css";

// How many windows of a batch's rows are read for why its files failed.
const ITEM_READS = 20;

/**
 * Why a finished import in "완료됨" failed and what to do, under its status,
 * as its window said it: the import's own refusal, or for a batch whose files
 * all failed on their own, the reason most of them give, as its end window
 * names it (2026-11-21: a broken Word file alone said only its count here).
 * A batch that ended with only some of its files in says how many didn't
 * come in and why, as its window does (workspaceImportBatchShortfall).
 * Nothing when no reason is known.
 */
export function ImportFailureLine({ job, session, workspaceId }: { job: WorkspaceImportJob; session: Session; workspaceId: string }) {
  const shortfall = workspaceImportBatchShortfall(job) > 0;
  // A batch that failed with some of its files in says how many didn't, its refusal as why.
  const own = shortfall ? "" : workspaceImportFailure(job)?.message ?? "";
  const [itemNote, setItemNote] = useState("");
  const why = shortfall ? workspaceImportBatchShortfallWhy(job, "") : "";
  const readsItems = !own && !why && job.format === workspaceImportFormats.fileBatch;
  useEffect(() => {
    if (!readsItems) return;
    const controller = new AbortController();
    void (async () => {
      // All of its rows, the ones that came in perhaps first, for the reason
      // most of the others give, up to a bound.
      const rows: WorkspaceImportBatchItem[] = [];
      for (let after = -1, read = 0; read < ITEM_READS; read += 1) {
        const list = await api.workspaceImportBatchItems(session, workspaceId, job.id, { after, signal: controller.signal });
        rows.push(...list.items);
        if (!list.hasMore || list.items.length === 0) break;
        after = list.items[list.items.length - 1]!.position;
      }
      setItemNote(workspaceImportBatchFailedNote(rows));
    })()
      // Its status says it failed; the reason is what is left out.
      .catch(() => undefined);
    return () => controller.abort();
  }, [job.id, readsItems, session, workspaceId]);
  const message = own || (shortfall ? workspaceImportBatchShortfallText(job, why || itemNote) : itemNote);
  if (!message) return null;
  return (
    <span className={historyStyles.details}>
      <small data-import-history-failure={job.errorCode || (shortfall ? "some-files" : "files")}>{message}</small>
    </span>
  );
}

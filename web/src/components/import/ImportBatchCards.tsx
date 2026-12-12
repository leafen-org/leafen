import { useEffect, useState } from "react";
import { api } from "@/api";
import { LeafenApiError } from "@/apiTransport";
import { finishImportBatch, keptImportBatches, type KeptImportBatch } from "@/lib/importBatchMemory";
import type { Session } from "@/types";
import {
  workspaceImportFormats,
  workspaceImportPhases,
  workspaceImportStatuses,
  type WorkspaceImportJob,
} from "@/workspaceImportWire.generated";
import { workspaceImportIsTerminal } from "./directLeafenArchiveImportModel";
import { ImportBatchUnfinished } from "./ImportBatchUnfinished";

type Stopped = {
  key: string;
  names: string[];
  fileCount: number;
  total: number;
  done: number;
  /** The files were still being sent, so nothing was made of them yet. */
  sending: boolean;
};

const allIn = (job: WorkspaceImportJob) => job.status === workspaceImportStatuses.completed && job.processedItems >= job.totalItems;

/**
 * What "둘러보기" says when it opens about the batches cut short: for files a
 * reload, a closed tab, a failure or a cancel stopped before they were all
 * in, how far they got and how to go on (ImportBatchUnfinished). The batches
 * the server is carrying out, from this browser or another and whether or
 * not anyone stayed, are under "N개 진행 중" (ImportHistory); one that
 * completed is in "완료됨" alone.
 */
export function ImportBatchCards({ session, workspaceId }: {
  session: Session;
  workspaceId: string;
}) {
  const [stopped, setStopped] = useState<Stopped[]>([]);

  useEffect(() => {
    const controller = new AbortController();
    const signal = controller.signal;
    const fromMemory = (kept: KeptImportBatch, done: number, sending: boolean): Stopped => ({
      key: kept.key, names: kept.names, fileCount: kept.fileCount, total: kept.total, done, sending,
    });
    void (async () => {
      const listed = await api.workspaceImports(session, workspaceId, { signal }).then((list) => list.jobs, () => [] as WorkspaceImportJob[]);
      const batches = new Map(listed.filter((job) => job.format === workspaceImportFormats.fileBatch).map((job) => [job.id, job]));
      const cut: Stopped[] = [];
      for (const kept of keptImportBatches(workspaceId)) {
        if (!kept.jobId) {
          cut.push(fromMemory(kept, 0, true));
          continue;
        }
        let job = batches.get(kept.jobId);
        if (!job) {
          try {
            job = await api.workspaceImportJob(session, workspaceId, kept.jobId, { signal });
          } catch (caught) {
            if (signal.aborted) return;
            // The server no longer has it; files sent or not, nothing waits.
            if (caught instanceof LeafenApiError && caught.status === 404) finishImportBatch(kept.key);
            else cut.push(fromMemory(kept, 0, true));
            continue;
          }
        }
        // The line promises going on only while the same files would
        // (resumable): not once the pages they go into are in the trash or
        // deleted for good, while its memory stays for one restored.
        if (job.phase === workspaceImportPhases.batchUpload) {
          if (job.resumable) cut.push(fromMemory(kept, job.processedItems, true));
        } else if (!workspaceImportIsTerminal(job.status)) continue;
        // One that completed is in "완료됨" alone: all in, it is
        // forgotten; else the same files chosen again bring in the rest.
        else if (allIn(job)) finishImportBatch(kept.key);
        else if (job.status !== workspaceImportStatuses.completed && job.resumable) cut.push(fromMemory(kept, job.processedItems, false));
      }
      if (signal.aborted) return;
      setStopped(cut);
    })();
    return () => controller.abort();
  }, [session, workspaceId]);

  return <>{stopped.map((batch) => <ImportBatchUnfinished key={batch.key} kept={batch} done={batch.done} sending={batch.sending} />)}</>;
}

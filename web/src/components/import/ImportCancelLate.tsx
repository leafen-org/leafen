import { useTranslation } from "react-i18next";
import { jobCancelLateText, workspaceImportCancelKind, workspaceImportCancelState } from "@/lib/jobCancelLate";
import type { WorkspaceImportJob } from "../../workspaceImportWire.generated";

/** A file or Markdown import in its last step, which is let finish: why it
 *  can't be canceled now, how long it still takes and what to do once it is
 *  done, where its cancel button was (jobCancelLate.ts); nothing otherwise. */
export function WorkspaceImportCancelLate({ job, className }: { job: WorkspaceImportJob; className?: string }) {
  const { t } = useTranslation("common");
  const late = workspaceImportCancelState(job);
  if (!late?.finishing) return null;
  return <small className={className} role="status" data-job-cancel-late="finishing">{jobCancelLateText(t, workspaceImportCancelKind(job), late)}</small>;
}

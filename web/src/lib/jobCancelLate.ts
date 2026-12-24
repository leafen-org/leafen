import type { TFunction } from "i18next";
import { administratorErrorCodes } from "@/administratorWire.generated";
import { durableJobErrorCodes } from "@/durableJobWire.generated";
import { nativeNotionImportStatuses, type NativeNotionImportJob } from "@/notionImportWire.generated";
import {
  workspaceImportErrorCodes, workspaceImportFormats, workspaceImportPhases, workspaceImportStatuses, type WorkspaceImportJob,
} from "@/workspaceImportWire.generated";
import { errorField } from "@/lib/errorField";
import { joinSentences, lengthOf } from "./sentenceGap";

/**
 * A cancel that comes too late, said one way wherever a job's cancel is
 * pressed — an import's, a Notion import's, an export's, a backup's — as
 * the server says it (job_cancel_refusal.go): why it can't be stopped now,
 * about how long it still takes, and what to do once it is done. Too late is
 * a job in its last step, which is never cut part way so what it brought
 * isn't left half set up, or a job that ended before the press. The
 * buttons that can't stop a job in its last step say this in their place,
 * rather than going away or standing greyed with no word why; a press that
 * meets the server's refusal says it too, rather than nothing.
 */

/** What the job is, which says what it brought and where to take it back. */
export type JobCancelKind =
  /** A Notion import: its top pages, or the changes imported again. */
  | "notionImport"
  /** A file or Markdown import that made its own page. */
  | "import"
  /** Markdown put into a page that was there: its version history. */
  | "importInto"
  /** Rows a CSV joined to a database. */
  | "rowsInto"
  | "export"
  | "backup";

/** How the job stands: in its last step, with the minutes its progress
 *  reckons left (0 a few moments, undefined unknown), or ended. */
export type JobCancelState =
  | { finishing: true; minutesLeft?: number }
  | { finishing: false; ended: string };

const LATE_CODES = new Set<string>([
  durableJobErrorCodes.cancelUnavailable,
  workspaceImportErrorCodes.stateInvalid,
  administratorErrorCodes.backupCancelUnavailable,
]);

/** Whether a cancel's failure is the server's "too late" (a 409 under a
 *  cancel's own code), which the screen says as jobCancelLateText. */
export function isJobCancelTooLate(error: unknown): boolean {
  const code = errorField(error, "code");
  return errorField(error, "status") === 409 && typeof code === "string" && LATE_CODES.has(code);
}

/** A time in minutes, in hours and minutes past an hour. */
function minutesText(t: TFunction, minutes: number): string {
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  return lengthOf([hours ? t("common:jobCancelLate.hours", { count: hours }) : "",
    rest ? t("common:jobCancelLate.minutes", { count: rest }) : ""]);
}

/** The words of a cancel that came too late: why, how long, what then. */
export function jobCancelLateText(t: TFunction, kind: JobCancelKind, state: JobCancelState): string {
  if (!state.finishing) {
    const ended = ["completed", "failed", "canceled", "cancelled"].includes(state.ended) ? state.ended.replace("cancelled", "canceled") : "other";
    const words = [t(`common:jobCancelLate.ended.${ended}`)];
    if (ended === "completed") words.push(t(`common:jobCancelLate.endedAfter.${kind}`));
    return joinSentences(words);
  }
  const left = state.minutesLeft === undefined ? t("common:jobCancelLate.leftUnknown")
    : state.minutesLeft <= 0 ? t("common:jobCancelLate.leftSoon")
      : t("common:jobCancelLate.leftAbout", { time: minutesText(t, state.minutesLeft) });
  return joinSentences([t(`common:jobCancelLate.finishing.${kind}`), left, t(`common:jobCancelLate.after.${kind}`)]);
}

/** A file or Markdown import's kind, by where it put what it brought. */
export function workspaceImportCancelKind(job: { into?: "page" | "database" }): JobCancelKind {
  return job.into === "page" ? "importInto" : job.into === "database" ? "rowsInto" : "import";
}

/** How a file or Markdown import stands for its cancel: finishing in its
 *  publish cleanup — a moment, but a moved workspace's, whose history and
 *  access go in then —, ended once it ended; null while it can be canceled. */
export function workspaceImportCancelState(job: WorkspaceImportJob): JobCancelState | null {
  if (job.status === workspaceImportStatuses.completed || job.status === workspaceImportStatuses.failed
    || job.status === workspaceImportStatuses.cancelled) return { finishing: false, ended: job.status };
  if (job.phase !== workspaceImportPhases.publishCleanup || job.status === workspaceImportStatuses.cancelling) return null;
  return { finishing: true, minutesLeft: job.format === workspaceImportFormats.nativeArchiveV2 ? undefined : 0 };
}

/** How a Notion import stands for its cancel: finishing once its pages show,
 *  with the time its progress reckons left, ended once it ended; null while
 *  it can be canceled (or its comments stopped). */
export function notionImportCancelState(job: NativeNotionImportJob): JobCancelState | null {
  if (job.canCancel) return null;
  if (job.status !== nativeNotionImportStatuses.queued && job.status !== nativeNotionImportStatuses.running) {
    return { finishing: false, ended: job.status };
  }
  const left = job.progress?.minutesLeft ?? 0;
  return { finishing: true, minutesLeft: left > 0 ? left : undefined };
}

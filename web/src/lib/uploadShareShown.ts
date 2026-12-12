import type { UploadProgress } from "./storage";

/**
 * A workspace file upload as a progress bar shows it: how far once the
 * server confirmed bytes of it (UploadProgress.percent), and moving with no
 * share said until then. A file that goes up in one request tells nothing
 * of how far it got until it ends, and a share that stood still read as an
 * upload that had stopped (2026-12-10: "업로드 중 5%" the whole ten seconds a
 * picture took on a slow link, then done).
 */
export function uploadBarProgress(progress: Pick<UploadProgress, "phase" | "percent">): { phase: "preparing" | "uploading"; percent: number } {
  return { phase: progress.phase === "preparing" || progress.percent <= 0 ? "preparing" : "uploading", percent: progress.percent };
}

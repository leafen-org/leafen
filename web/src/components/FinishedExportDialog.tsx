"use client";

import { useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { Session } from "@/types";
import type { WorkspaceExportJob } from "@/workspaceExportWire.generated";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { useProductToast } from "@/lib/productToast";
import { downloadWorkspaceExportToBrowser } from "@/lib/workspaceExportDownload";
import { workspaceExportService } from "@/lib/workspaceExportService";
import { saveFinishedExport } from "./nativeExport";
import { ExportJobCard, ExportJobCardLoading } from "./ExportJobCard";
import {
  workspaceExportEndedOutside,
  workspaceExportFailureMessage,
  workspaceExportJobCanRetry,
  workspaceExportJobIsActive,
} from "./workspaceExportDialogModel";
import dialogStyles from "./PageExportDialog.module.css";

/** The name an export of a page or a database takes its file's name from: what it holds, as it is called now. */
async function exportedTitle(session: Session, job: WorkspaceExportJob) {
  const target = job.scope.targetId;
  const read = job.scope.kind === "database"
    ? api.readDataSourceMentionPreview(session, target).then((preview) => preview.title)
    : api.readPagePreview(session, target).then((preview) => preview.title);
  // Unread, it is named as an untitled one is.
  return read.catch(() => "");
}

/**
 * An export that ended away from its window, as its inbox notice opens it:
 * the export's card as the export window shows it, with its file to
 * download — or, stopped, why, and a retry where one helps. It reads as
 * a mailed link leads to the file, in the export window's look.
 */
export function FinishedExportDialog({ session, workspaceId, workspaceName, jobId, onClose }: {
  session: Session;
  workspaceId: string;
  workspaceName?: string;
  jobId: string;
  onClose: () => void;
}) {
  const { t } = useTranslation(["sidebar", "common", "pageExport"]);
  const { notify } = useProductToast();
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const [job, setJob] = useState<WorkspaceExportJob | null>(null);
  const [error, setError] = useState("");
  const [action, setAction] = useState<"download" | "retry" | null>(null);
  const busy = action !== null;
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: () => { if (!busy) onClose(); },
    initialFocus: "first",
  });

  useEffect(() => {
    const controller = new AbortController();
    workspaceExportService.exact(session, workspaceId, jobId).then(({ job: read }) => {
      if (controller.signal.aborted) return;
      setJob(read);
      // One still being made is waited for here, as its window waits.
      if (!workspaceExportJobIsActive(read)) return;
      return workspaceExportService.wait(session, workspaceId, read, { signal: controller.signal, onProgress: setJob })
        .then((ended) => { if (!controller.signal.aborted) setJob(ended); });
    }).catch((cause) => {
      if (!controller.signal.aborted) setError(workspaceExportFailureMessage(cause, "status"));
    });
    return () => controller.abort();
  }, [jobId, session, workspaceId]);

  async function download() {
    if (!job || job.status !== "completed" || busy) return;
    setAction("download");
    setError("");
    try {
      const saved = job.scope.kind === "workspace"
        ? await downloadWorkspaceExportToBrowser({ session, workspaceId, workspaceName, jobId: job.id, format: job.format })
        : await saveFinishedExport(session, job, await exportedTitle(session, job));
      if (saved !== "saved") return;
      // It closes saying the file came down, as the export window does.
      notify(t("pageExport:exported"), "success");
      onClose();
    } catch (cause) {
      if (!(cause instanceof DOMException && cause.name === "AbortError")) setError(workspaceExportFailureMessage(cause, "download"));
    } finally {
      setAction(null);
    }
  }

  // An archive that leads to databases outside its page is made anew with them.
  const together = workspaceExportEndedOutside(job) && job?.canIncludeOutside === true;

  async function retry() {
    if (!job || busy) return;
    setAction("retry");
    setError("");
    try {
      const restarted = (together
        ? await workspaceExportService.start(session, { workspaceId, format: job.format, scope: job.scope,
          options: { includeFiles: true, includeLinkedDatabases: true } })
        : await workspaceExportService.retry(session, workspaceId, job.id)).job;
      setJob(restarted);
      await workspaceExportService.wait(session, workspaceId, restarted, { onProgress: setJob }).then(setJob);
    } catch (cause) {
      setError(workspaceExportFailureMessage(cause, "retry"));
    } finally {
      setAction(null);
    }
  }

  const dialog = (
    <div ref={overlayRef} className={dialogStyles.overlay} style={{ zIndex }}>
      <Backdrop className={dialogStyles.backdrop} onClick={() => { if (!busy) onClose(); }} disabled={busy} />
      <section ref={dialogRef} className={dialogStyles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId}
        aria-busy={!job || busy || undefined} data-finished-export-dialog>
        <h2 id={titleId} className={dialogStyles.title}>{t("pageExport:title")}</h2>
        <div className={dialogStyles.body}>
          {/* Its export's place shows at once, the export once read. */}
          {job ? <ExportJobCard job={job} /> : error ? null : <ExportJobCardLoading />}
          {error ? <p className={dialogStyles.error} role="alert">{error}</p> : null}
        </div>
        <footer className={dialogStyles.footer}>
          <button type="button" className={dialogStyles.secondary} onClick={onClose} disabled={busy}>
            {t("common:actions.close")}
          </button>
          {together ? (
            <button type="button" className={dialogStyles.primary} onClick={() => void retry()} disabled={busy}>
              {t("pageExport:exportTogether")}
            </button>
          ) : null}
          {job && workspaceExportJobCanRetry(job) ? (
            <button type="button" className={dialogStyles.secondary} onClick={() => void retry()} disabled={busy}>
              {action === "retry" ? t("sidebar:workspaceExportRetrying") : t("sidebar:workspaceExportRetry")}
            </button>
          ) : null}
          {job?.status === "completed" ? (
            <button type="button" className={dialogStyles.primary} onClick={() => void download()} disabled={busy}>
              {action === "download" ? t("sidebar:workspaceExportDownloading") : t("sidebar:workspaceExportDownload")}
            </button>
          ) : null}
        </footer>
      </section>
    </div>
  );
  return createPortal(dialog, document.body);
}

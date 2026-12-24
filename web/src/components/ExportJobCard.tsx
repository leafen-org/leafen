"use client";

import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import type { WorkspaceExportFormat, WorkspaceExportJob } from "@/workspaceExportWire.generated";
import {
  formatWorkspaceExportBytes,
  workspaceExportEndedOutside,
  workspaceExportJobFailure,
  workspaceExportJobIsActive,
} from "./workspaceExportDialogModel";
import type { PageExportFormat } from "./PageExportDialog";
import { outsideDatabaseNames, pageExportOutsideWords } from "./pageExportFailure";
import { FilePagesLeftOut } from "./FilePagesLeftOut";
import styles from "./WorkspaceExportDialog.module.css";

/** The export window's name for the format a job writes: a PDF's printable pages are its PDF, every archive Leafen's. */
export function exportJobFormatName(format: WorkspaceExportFormat): PageExportFormat {
  if (format === "html" || format === "markdown_csv") return format;
  return format === "print_html" ? "pdf" : "leafen_archive";
}

/**
 * The card's place while its export is read: a window opened by its notice
 * draws at the press, with this where the export will show, and the export a
 * round trip later (the card alone came 200–500 ms after the press on a slow
 * server, and the window stood empty until then).
 */
export function ExportJobCardLoading() {
  const { t } = useTranslation(["sidebar"]);
  return (
    <section className={`${styles.job} ${styles.jobLoading}`} aria-label={t("sidebar:workspaceExportCurrentJob")}
      aria-busy="true" data-export-job-loading>
      <span />
      <span />
    </section>
  );
}

/**
 * An export under way, done or stopped, as its window shows it: its format
 * and state, the stage it is at, its size in pages and bytes, what it left
 * out and, stopped, why.
 */
export function ExportJobCard({ job }: { job: WorkspaceExportJob }) {
  const { t } = useTranslation(["sidebar", "pageExport", "common"]);
  const active = workspaceExportJobIsActive(job);
  const statusLabel = t(`sidebar:workspaceExportStatus.${job.status}`);
  const failure = useMemo(() => workspaceExportJobFailure(job), [job]);
  // Its size is said in pages — its pages and database pages, as the card of
  // the import that takes it in says them — not in the parts it is written
  // in (2026-11-13: "항목 77개", then 81, and "112 / 112 항목" on import).
  const progressDetails = [
    job.pageCount ? t("sidebar:workspaceExportPages", { count: job.pageCount }) : "",
    formatWorkspaceExportBytes(job.artifactBytes),
  ].filter(Boolean).join(" · ");
  return (
    <section className={styles.job} aria-label={t("sidebar:workspaceExportCurrentJob")} data-workspace-export-job={job.status}>
      <div className={styles.jobHeading}>
        <strong>{t(`pageExport:formats.${exportJobFormatName(job.format)}`)}</strong>
        <span data-status={job.status}>{statusLabel}</span>
      </div>
      {active ? <p>{t(`sidebar:workspaceExportPhase_${job.phase}`, { defaultValue: statusLabel })}</p> : null}
      {progressDetails ? <p>{progressDetails}</p> : null}
      {job.omittedPageCount ? (
        <p>{t("sidebar:workspaceExportOmittedPages", { count: job.omittedPageCount })}</p>
      ) : null}
      {job.omittedFileCount ? (
        <>
          <p data-workspace-export-omitted-files>{t("sidebar:workspaceExportOmittedFiles", { count: job.omittedFileCount })}</p>
          {job.omittedFilePages?.length ? <p><FilePagesLeftOut pages={job.omittedFilePages} /></p> : null}
        </>
      ) : null}
      {workspaceExportEndedOutside(job) ? (
        <div role="alert">
          <p>{job.canIncludeOutside ? pageExportOutsideWords(outsideDatabaseNames(job.outsideDatabases, t), t) : t("pageExport:linkOutside")}</p>
        </div>
      ) : failure ? (
        <div role="alert">
          <p>{failure.cause} {failure.nextAction}</p>
          {failure.referenceShown ? <small>{failure.referenceLabel}: {failure.reference}</small> : null}
        </div>
      ) : null}
    </section>
  );
}

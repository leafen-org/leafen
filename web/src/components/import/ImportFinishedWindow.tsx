import { fileNameInLine } from "../../../../shared-web/src/fileNames";
import { useId, useRef } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { ArrowRight, CheckIcon, CodeIcon, FileText, PdfFileIcon, RoundCloseIcon, TableIcon, WordDocumentIcon, X } from "@/icons/leafen";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import doneStyles from "./ImportOutcome.module.css";
import finishedStyles from "./ImportFinishedWindow.module.css";
import styles from "./ImportKindWindow.module.css";
import { listed } from "@/lib/sentenceGap";
import { workspaceImportLeftOutWhats, type WorkspaceImportJob } from "@/workspaceImportWire.generated";
import { ImportEnded, ImportLeftOutKinds } from "./ImportLeftOutKinds";

/** The kind's mark the windows begin with: its files' own kind, or a page. */
function KindMark({ names }: { names?: readonly string[] }) {
  const kinds = new Set((names ?? []).map((name) => /\.([^.]+)$/.exec(name.toLowerCase())?.[1] ?? ""));
  const kind = kinds.size === 1 ? [...kinds][0] : "";
  if (kind === "pdf") return <PdfFileIcon size="regular" />;
  if (kind === "html" || kind === "htm") return <CodeIcon size="regular" />;
  if (kind === "docx") return <WordDocumentIcon size="regular" />;
  if (kind === "csv") return <TableIcon size="regular" />;
  return <FileText size="regular" />;
}

// How many names of the files that didn't come in the window spells out.
const MISSING_SHOWN = 5;

/**
 * The window a finished file import ends in: "가져오기를 완료했습니다"
 * and "가져오기로 이동하기", which opens what it made. When some of its files
 * didn't come in it says how many and why
 * (workspaceImportBatchShortfall); when files its documents used didn't come
 * in it says so in their place, names them and where their places are, and
 * sends them again where they are still at hand. An only file that came in
 * says what of its own it left out in its own words: which of a PDF's pages
 * have words no reader can tell, and why. A file that became no page, as a
 * PDF in a ZIP, is named, and what else of the files
 * couldn't come in as it was it counts, each kind opening on its pages and
 * names (ImportLeftOutKinds).
 */
export function ImportFinishedWindow({ job, names, onClose, onOpen, shortfall = "", missing = [], own = "", tried = false, retrying = false, onRetry }: {
  /** The import that ended: how, and what of it was left out. */
  job: WorkspaceImportJob;
  /** The files' names, whose kind the window's first mark shows. */
  names?: readonly string[];
  onClose(): void;
  /** Opens what it made; without it the button closes the window. */
  onOpen?: () => void;
  /** How many of its files didn't come in, and why (workspaceImportBatchShortfallText). */
  shortfall?: string;
  /** The names of the files its documents used that didn't come in. */
  missing?: readonly string[];
  /** What an only file that came in says it left out of its own (fileImportNotes.ts). */
  own?: string;
  /** A "try again" answered: none missing now says they came in. */
  tried?: boolean;
  retrying?: boolean;
  /** Sends the missing files again; without it the window only names them. */
  onRetry?: () => Promise<void>;
}) {
  const { t } = useTranslation(["importDialog", "common"]);
  const shown = listed(missing.slice(0, MISSING_SHOWN).map(fileNameInLine));
  const files = missing.length
    ? t("importDialog:batch.filesMissing", {
      count: missing.length,
      names: missing.length > MISSING_SHOWN ? t("importDialog:batch.moreNames", { names: shown, count: missing.length - MISSING_SHOWN }) : shown,
    })
    : tried ? t("importDialog:batch.filesAllIn") : "";
  // The files it names itself are not said twice, nor counted once sent again.
  const others = (job.leftOut?.kinds ?? []).some((kind) => kind.what !== workspaceImportLeftOutWhats.refusedFiles);
  // Not all of them came in where some became no page, which the end names.
  const notPages = (job.leftOut?.kinds ?? []).some((kind) => kind.what === workspaceImportLeftOutWhats.otherFiles);
  const hint = [shortfall, files, own].filter(Boolean).join(" ")
    || t(notPages ? "importDialog:batch.someIn" : "importDialog:job.fileImported", { count: job.processedItems });
  const titleId = useId();
  const dialogRef = useRef<HTMLElement>(null);
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [dialogRef.current?.parentElement], onEscape: onClose,
  });
  return createPortal(
    <div className={styles.overlay} style={{ zIndex }} data-import-finished>
      <Backdrop className={styles.backdrop} onClick={onClose} />
      <section ref={dialogRef} className={styles.dialog} data-finished="true" role="dialog" aria-modal="true" aria-labelledby={titleId}>
        <button type="button" className={styles.close} aria-label={t("importDialog:close")} onClick={onClose}>
          <RoundCloseIcon size="small" aria-hidden="true" />
        </button>
        <div className={doneStyles.done}>
          <div className={doneStyles.doneMarks} aria-hidden="true">
            <span className={doneStyles.doneTile}><KindMark names={names} /></span>
            <span className={doneStyles.doneCheck}><CheckIcon size="small" /></span>
            <img src="/mark-128.png" alt="" width={48} height={48} />
          </div>
          <h2 id={titleId} className={doneStyles.doneTitle}>{t("importDialog:csvWindow.doneTitle")}</h2>
          <p className={doneStyles.doneHint} data-import-some-failed={shortfall ? true : undefined} data-import-files-missing={missing.length || undefined}
            title={missing.join("\n") || undefined}>{hint}</p>
          {others && !files ? <ImportEnded className={finishedStyles.ended} ended={job.ended} /> : null}
          <ImportLeftOutKinds left={job.leftOut} without={workspaceImportLeftOutWhats.refusedFiles} />
          {onRetry && missing.length ? (
            <button type="button" className={finishedStyles.retry} data-import-files-retry disabled={retrying} onClick={() => void onRetry()}>
              {t(retrying ? "importDialog:batch.filesRetrying" : "importDialog:batch.filesRetry")}
            </button>
          ) : null}
          <button type="button" className={doneStyles.doneOpen} data-import-finished-open onClick={onOpen ?? onClose}>
            {onOpen ? t("importDialog:csvWindow.openImport") : t("common:actions.close")}
          </button>
        </div>
      </section>
    </div>,
    document.body,
  );
}

/**
 * The window a file import ends in when nothing came in: its file, a cross and the mark, "가져오기에 실패했습니다", why,
 * the files that make no page where that is why, and a button that closes it.
 */
export function ImportFailedWindow({ message, left, names, onClose }: {
  message: string; left?: WorkspaceImportJob["leftOut"]; names?: readonly string[]; onClose(): void;
}) {
  const { t } = useTranslation(["importDialog", "common"]);
  const titleId = useId();
  const dialogRef = useRef<HTMLElement>(null);
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [dialogRef.current?.parentElement], onEscape: onClose,
  });
  return createPortal(
    <div className={styles.overlay} style={{ zIndex }} data-import-failed>
      <Backdrop className={styles.backdrop} onClick={onClose} />
      <section ref={dialogRef} className={styles.dialog} data-finished="true" role="dialog" aria-modal="true" aria-labelledby={titleId}>
        <button type="button" className={styles.close} aria-label={t("importDialog:close")} onClick={onClose}>
          <RoundCloseIcon size="small" aria-hidden="true" />
        </button>
        <div className={doneStyles.done}>
          <div className={doneStyles.doneMarks} aria-hidden="true">
            <span className={doneStyles.doneTile}><KindMark names={names} /></span>
            <span className={doneStyles.doneCheck} data-failed="true"><X size="small" /></span>
            <img src="/mark-128.png" alt="" width={48} height={48} />
          </div>
          <h2 id={titleId} className={doneStyles.doneTitle}>{t("importDialog:batch.failedTitle")}</h2>
          {message ? <p className={doneStyles.doneHint}>{message}</p> : null}
          <ImportLeftOutKinds left={left} />
          <button type="button" className={doneStyles.doneOpen} data-import-failed-close onClick={onClose}>
            {t("common:actions.close")}
          </button>
        </div>
      </section>
    </div>,
    document.body,
  );
}

/**
 * The window a file import started from a kind's window goes on in,
 * "가져오는 중…": its file's
 * kind, an arrow and the mark, the title, that the window can close while the
 * import goes on, and a close. Going back leaves it running, its rows in the
 * import screen and Completed, and its end in the finished window. It
 * says where the import ends up, as the
 * migration window does, since a server may send no mail.
 */
export function ImportProgressWindow({ names, onBack }: {
  /** The files' names, whose kind the window's first mark shows. */
  names?: readonly string[];
  onBack(): void;
}) {
  const { t } = useTranslation("importDialog");
  const titleId = useId();
  const dialogRef = useRef<HTMLElement>(null);
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [dialogRef.current?.parentElement], onEscape: onBack,
  });
  return createPortal(
    <div className={styles.overlay} style={{ zIndex }} data-import-progress-window>
      <Backdrop className={styles.backdrop} onClick={onBack} />
      <section ref={dialogRef} className={styles.dialog} data-finished="true" role="dialog" aria-modal="true" aria-labelledby={titleId}>
        <button type="button" className={styles.close} aria-label={t("importDialog:close")} onClick={onBack}>
          <RoundCloseIcon size="small" aria-hidden="true" />
        </button>
        <div className={doneStyles.done}>
          <div className={doneStyles.progressMarks} aria-hidden="true">
            <span className={doneStyles.progressTile}><KindMark names={names} /></span>
            <ArrowRight size="small" className={doneStyles.progressArrow} />
            <img src="/mark-128.png" alt="" width={32} height={32} />
          </div>
          <h2 id={titleId} className={doneStyles.doneTitle}>{t("importDialog:migration.running")}</h2>
          <p className={`${doneStyles.doneHint} ${doneStyles.progressHint}`}>{t("importDialog:migration.closeAnytime")}</p>
          <button type="button" className={doneStyles.doneOpen} data-import-progress-back onClick={onBack}>
            {t("importDialog:batch.backToApp")}
          </button>
        </div>
      </section>
    </div>,
    document.body,
  );
}

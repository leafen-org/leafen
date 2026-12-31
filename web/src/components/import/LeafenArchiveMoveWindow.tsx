import { shownFileName } from "../../../../shared-web/src/fileNames";
import { X } from "@/icons/leafen";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { nativeArchiveOrigin, sameNativeArchiveOrigin } from "@/lib/nativeArchiveV2";
import { LEAFEN_FILE_TOOL } from "@/lib/bundleSourceWords";
import { leafenFileRefusal } from "@/lib/leafenFileRefusal";
import { useCallback, useEffect, useId, useRef } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";

import { ReadFailed } from "@/components/ReadFailed";
import type { Session } from "../../types";
import { BroughtByFile } from "../bringIn/BroughtByFile";
import { ToolImportPhaseBody } from "./ToolImportPhaseBody";
import { useToolImport } from "./useToolImport";
import importStyles from "./ImportDialog.module.css";
import windowStyles from "./NotionMigrationWindow.module.css";
import styles from "./ToolImportWindow.module.css";
import { ownWords } from "@/lib/textDirection";

// A Leafen file brought into a workspace that already has pages: as another
// tool's bundle is (docs/bundle.md "Moving from another tool"), it goes into a
// new workspace of its own, then moves with the migration's draft — under the
// page the person chooses, its relations and files with it — run and report,
// and that workspace goes. The same pages exported again carry on the move
// they had (nativeArchiveOrigin); a workspace with no pages takes the file
// whole instead (DirectLeafenArchiveImportPanel). What of another server's file
// came in turned off is told as the run ends, as one put in whole tells it.

// Leafen's own files are found among the sources by their tool and named "a
// Leafen file", which every word of the move then says it comes from
// (bundleSourceWords.ts says what to do with one); one refused says what went
// wrong in the person's words (leafenFileRefusal).
const leafenFileRefused = { plain: "importDialog:archive.moveRefused", why: "importDialog:archive.moveRefusedWhy", explain: leafenFileRefusal };

export function LeafenArchiveMoveWindow({ file, onClose, session, workspaceId }: {
  file: File;
  onClose(): void;
  session: Session;
  workspaceId: string;
}) {
  const { t } = useTranslation(["importDialog", "common"]);
  const titleId = useId();
  const dialogRef = useRef<HTMLElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [dialogRef.current?.parentElement], onEscape: onClose,
  });
  useEffect(() => {
    const frame = window.requestAnimationFrame(() => closeRef.current?.focus());
    return () => window.cancelAnimationFrame(frame);
  }, []);
  const { phase, ready, earlierFailed, readEarlierAgain, handOff, finish, broughtOff, ended } = useToolImport({
    session, workspaceId, label: t("importDialog:archive.sourceName"), tool: LEAFEN_FILE_TOOL, originOf: nativeArchiveOrigin,
    sameOrigin: sameNativeArchiveOrigin, refused: leafenFileRefused,
  });
  // The file goes in once what was moved before is read, which says whether it carries on a move.
  const handed = useRef(false);
  useEffect(() => {
    if (!ready || handed.current) return;
    handed.current = true;
    void handOff(file).catch(() => undefined);
  }, [file, handOff, ready]);
  const onDone = useCallback(() => { void finish(); }, [finish]);

  const window_ = (
    <div className={importStyles.overlay} style={{ zIndex }} data-leafen-archive-move-window>
      <Backdrop className={importStyles.backdrop} onClick={onClose} />
      <section ref={dialogRef} className={`${importStyles.dialog} ${windowStyles.window}`} role="dialog" aria-modal="true" aria-labelledby={titleId}>
        <header className={windowStyles.header}>
          <div>
            <h2 id={titleId}>{t("importDialog:archive.moveTitle")}</h2>
            <p {...ownWords()}>{shownFileName(file.name)}</p>
          </div>
          <button ref={closeRef} type="button" className={importStyles.close} onClick={onClose} aria-label={t("importDialog:close")}>
            <X size="regular" aria-hidden="true" />
          </button>
        </header>
        <div className={styles.body}>
          {phase.kind === "app" ? (
            earlierFailed ? <ReadFailed message={t("importDialog:archive.moveEarlierFailed")} onRetry={readEarlierAgain} />
              : <p className={styles.note} role="status">{t("importDialog:migration.reading")}</p>
          ) : <ToolImportPhaseBody phase={phase} session={session} workspaceId={workspaceId} onDone={onDone} />}
          <BroughtByFile session={session} id={broughtOff} ended={ended} />
        </div>
      </section>
    </div>
  );
  return typeof document === "undefined" ? window_ : createPortal(window_, document.body);
}

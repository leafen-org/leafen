import { fileNameInLine } from "../../../../shared-web/src/fileNames";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import type { Session } from "../../types";
import { LEAFEN_ARCHIVE_ACCEPT } from "./directLeafenArchiveImportModel";
import { LeafenArchiveMoveWindow } from "./LeafenArchiveMoveWindow";
import archiveStyles from "./DirectLeafenArchiveImportPanel.module.css";
import styles from "./ImportDialog.module.css";

/**
 * A Leafen file comes whole only into a workspace with no pages (the server's
 * own check, workspaceImportArchiveTargetFresh). Into one that has pages it
 * comes as a move, under the page the person chooses, with its relations and
 * files (LeafenArchiveMoveWindow) — the file dropped here, or one chosen. A
 * new workspace still takes it whole, where the file dropped goes in at once
 * (lib/openWorkspace.ts holds it while the new workspace is made).
 */
export function LeafenArchiveIntoWorkspaceCard({ file, onNewWorkspace, session, workspaceId }: {
  file: File | null;
  onNewWorkspace?: (file: File | null) => void;
  session: Session;
  workspaceId: string;
}) {
  const { t } = useTranslation("importDialog");
  const inputRef = useRef<HTMLInputElement>(null);
  // The file chosen here, else the one dropped.
  const [picked, setPicked] = useState<File | null>(null);
  const chosen = picked ?? file;
  const [moving, setMoving] = useState<File | null>(null);
  return (
    <section className={styles.panel}>
      <div className={archiveStyles.jobCard} data-leafen-archive-into-workspace>
        <strong>{t("importDialog:archive.intoWorkspaceTitle")}</strong>
        <span className={archiveStyles.jobHint}>
          {chosen ? t("importDialog:archive.intoWorkspaceBody", { name: fileNameInLine(chosen.name) }) : t("importDialog:archive.intoWorkspaceBodyChoose")}
        </span>
        <span className={archiveStyles.jobActions}>
          {chosen ? (
            <button type="button" className={styles.primary} data-leafen-archive-move onClick={() => setMoving(chosen)}>
              {t("importDialog:archive.intoWorkspace")}
            </button>
          ) : null}
          <button type="button" className={chosen ? styles.secondary : styles.primary} onClick={() => inputRef.current?.click()}>
            {t("importDialog:chooseFileButton")}
          </button>
          {onNewWorkspace ? (
            <button type="button" className={styles.secondary} data-leafen-archive-new-workspace onClick={() => onNewWorkspace(chosen)}>
              {t("importDialog:archive.newWorkspace")}
            </button>
          ) : null}
        </span>
      </div>
      <input ref={inputRef} type="file" accept={LEAFEN_ARCHIVE_ACCEPT} className={archiveStyles.hiddenInput}
        onChange={(event) => {
          const next = event.currentTarget.files?.[0] ?? null;
          event.currentTarget.value = "";
          if (next) setPicked(next);
        }} />
      {moving ? <LeafenArchiveMoveWindow file={moving} session={session} workspaceId={workspaceId} onClose={() => setMoving(null)} /> : null}
    </section>
  );
}

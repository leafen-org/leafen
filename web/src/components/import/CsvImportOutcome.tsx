import { useTranslation } from "react-i18next";
import { ArrowRight, CheckIcon, FileText } from "@/icons/leafen";
import { listed } from "@/lib/sentenceGap";
import type { WorkspaceImportUnreadColumn } from "../../workspaceImportWire.generated";
import styles from "./ImportOutcome.module.css";

/**
 * What the CSV window says while rows go into a database — that they are
 * coming and it may close meanwhile, the import going on, its end in
 * Completed — and once they are in, with the cells left empty and the way
 * to the database.
 */
export function CsvImportOutcome({ titleId, done, unread, onClose, onOpen }: {
  titleId: string;
  done: boolean;
  /** The cells the merge left empty, their property not reading what they said. */
  unread: readonly WorkspaceImportUnreadColumn[];
  onClose(): void;
  onOpen(): void;
}) {
  const { t } = useTranslation("importDialog");
  if (!done) {
    return (
      <div className={styles.done} data-csv-adding="true">
        <div className={styles.progressMarks} aria-hidden="true">
          <span className={styles.progressTile}><FileText size="regular" /></span>
          <ArrowRight size="small" className={styles.progressArrow} />
          <img src="/mark-128.png" alt="" width={32} height={32} />
        </div>
        <h2 id={titleId} className={styles.doneTitle}>{t("importDialog:migration.running")}</h2>
        <p className={`${styles.doneHint} ${styles.progressHint}`}>{t("importDialog:migration.closeAnytime")}</p>
        <button type="button" className={styles.doneOpen} onClick={onClose}>{t("importDialog:batch.backToApp")}</button>
      </div>
    );
  }
  return (
    <div className={styles.done} data-csv-done="true">
      <div className={styles.doneMarks} aria-hidden="true">
        <span className={styles.doneTile}><FileText size="regular" /></span>
        <span className={styles.doneCheck}><CheckIcon size="small" /></span>
        <img src="/mark-128.png" alt="" width={48} height={48} />
      </div>
      <h2 id={titleId} className={styles.doneTitle}>{t("importDialog:csvWindow.doneTitle")}</h2>
      <p className={styles.doneHint}>{t("importDialog:csvWindow.doneHint")}</p>
      {unread.length ? (
        <p className={styles.doneHint} data-csv-unread="true">
          {t("importDialog:csvWindow.doneUnread", {
            count: unread.reduce((cells, column) => cells + column.cells, 0),
            columns: unread.map((column) => t("importDialog:csvWindow.unreadColumn", {
              count: column.lines.length, column: column.column,
              lines: `${listed(column.lines)}${column.cells > column.lines.length ? ", …" : ""}`,
            })).join("; "),
          })}
        </p>
      ) : null}
      <button type="button" className={styles.doneOpen} data-csv-open-import="true" onClick={onOpen}>
        {t("importDialog:csvWindow.openImport")}
      </button>
    </div>
  );
}

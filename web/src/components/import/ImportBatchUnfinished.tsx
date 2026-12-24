import { fileNameInLine } from "../../../../shared-web/src/fileNames";
import { useTranslation } from "react-i18next";
import type { KeptImportBatch } from "@/lib/importBatchMemory";
import styles from "./ImportDialog.module.css";
import { listed } from "@/lib/sentenceGap";

/**
 * How far a batch this browser keeps got before it stopped — a reload, a
 * closed tab, a failure or a cancel — and that the same files picked for the
 * same place go on from there: the memory that says so is the one picking
 * them again finds (pickedImportBatch), so it says it only of a batch kept
 * here.
 */
export function ImportBatchUnfinished({ kept, done, sending }: {
  kept: Pick<KeptImportBatch, "names" | "fileCount" | "total">;
  /** How many of its items came in, or were sent while it was still sending. */
  done: number;
  /** The files were still being sent, so nothing was made of them yet. */
  sending: boolean;
}) {
  const { t } = useTranslation("importDialog");
  return (
    <div className={styles.serverStatus} role="status" data-import-unfinished>
      {t(sending ? "batch.unfinishedSending" : "batch.unfinished", {
        names: kept.fileCount > kept.names.length
          ? t("batch.moreNames", { names: listed(kept.names.map(fileNameInLine)), count: kept.fileCount - kept.names.length })
          : listed(kept.names.map(fileNameInLine)),
        imported: done, total: kept.total, remaining: kept.total - done,
      })}
    </div>
  );
}

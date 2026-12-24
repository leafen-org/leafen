import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { api } from "@/api";
import { readNotionImportFileOutcomeWindow } from "@/lib/notionImportFileOutcomeContinuation";
import {
  nativeNotionImportErrorCodes,
  type NativeNotionMigration,
} from "../../notionImportWire.generated";
import type { Session } from "../../types";
import browseStyles from "./ImportBrowse.module.css";
import historyStyles from "./ImportHistory.module.css";
import styles from "./ImportDialog.module.css";
import { countText } from "@/lib/i18n";
import { joinSentences, sentenceGap } from "@/lib/sentenceGap";
import { errorField } from "@/lib/errorField";
import { notionRequestFailureText } from "@/lib/notionImportFailure";

/**
 * The files a finished migration's run couldn't bring because Notion no
 * longer gave them, and besides those earlier runs couldn't copy that this run
 * didn't try, from the move report's one count (filesNotCopied,
 * filesNotCopiedEarlier: notion_migration_report_files.go); those its plan left
 * in Notion are said apart (runReport.filesSkipped). Told when the run ends,
 * a person who then cleaned up Notion lost them (2026-11-14: the window said
 * only that it was done); told this run's alone, they heard two numbers
 * (2026-11-20: the window two files, the report four).
 */
function notionMigrationFilesOmitted(migration: NativeNotionMigration) {
  const done = migration.runState === "done";
  return { run: done ? migration.filesNotCopied ?? 0 : 0, earlier: done ? migration.filesNotCopiedEarlier ?? 0 : 0 };
}

/** The window's and the finished imports' line of them, "" for none. */
function notionMigrationFilesOmittedText(t: TFunction, migration: NativeNotionMigration) {
  const { run, earlier } = notionMigrationFilesOmitted(migration);
  // Those earlier runs couldn't copy are said besides this run's, or alone.
  const before = earlier ? t(run ? "importDialog:migration.filesOmittedBesides" : "importDialog:migration.filesOmittedEarlier", { count: earlier }) : "";
  return joinSentences([run ? t("importDialog:migration.filesOmitted", { count: run }) : "", before]);
}

/** Whether copying one file again failed for that file alone — Notion
 *  doesn't give it, or not as a file this place takes — rather than for the
 *  whole connection (the server's notionProviderConnectionFailure), which
 *  answers in Notion's request failure codes. */
function notionMigrationFileOwnFailure(error: unknown): boolean {
  return errorField(error, "status") === 409 && errorField(error, "code") !== nativeNotionImportErrorCodes.connectionNotFound;
}

/**
 * Copying again the files a finished migration's run couldn't bring, once
 * restored in Notion: one file after another, the line counting down to those
 * still left as each is copied.
 */
function useNotionFilesCopiedAgain({ migration, onCopied, session, workspaceId }: OmittedFilesProps) {
  const { t } = useTranslation("importDialog");
  // The migration as read again after copying, until the screen reads a newer one.
  const [read, setRead] = useState<NativeNotionMigration | null>(null);
  const [busy, setBusy] = useState(false);
  // How many are still left while they are copied.
  const [leftNow, setLeftNow] = useState<number | null>(null);
  const [said, setSaid] = useState("");
  useEffect(() => { setRead(null); }, [migration]);
  const held = read ?? migration;
  const current = leftNow === null ? held : { ...held, filesNotCopied: leftNow };
  const jobId = migration.importJobId;
  async function copyAgain() {
    if (!jobId || busy) return;
    setBusy(true);
    setSaid("");
    const toCopy = held.filesNotCopied ?? 0;
    let copied = 0;
    let left = 0;
    try {
      let cursor = "";
      do {
        const page = await readNotionImportFileOutcomeWindow(session, workspaceId, jobId, { sourceCursor: cursor });
        for (const outcome of page.items) {
          // Copied ones stand, and those the plan left in Notion stay there.
          if (outcome.status === "copied" || outcome.errorCode === nativeNotionImportErrorCodes.migrationFileSkipped) continue;
          // A file Notion still doesn't give is counted and the rest go on;
          // Notion failing for the whole connection stops them (below).
          const after = await api.retryNotionImportFile(session, workspaceId, jobId, outcome.sourceId).catch((error: unknown) => {
            if (notionMigrationFileOwnFailure(error)) return null;
            throw error;
          });
          if (after?.status === "copied") {
            copied += 1;
            setLeftNow(Math.max(0, toCopy - copied));
          } else left += 1;
        }
        cursor = page.hasMore ? page.nextCursor : "";
      } while (cursor);
      setRead(await api.notionMigration(session, workspaceId, migration.id));
      setSaid(t("fileRetryFinished", { copied: countText(copied), skipped: countText(left) }));
    } catch (error) {
      // Why, as the connection's screens say it: the token refused, Notion
      // asking to wait, out of reach, blocked or not answering. The files
      // copied before that stand, so the line above says those still left,
      // which pressing again takes up.
      setSaid(notionRequestFailureText(t, error, t("cantRetryFiles"), true));
      if (copied) {
        const after = await api.notionMigration(session, workspaceId, migration.id).catch(() => null);
        if (after) setRead(after);
      }
    } finally {
      setBusy(false);
      setLeftNow(null);
      if (copied) onCopied?.();
    }
  }
  return { busy, copyAgain, line: notionMigrationFilesOmittedText(t, current), omitted: notionMigrationFilesOmitted(current), said };
}

type OmittedFilesProps = {
  migration: NativeNotionMigration;
  /** Some were copied: what else shows the migration reads it again. */
  onCopied?: () => void;
  session: Session;
  workspaceId: string;
};

/**
 * A finished migration says how many files Notion no longer gave, not to
 * delete the Notion originals meanwhile, and copies them again once restored
 * there ("파일 다시 복사"). Its window says it and, as Notion may ask to wait
 * until after the window is closed, so does its row among the finished
 * imports (`row`), in the row's small words.
 */
export function NotionMigrationOmittedFiles({ row = false, ...files }: OmittedFilesProps & { row?: boolean }) {
  const { t } = useTranslation("importDialog");
  const { busy, copyAgain, line, omitted, said } = useNotionFilesCopiedAgain(files);
  if (!line && !said && !busy) return null;
  const retry = (className: string) => omitted.run > 0 || busy ? (
    <button type="button" className={className} disabled={busy} data-notion-migration-files-retry onClick={() => void copyAgain()}>
      {/* Copying waits out a short wait Notion asks for, so it says it goes on. */}
      {t(busy ? "migration.retryingFiles" : "migration.retryFiles")}
    </button>
  ) : null;
  if (row) {
    const again = retry(`${browseStyles.choose} ${historyStyles.copyAgain}`);
    return (
      <>
        {line || again ? <small role="status" data-import-history-files-omitted>{line}{line && again ? sentenceGap(line) : ""}{again}</small> : null}
        {said ? <small role="status" data-import-history-files-said>{said}</small> : null}
      </>
    );
  }
  return (
    <div className={styles.omissionNotice} data-notion-migration-files-omitted={omitted.run}
      data-notion-migration-files-omitted-earlier={omitted.earlier || undefined}>
      {line ? <p role="status">{line}</p> : null}
      {retry(styles.secondary)}
      {said ? <small role="status">{said}</small> : null}
    </div>
  );
}

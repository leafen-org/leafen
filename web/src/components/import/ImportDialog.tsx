import { useEffect, useState } from "react";

import type { Session } from "../../types";
import { useImportSources, type ImportSource } from "./ImportSourcePanels";
import { CsvImportDialog } from "./CsvImportDialog";
import { NotionMigrationWindow } from "./NotionMigrationWindow";
import { DatabaseImportQuestion } from "./DatabaseImportQuestion";
import { requestSettingsWindow } from "../settings/settingsWindowRequest";

export type { ImportSource } from "./ImportSourcePanels";

/** A file format the slash menu's "가져오기" items import, as Notion's (seen 2026-10-01). */
export type ImportFormat = "csv" | "markdown" | "word" | "zip" | "pdf";

/**
 * Where an import was opened from — a page's own "Import", the slash menu
 * or a database's "CSV와 병합" — whose files go into it, as Notion's do.
 */
export type ImportDestination = {
  pageId: string;
  title: string;
  /** Only files of this format, picked from the slash menu. */
  format?: ImportFormat;
  /** A CSV's rows join the database of this page, from its "CSV와 병합". */
  mergeIntoPage?: boolean;
  /** Which of the page's databases, for an inline database's "CSV와 병합", or the source a database's shown view reads. */
  mergeDataSourceId?: string;
  /** That database's own sources, in its order, which the window lets the reader choose among. */
  mergeDataSourceIds?: readonly string[];
  /** The name of the source a merge goes into first, as its database names it, for the window's first frame. */
  mergeSourceName?: string;
  /** A full database's, an inline database's opened alone or a wiki's own "가져오기": the window asks first (pageImportDestination). */
  askFirst?: boolean;
  /** The page took an imported page, which its body shows once read again. */
  onImported?: () => void;
};

type ImportDialogProps = {
  open: boolean;
  session: Session;
  workspaceId: string;
  /** Its name, which Notion's window names. */
  workspaceName?: string;
  initialSource?: ImportSource;
  /** The database page a "CSV와 병합" joins its rows to. */
  destination?: ImportDestination | null;
  onClose: () => void;
};

/**
 * The windows an import opens over a page: "Notion에서 옮기기", a database's
 * "CSV와 병합", "/csv"'s CSV window, and what a database's or a wiki's own
 * "가져오기" asks first — a new page from the settings' 가져오기, or its "CSV와
 * 병합" here. A page's own "가져오기" and the slash menu's other kinds open the
 * settings window's, as Notion's do (seen 2026-11-05).
 */
export function ImportDialog({
  open,
  session,
  workspaceId,
  workspaceName,
  initialSource = "file",
  destination = null,
  onClose,
}: ImportDialogProps) {
  const importSources = useImportSources({ active: open, initialSource, session, workspaceId });
  const { setSource } = importSources;
  // "여기로 가져오기" answered: the database's "CSV와 병합", until the window closes.
  const [here, setHere] = useState(false);
  useEffect(() => { if (!open) setHere(false); }, [open]);

  useEffect(() => {
    if (open) setSource(initialSource);
  }, [initialSource, open, setSource]);

  if (!open) return null;
  if (initialSource === "notion") {
    return (
      <NotionMigrationWindow controller={importSources.notionController} session={session} workspaceId={workspaceId} workspaceName={workspaceName}
        onClose={onClose} />
    );
  }
  // "/csv" opens Notion's CSV window alone over the page, asking "가져오기 방법"
  // with the page as the place; closed, the page is as it was (seen 2026-12-05, twice).
  if (destination?.format === "csv" && !destination.mergeIntoPage) {
    return <CsvImportDialog session={session} workspaceId={workspaceId} page={{ pageId: destination.pageId, title: destination.title }}
      methodChoice initialFile={null} onImported={() => destination.onImported?.()} onClose={onClose} />;
  }
  if (destination?.askFirst && !here) {
    return <DatabaseImportQuestion onClose={onClose} onHere={() => setHere(true)}
      onNewPage={() => { onClose(); requestSettingsWindow({ section: "import" }); }} />;
  }
  if (!destination || (!destination.mergeIntoPage && !here)) return null;
  return (
    <CsvImportDialog
      session={session}
      workspaceId={workspaceId}
      page={{ pageId: destination.pageId, title: destination.title }}
      merge
      mergeDataSourceId={destination.mergeDataSourceId}
      mergeDataSourceIds={destination.mergeDataSourceIds}
      mergeSourceName={destination.mergeSourceName}
      methodChoice={false}
      initialFile={null}
      onImported={() => destination.onImported?.()}
      onClose={onClose}
    />
  );
}

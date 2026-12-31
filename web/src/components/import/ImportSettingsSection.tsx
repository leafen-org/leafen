import { useState } from "react";
import { lazyScreen } from "@/lib/lazyScreen";
import type { Session } from "../../types";
import { CsvImportDialog } from "./CsvImportDialog";
import type { ImportDestination, ImportSource } from "./ImportDialog";
import { ImportSourcePanels, useImportSources } from "./ImportSourcePanels";
import type { NotionImportArrival } from "./useNotionImportController";

const BringInFlow = lazyScreen(() => import("../bringIn/BringInFlow").then((module) => ({ default: module.BringInFlow })));

/**
 * The settings window's "가져오기": the sources and what each imports into the workspace. A
 * page's own "가져오기" opens it with that page as the place, and a slash
 * menu's kind but CSV with that kind's window over it;
 * "/csv" opens its window alone (ImportDialog).
 */
export function ImportSettingsSection({
  session,
  workspaceId,
  workspaceName,
  destination = null,
  asked,
  initialSource,
  arrival = "",
  tool,
  byLink = "",
  onNewWorkspaceFromLeafen,
  onNavigate,
}: {
  session: Session;
  workspaceId: string;
  /** Its name, which Notion's window names. */
  workspaceName?: string;
  /** Files go into this page; without it, to the workspace's top level. */
  destination?: ImportDestination | null;
  /** The ask the window opened by (useImportSources). */
  asked?: object;
  initialSource?: ImportSource;
  /** How Notion's window was asked for, when it was. */
  arrival?: NotionImportArrival;
  /** The tool's card it opens at, as an app's own page asks. */
  tool?: string;
  /** What was imported by a link, whose window it opens at (settingsWindowModel importedByLink). */
  byLink?: string;
  /** Leaves settings to start a workspace from a Leafen file, the one chosen if any. */
  onNewWorkspaceFromLeafen?: (file: File | null) => void;
  /** Leaves settings for another place in Leafen. */
  onNavigate?: (path: string) => void;
}) {
  const sources = useImportSources({ active: true, asked, initialSource, initialArrival: arrival, initialTool: tool, session, workspaceId });
  const [brought, setBrought] = useState(byLink);
  return (
    <>
      {brought ? <BringInFlow session={session} asked={{ id: brought }} onClose={() => setBrought("")} /> : null}
      <ImportSourcePanels
        sources={sources}
        destination={destination}
        onImported={destination?.onImported}
        onNavigate={onNavigate}
        onNewWorkspaceFromLeafen={onNewWorkspaceFromLeafen}
        session={session}
        workspaceId={workspaceId}
        workspaceName={workspaceName}
      />
      {/* A CSV chosen alone, or the CSV card, opens the CSV window. */}
      {sources.csvFile || sources.csvWindow ? (
        <CsvImportDialog
          session={session}
          workspaceId={workspaceId}
          page={destination ? { pageId: destination.pageId, title: destination.title } : null}
          merge={false}
          // "가져오기 방법" is asked where the window opens with no page to
          // fill — from the settings (or a "/csv" line, ImportDialog) — and not
          // from a page's own "가져오기".
          methodChoice={!destination && !sources.csvFile}
          initialFile={sources.csvFile}
          onImported={() => destination?.onImported?.()}
          onNavigate={onNavigate}
          onClose={() => { sources.setCSVFile(null); sources.setCSVWindow(false); }}
        />
      ) : null}
    </>
  );
}

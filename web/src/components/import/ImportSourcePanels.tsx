import { ArrowLeft, ServiceIcon } from "@/icons/leafen";
import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import { api } from "../../api";
import type { Session } from "../../types";
import { DirectLeafenArchiveImportPanel } from "./DirectLeafenArchiveImportPanel";
import { DirectMarkdownImportPanel } from "./DirectMarkdownImportPanel";
import { useAppPlatformAvailable } from "@/lib/appPlatformAvailability";
import { lazyScreen } from "@/lib/lazyScreen";
import { takeHeldWorkspaceFile } from "@/lib/openWorkspace";
import { ImportSourceCard } from "./ImportBrowse";
import { ImportHistory } from "./ImportHistory";
import { useBringIns } from "../bringIn/useBringIns";
import { ImportToolCards, type ImportToolAsked } from "./ImportToolCards";
import { NotionMigrationWindow } from "./NotionMigrationWindow";
import { keptNotionTokenStep } from "./notionTokenStepKept";
import { useNotionImportController, type NotionImportArrival, type NotionImportCame } from "./useNotionImportController";
import { notionMigrationRunGoing, readNotionMoves, useImportRecords } from "./useImportRecords";
import styles from "./ImportDialog.module.css";
import tabStyles from "./ImportSourceTabs.module.css";

const BringInFlow = lazyScreen(() => import("../bringIn/BringInFlow").then((module) => ({ default: module.BringInFlow })));

// What can be imported, and from where: files, a Notion workspace, or a
// Leafen archive. The settings window's "가져오기" browses them, and
// its Notion card opens the "Notion에서 옮기기" window over it.

export type ImportSource = "file" | "notion" | "leafen";

/** The source shown, a CSV chosen alone, and the Notion import under way. */
export function useImportSources({ active, asked, initialSource = "file", initialArrival = "", initialTool = "", session, workspaceId }: {
  active: boolean;
  /**
   * The ask the settings window opened by, the same object while it is the
   * same ask: asked again for Notion's window — an agent's link pressed once
   * more, `leafen setup notion` again — the window opens again, though the
   * person closed it meanwhile.
   */
  asked?: object;
  initialSource?: ImportSource;
  /** How Notion's window was asked for, when it opens at once. */
  initialArrival?: NotionImportArrival;
  /** The tool's card it opens at (ImportToolAsked), as an app's own page asks. */
  initialTool?: string;
  session: Session;
  workspaceId: string;
}) {
  // Notion's window asked for at once opens a moment after the window that
  // holds it: opened with it, its layer came first and drew under it
  // (2026-11-09, `leafen setup notion`). While a Notion move runs, the way
  // in shows it in one place — its row under "N개 진행 중", whose "진행 보기"
  // opens the window — and not the window over it too (2026-11-20: the
  // agent's progress link showed the same run twice). Only a read that says
  // no move runs opens it: one that fails says no such thing, and is read
  // again a few times (readNotionMoves), then left to the Notion card.
  const [source, setSource] = useState<ImportSource>(initialSource === "notion" ? "file" : initialSource);
  // The settings' tabs: "둘러보기", "N개 진행 중" while an import goes on, and "완료됨".
  const [settingsTab, setSettingsTab] = useState<ImportSettingsTab>("browse");
  const reader = useRef(session);
  reader.current = session;
  const userId = session.user.id;
  const openNotion = useRef<(arrival: NotionImportArrival) => void>(() => undefined);
  useEffect(() => {
    if (initialSource !== "notion") return;
    const controller = new AbortController();
    readNotionMoves(reader.current, workspaceId, controller.signal)
      .then((list) => {
        if (list.items.some((item) => !item.source && notionMigrationRunGoing(item))) setSettingsTab("running");
        else openNotion.current(initialArrival);
      })
      .catch(() => undefined);
    return () => controller.abort();
  }, [asked, initialArrival, initialSource, userId, workspaceId]);
  const [toolAsked, setToolAsked] = useState<ImportToolAsked | null>(null);
  useEffect(() => { if (initialTool) setToolAsked({ tool: initialTool }); }, [asked, initialTool]);
  // How Notion's window was come to, which says where it opens
  // (NotionImportPanel): it stays as it was come to while it is open, and a
  // settings window asked for without a way changes nothing of it.
  const [came, setCame] = useState<NotionImportCame>({ arrival: "", again: false });
  // A CSV chosen alone, or the CSV card, opens the CSV window in place of the sources.
  const [csvFile, setCSVFile] = useState<File | null>(null);
  const [csvWindow, setCSVWindow] = useState(false);
  const recoverNotion = useCallback(() => setSource("notion"), []);
  const notionController = useNotionImportController({
    active: active && source === "notion",
    onRecover: recoverNotion,
    open: active,
    session,
    workspaceId,
  });
  const selectSource = useCallback((next: ImportSource, arrival: NotionImportArrival = "") => {
    setSource(next);
    if (next !== "notion") return;
    // Closed at the token's step and opened again from its card, it is at that step still.
    const kept = arrival ? "" : keptNotionTokenStep(userId, workspaceId);
    setCame({ arrival: arrival || kept, again: kept !== "" });
    if (!notionController.job) notionController.setStep("connect");
  }, [notionController, userId, workspaceId]);
  // An ask that finds the window open leaves its step and what is typed in it.
  openNotion.current = (arrival) => {
    if (source !== "notion") selectSource("notion", arrival);
    else if (arrival) setCame({ arrival, again: false });
  };
  return { source, setSource, selectSource, came, csvFile, setCSVFile, csvWindow, setCSVWindow, notionController, settingsTab, setSettingsTab, toolAsked, setToolAsked };
}

export type ImportSettingsTab = "browse" | "running" | "completed";

export type ImportSources = ReturnType<typeof useImportSources>;

export function ImportSourcePanels({
  sources: state,
  destination = null,
  onImported,
  onNavigate,
  onNewWorkspaceFromLeafen,
  session,
  workspaceId,
  workspaceName,
}: {
  sources: ImportSources;
  /** Leaves the import screen to start a workspace from a Leafen file, the one chosen if any. */
  onNewWorkspaceFromLeafen?: (file: File | null) => void;
  /** Leaves the import screen for another place in Leafen. */
  onNavigate?: (path: string) => void;
  destination?: Parameters<typeof DirectMarkdownImportPanel>[0]["destination"];
  onImported?: () => void;
  session: Session;
  workspaceId: string;
  /** Its name, which Notion's window names over its steps. */
  workspaceName?: string;
}) {
  const { t } = useTranslation(["importDialog", "common"]);
  // A build without the app platform has no tools' apps to move content.
  const appPlatform = useAppPlatformAvailable();
  const { came, source, selectSource, setCSVFile, setCSVWindow, notionController, settingsTab, setSettingsTab, toolAsked, setToolAsked } = state;
  // A Leafen archive dropped on the general way in opens the archive import
  // with it; one this workspace was made for (lib/openWorkspace.ts) goes in at once.
  const [archive, setArchive] = useState<{ file: File; atOnce: boolean } | null>(null);
  useEffect(() => {
    const held = takeHeldWorkspaceFile(workspaceId);
    if (held) setArchive({ file: held, atOnce: true });
  }, [workspaceId]);
  // The imports and moves, read again when a window that may have started
  // one closes: Notion's, the CSV window, a tool's, the Leafen archive's place.
  const [toolClosed, setToolClosed] = useState(0);
  const records = useImportRecords({
    readAgain: `${source}:${state.csvWindow}:${state.csvFile ? 1 : 0}:${toolClosed}`, session, workspaceId,
  });
  const bringIns = useBringIns(session);
  const [bringIn, setBringIn] = useState<{ asked: { id: string }; back: HTMLElement } | null>(null);
  const running = records.running + bringIns.going.length;
  // "N개 진행 중" is there while an import goes on; one that ends goes to
  // "완료됨", which shows it as the last one going on ends.
  const read = records.jobs !== null && records.migrations !== null;
  useEffect(() => {
    if (settingsTab === "running" && read && running === 0) setSettingsTab("completed");
  }, [read, running, setSettingsTab, settingsTab]);
  const tabs: ImportSettingsTab[] = running > 0 || settingsTab === "running" ? ["browse", "running", "completed"] : ["browse", "completed"];
  // "둘러보기", "N개 진행 중" and "완료됨";
  // a Notion workspace and a Leafen archive open from their cards, with a way back.
  return (
    <div className={tabStyles.settingsBody} data-import-layout="settings">
      <nav className={tabStyles.tabs} aria-label={t("importDialog:navAria")}>
        {tabs.map((tab) => (
          <button key={tab} type="button" className={styles.navItem} data-active={settingsTab === tab ? "true" : undefined}
            aria-current={settingsTab === tab ? "page" : undefined} data-import-settings-tab={tab}
            onClick={() => { setSettingsTab(tab); selectSource("file"); }}>
            <span>{tab === "running" ? t("importDialog:tabs.running", { count: Math.max(running, 1) }) : t(`importDialog:tabs.${tab}`)}</span>
          </button>
        ))}
      </nav>
      {settingsTab !== "browse" ? <ImportHistory view={settingsTab} records={records} bringIns={bringIns} session={session} workspaceId={workspaceId}
        onOpenBringIn={(id, back) => setBringIn({ asked: { id }, back })} onRunStarted={() => setSettingsTab("running")} onOpenNotion={(next) => selectSource("notion", next)} />
        : source === "file" || source === "notion" ? (
          <DirectMarkdownImportPanel
            destination={destination}
            onImported={onImported}
            onNavigate={onNavigate}
            onCSVFile={setCSVFile}
            onLeafenArchive={(file) => { setArchive({ file, atOnce: false }); selectSource("leafen"); }}
            onStarted={records.sendingStarted}
            session={session}
            workspaceId={workspaceId}
            browse={{ onCSV: () => setCSVWindow(true), onBroughtIn: bringIns.readAgain, onTool: (tool, file) => setToolAsked({ tool, file }),
              sources: <>
              {/* An app's card shows the app's own mark: Leafen's own; Notion's, another's, in the one-colour frame with its initial
                  every other company's mark takes. */}
              <ImportSourceCard icon={<ServiceIcon service="notion" name="Notion" pixels={24} aria-hidden="true" />} title={t("importDialog:notion")}
                text={t("importDialog:browse.notionCard")} data={{ "data-import-source-card": "notion" }} onOpen={() => selectSource("notion")} />
              <ImportSourceCard icon={<img src="/mark-128.png" alt="" width="24" height="24" />} title={t("importDialog:leafen.tab")}
                text={t("importDialog:browse.leafenCard")} data={{ "data-import-source-card": "leafen" }} onOpen={() => selectSource("leafen")} />
            </>, tools: appPlatform ? <ImportToolCards session={session} workspaceId={workspaceId} onNavigate={onNavigate}
              asked={toolAsked} onAskedTaken={() => setToolAsked(null)} onClosed={() => setToolClosed((turn) => turn + 1)} /> : undefined }}
          />
        ) : (
          <div className={tabStyles.sourceBody}>
            <button type="button" className={tabStyles.back} data-import-back onClick={() => selectSource("file")}>
              <ArrowLeft size="small" aria-hidden="true" />{t(`importDialog:tabs.browse`)}
            </button>
            <DirectLeafenArchiveImportPanel
              createWorkspaceArchiveImport={api.createWorkspaceArchiveImport}
              session={session}
              workspaceId={workspaceId}
              initialFile={archive?.file ?? null}
              importAtOnce={archive?.atOnce === true}
              onNewWorkspace={onNewWorkspaceFromLeafen}
            />
          </div>
        )}
      {/* Opened from a card or from a row going on or done, over the tab it was opened from. */}
      {source === "notion" ? (
        <NotionMigrationWindow controller={notionController} came={came} session={session} workspaceId={workspaceId}
          workspaceName={workspaceName} onClose={() => selectSource("file")} />
      ) : null}
      {bringIn ? <BringInFlow session={session} asked={bringIn.asked} onChanged={bringIns.readAgain} returnFocus={bringIn.back}
        onClose={() => { setBringIn(null); bringIns.readAgain(); }} /> : null}
    </div>
  );
}

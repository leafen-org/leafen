"use client";

import { useContext, useState, type ReactNode } from "react";
import { useSidebarLayout } from "@/components/shell/AppShell";
import type {
  GraphBlock,
  GraphDataSource,
  GraphProperty,
  GraphRow,
  GraphView,
  GraphViewType,
} from "@/contentGraph";
import { DatabaseSprintRowContext } from "./databaseSprintContext";
import { DatabaseViewTabs } from "./DatabaseViewTabs";
import { DatabaseTitleToolsSlotContext } from "./DatabaseTitleTools";
import { viewPanelId } from "./viewPanel";
import { useViewSwitchGivesNoFocusBack } from "./useViewSwitchGivesNoFocusBack";
import { useViewSwitchOpensAtStart } from "./useViewSwitchOpensAtStart";
import { viewToolsInTitleRow } from "./databaseViewModel";
import { useDatabaseOwnPage } from "./databaseFullPageLink";
import { viewDisplayName } from "./databaseViewShared";
import styles from "./databaseSheet";
import { holdsHoverStill } from "@/lib/pointerHover";
import { DatabaseArchivedBanner, useDatabaseArchived } from "./databaseArchive";
import { DatabaseSearchAskedContext, WikiViewsContext } from "./wikiViewsContext";
import { useDatabaseChromeMarks } from "./databaseBlockRowMarks";
import { useSidebarRowDrop } from "./useSidebarRowDrop";

export type DatabaseViewPlacement = "inline" | "page" | "loading";
export type DatabaseViewOpenMode = "side" | "center" | "full" | "new_tab";

export interface DatabaseViewSnapshot {
  snapshotIdentity: string;
  contextIdentity: string;
  requestGeneration: number;
  placement: DatabaseViewPlacement;
  block: GraphBlock;
  dataSource: GraphDataSource;
  /**
   * The page the database's pages are laid out from: its own page, or the
   * page an inline database sits on (its "레이아웃 편집").
   */
  layoutPageId?: string;
  /** The page holding the database, as a sidebar view section names it. */
  holderPageId?: string;
  displayTitle: string;
  views: readonly GraphView[];
  activeView: GraphView;
  properties: readonly GraphProperty[];
  rows: readonly GraphRow[];
  // Archived rows are left out of the view but can still be opened.
  archivedRows?: readonly GraphRow[];
  // Rows in trash that the address opens; their page is read on its own.
  trashedRowIds?: readonly string[];
  readOnly: boolean;
}

export interface DatabaseViewOperationContext {
  contextIdentity: string;
  dataSourceId: string;
  requestGeneration: number;
  requestKey: string;
  signal: AbortSignal;
  snapshotIdentity: string;
  viewId: string;
}

export interface DatabaseViewOperations {
  isCurrent(context: DatabaseViewOperationContext): boolean;
  selectView(view: GraphView, context: DatabaseViewOperationContext): void | Promise<void>;
  /** The view shows at once, `shown` hearing of it in the same task; it answers the view once saved. */
  createView(type: GraphViewType, context: DatabaseViewOperationContext, shown?: (view: GraphView) => void): Promise<GraphView | null>;
  /** A person's change to the views (`step`), as tabs reordered, is a step of the page's ⌘Z; a copy's name and settings are part of making it. */
  updateViews(views: readonly GraphView[], context: DatabaseViewOperationContext, step?: boolean): Promise<void>;
  deleteView(view: GraphView, context: DatabaseViewOperationContext): Promise<void>;
  restoreView(view: GraphView, context: DatabaseViewOperationContext): Promise<void>;
  /** `fromMenu`: its menu's "다음에서 열기", which opens it as any page is (useDatabaseViewController). */
  openRow(rowId: string, mode: DatabaseViewOpenMode, context: DatabaseViewOperationContext, fromMenu?: boolean): void;
  onError(error: unknown, context: DatabaseViewOperationContext): void;
}

export function DatabaseView({
  snapshot,
  operations,
  databaseToolbar,
  filterBar,
  renderer,
  rowPreview,
  onNewViewSettings,
  onViewSettings,
  onCopyViewLink,
  title,
  archivedBar,
  sourceTrashedBar,
}: {
  snapshot: DatabaseViewSnapshot;
  operations: DatabaseViewOperations;
  databaseToolbar: ReactNode;
  /** The view's quick filter pills, on their own row under the toolbar. */
  filterBar?: ReactNode;
  renderer: ReactNode;
  rowPreview?: ReactNode;
  onNewViewSettings?(trigger: HTMLElement): void;
  onViewSettings?(trigger: HTMLElement, screen?: "database"): void;
  onCopyViewLink?(viewId: string): void;
  /** An inline database's title row, over its views. */
  title?: ReactNode;
  /** "보관된 페이지 보는 중", over a view showing its archived rows. */
  archivedBar?: ReactNode;
  /** The note over an inline database whose source is in the trash where it stands. */
  sourceTrashedBar?: ReactNode;
}) {
  const panelId = viewPanelId(snapshot.activeView.id);
  useViewSwitchGivesNoFocusBack(panelId);
  useViewSwitchOpensAtStart(panelId);
  const archived = useDatabaseArchived();
  // On a phone an inline database with more views keeps its title on a row
  // of its own, "⌄" 4px after it; so does a touch screen wider than one.
  const { touch } = useSidebarLayout(true);
  const [titleSlot, setTitleSlot] = useState<HTMLSpanElement | null>(null);
  const [sprintRow, setSprintRow] = useState<HTMLDivElement | null>(null);
  // On its own page its title row stands over its tabs, one tab or more.
  const ownPage = useDatabaseOwnPage();
  // A wiki's database: its title is the wiki's, its views one picker.
  const wiki = useContext(WikiViewsContext);
  // Its tool row tells an inline database's editor row what it shows the "+ ⋮⋮" for (databaseBlockRowMarks).
  const chromeMarks = useDatabaseChromeMarks();
  // A page dragged from the sidebar over the view becomes a row.
  const rowDrop = useSidebarRowDrop(snapshot, operations);
  if (snapshot.placement === "loading") {
    return <>{title}<div className={styles.dbLoading} data-database-loading role="status" /></>;
  }
  const titleShown = Boolean(title) && !ownPage && snapshot.activeView.config.showDataSourceTitle !== false;
  const titleRow = !wiki && viewToolsInTitleRow({ placement: snapshot.placement, viewCount: snapshot.views.length, titleShown });
  // Over several tabs the title's "⋯" stands right after it: its slot (DatabaseTitleToolsSlot).
  const titleMenu = !wiki && !touch && !titleRow && titleShown && snapshot.placement === "inline";
  return (
    // The database's own pages and blocks are no wiki's.
    <WikiViewsContext.Provider value={null}>
    <DatabaseSprintRowContext.Provider value={sprintRow}>
    {titleRow || wiki ? null : title && touch && snapshot.placement === "inline" ? (
      <div className={styles.phoneTitleRow} data-phone-title-row>{title}<span ref={setTitleSlot} className={styles.phoneTitleSlot} /></div>
    ) : titleMenu ? <DatabaseTitleToolsSlotContext.Provider value={setTitleSlot}>{title}</DatabaseTitleToolsSlotContext.Provider> : title}
    <section
      ref={rowDrop.ref}
      className={styles.db}
      data-database-view
      data-database-placement={snapshot.placement}
      data-placement={snapshot.placement}
      data-database-archived={archived ? "true" : undefined}
      data-viewing-archived-rows={archivedBar ? "true" : undefined}
    >
      <div className={styles.dbChrome} data-database-chrome data-title-row={titleRow ? "true" : undefined} data-active-view={snapshot.activeView.type} {...chromeMarks}>
        {titleRow ? title : null}
        <DatabaseViewTabs snapshot={snapshot} operations={operations} panelId={panelId} onNewViewSettings={onNewViewSettings}
          onViewSettings={onViewSettings} onCopyViewLink={onCopyViewLink} titleRow={titleRow}
          titleActionsSlot={!titleRow && (touch || titleMenu) ? titleSlot : null} wiki={wiki ?? undefined} />
        <DatabaseSearchAskedContext.Provider value={wiki?.searching === true}>{databaseToolbar}</DatabaseSearchAskedContext.Provider>
      </div>
      <div className={styles.filterRow} data-filter-row>
        {filterBar}
        <div ref={setSprintRow} className={styles.sprintRow} data-sprint-row />
      </div>
      {sourceTrashedBar}
      {archived ? <DatabaseArchivedBanner /> : null}
      {archivedBar}
      {/* Its rows' tools wait on the pointer's still mark it carries (pointerHover.ts). */}
      <div ref={holdsHoverStill}
        className={styles.viewBody}
        data-view-type={snapshot.activeView.type}
        id={panelId}
        role={titleRow ? "region" : "tabpanel"}
        aria-labelledby={titleRow ? undefined : `database-view-tab-${snapshot.activeView.id}`}
        aria-label={titleRow ? viewDisplayName(snapshot.activeView) : undefined}
      >
        {renderer}
      </div>
      {rowPreview}
      {rowDrop.line}
    </section>
    </DatabaseSprintRowContext.Provider>
    </WikiViewsContext.Provider>
  );
}

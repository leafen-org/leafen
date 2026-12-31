import { useContext, useLayoutEffect, useRef, useState, useSyncExternalStore } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { GraphView } from "@/contentGraph";
import { ArrowUpRightIcon, ChevronDown, ExpandDiagonalIcon, FilterIcon, LightningIcon, Search, SlidersIcon, SortIcon } from "@/icons/leafen";
import { afterNextPaint } from "@/lib/afterPress";
import { plainTitleOf } from "@/lib/closedMentions";
import type { PageHistoryRowMark } from "@/lib/pageHistoryChanges";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement, type PopoverRect } from "@/lib/popoverPlacement";
import { followScreenKind, phoneScreen } from "@/lib/screenKind";
import type { ViewType } from "@/lib/types";
import type { PageHistoryDatabase } from "@/pageHistoryWire.generated";
import { DatabaseViewList } from "./database/DatabaseViewList";
import { databaseViewLabels } from "./database/databaseViewLabels";
import { useDrawnViewTabWidths } from "./database/drawnViewTabWidths";
import { ViewTypeIcon, viewDisplayName } from "./database/databaseViewShared";
import { dataSourceDisplayTitle } from "./editor/databaseTitles";
import { PageHistoryDatabaseKind, pageHistoryDrawsKind } from "./PageHistoryDatabaseKinds";
import { PageHistoryDatabaseTable } from "./PageHistoryDatabaseTable";
import { PageHistoryPhoneTools, PageHistoryPhoneViews } from "./PageHistoryPhoneViews";
import { PageHistoryRowOpen } from "./PageHistoryRowOpen";
import { useShownTab } from "./pageHistoryShownTab";
import { pageHistoryViewRows } from "./pageHistoryViewRows";
import type { PageHistoryMarks } from "./usePageHistoryMarks";
import previewStyles from "./PageHistoryPreview.module.css";
import styles from "./PageHistoryInlineDatabase.module.css";

/**
 * Whether a version shows in a phone's history, where its databases show as
 * they do on a phone's page. The screen itself says so: a page's menu on a
 * wider touch screen reads as a phone's to what it opens (TouchSheetLayout).
 */
export function usePhoneHistory() {
  const phone = useSyncExternalStore(followScreenKind, phoneScreen, () => false);
  const history = useContext(PageHistoryRowOpen) !== null;
  return phone && history;
}

/**
 * An inline database's tools in a version's preview, muted and not to be
 * pressed: at its name's end, or, for
 * one of several sources, at its tabs' end.
 */
export function PageHistoryDatabaseTools() {
  return usePhoneHistory() ? <PageHistoryPhoneTools /> : (
    <span className={previewStyles.historyPreviewDatabaseTools} aria-hidden="true" data-history-database-tools>
      <FilterIcon size="small" />
      <SortIcon size="small" />
      <LightningIcon size="small" />
      <Search size="small" />
      <ExpandDiagonalIcon size="small" />
      <SlidersIcon size="small" />
    </span>
  );
}

/** Whether a version's inline database shows several sources, its own and those it links, each under its tabs. */
export function severalSources(database: PageHistoryDatabase) {
  return (database.sources?.length ?? 0) > 1;
}

/**
 * Whether a version's inline database stands under a bar of its tabs: of
 * several sources, or of one with several views, its tools at the bar's end.
 */
export function viewTabsShown(database: PageHistoryDatabase) {
  return severalSources(database) || (database.views?.length ?? 0) > 1;
}

/**
 * A version's database's name in its preview: of one of several sources, the
 * shown tab's source's; a linked one's after
 * "↗", 20px and 4px before it (measured the same day, 1440 wide at dpr 1).
 */
export function PageHistoryDatabaseName({ database, fallback }: { database: PageHistoryDatabase; fallback: string }) {
  const { source } = useShownTab(database);
  if (!source) return <>{fallback}</>;
  const name = dataSourceDisplayTitle(plainTitleOf(source), database.sources?.length);
  return source.linked ? (
    <span className={styles.linkedName} data-history-linked-source={source.dataSourceId}>
      <ArrowUpRightIcon size="regular" aria-hidden="true" />{name}
    </span>
  ) : <>{name}</>;
}

/**
 * The views of a version's database, which its preview shows one of: tabs,
 * and in a phone's history the one shown alone (PageHistoryPhoneViews). One
 * pressed shows chosen at once, and the version, with the database itself
 * under the history, is drawn by it past that frame.
 */
export function PageHistoryViewTabs({ database }: { database: PageHistoryDatabase }) {
  const phone = usePhoneHistory();
  const { tabs, index: drawn, choose } = useShownTab(database);
  const [pressed, setPressed] = useState<number | null>(null);
  const drawing = useRef<() => void>(undefined);
  const index = pressed ?? drawn;
  const press = (at: number) => {
    setPressed(at);
    drawing.current?.();
    drawing.current = afterNextPaint(() => { setPressed(null); choose(at); });
  };
  const views = tabs.map((view, at): GraphView => ({ id: String(at), dataSourceId: view.dataSourceId ?? "", type: view.type as GraphView["type"],
    name: view.name, position: "", config: {} }));
  if (!phone) return <ViewTabLine database={database} views={views} index={index} choose={press} />;
  return views[index] ? <PageHistoryPhoneViews views={views} shown={views[index]} onChoose={(view) => press(Number(view.id))} /> : null;
}

/**
 * The tabs of a version's database; only they answer
 * the pointer in its preview. Where they don't all fit they fold as the
 * database's own tabs do (visibleDatabaseViewTabs): either
 * opens its views 4px under it, searchable, the chosen one ticked, with no
 * handle, "⋯" or "새 보기", and choosing one shows its tab.
 */
function ViewTabLine({ database, views, index, choose }: { database: PageHistoryDatabase; views: GraphView[]; index: number; choose: (at: number) => void }) {
  const labels = databaseViewLabels();
  const rootRef = useRef<HTMLDivElement>(null);
  const menuRef = useRef<HTMLDivElement>(null), openerRef = useRef<HTMLElement | null>(null);
  const [room, setRoom] = useState<number | null>(null);
  const [menu, setMenu] = useState<PopoverRect | null>(null);
  useLayoutEffect(() => {
    const root = rootRef.current;
    if (!root) return;
    const measure = () => setRoom((current) => current !== null && Math.abs(current - root.clientWidth) <= 0.5 ? current : root.clientWidth);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(root);
    return () => observer.disconnect();
  }, []);
  // Whether every tab showed when last drawn, as the database's own (DatabaseViewTabs).
  const allShown = useRef(true);
  // Each tab folds as drawn (useDrawnViewTabWidths), noted once a new set stands.
  const drawnTabs = useDrawnViewTabWidths("both"), drawnSet = useRef("");
  const shown = room !== null ? drawnTabs.tabs(views, String(index), room, viewDisplayName, allShown.current)
    : { visible: views.map(({ id }) => id), overflow: [], collapsed: false };
  useLayoutEffect(() => { allShown.current = !shown.collapsed && shown.overflow.length === 0; });
  useLayoutEffect(() => {
    const root = rootRef.current, set = `${shown.visible.join("|")}|${shown.overflow.length}|${room}`;
    if (!root || shown.collapsed || set === drawnSet.current) return;
    drawnSet.current = set;
    const drawn = [...root.querySelectorAll(":scope > [role=tab]")];
    drawnTabs.note(shown.visible.flatMap((id, at) => drawn[at] ? [[id, drawn[at]] as const] : []),
      root.querySelector<HTMLElement>(":scope > [data-view-overflow-more]"), parseFloat(getComputedStyle(root).columnGap) || 0);
  });
  const menuPlace = usePopoverPlacement(menuRef, menu ? (size, viewport) => placeAround(menu, size, viewport, { gap: 4 }) : null, [menu], undefined,
    { kind: "menu", onEscape: () => setMenu(null), onOutsidePress: () => setMenu(null), returnFocusRef: openerRef, inside: () => [openerRef.current] });
  const open = (element: HTMLElement) => {
    openerRef.current = element;
    setMenu((current) => current ? null : popoverRectOf(element) ?? null);
  };
  const current = views[index];
  return (
    <div ref={rootRef} className={styles.tabs} role="tablist">
      {shown.collapsed && current ? (
        <button type="button" className={`${styles.tab} ${styles.picker}`} aria-haspopup="menu" aria-expanded={Boolean(menu)}
          onClick={(event) => open(event.currentTarget)}>
          <ViewTypeIcon type={current.type as ViewType} size="regular" />
          <span className={styles.tabName}>{viewDisplayName(current)}</span>
          <ChevronDown size="small" aria-hidden="true" />
        </button>
      ) : shown.visible.map((id) => {
        const tab = Number(id), view = views[tab];
        return view ? (
          <button key={id} type="button" role="tab" className={styles.tab} aria-selected={tab === index}
            tabIndex={tab === index ? 0 : -1} onClick={() => choose(tab)}>
            <ViewTypeIcon type={view.type as ViewType} size="regular" />
            <span className={styles.tabName}>{viewDisplayName(view)}</span>
          </button>
        ) : null;
      })}
      {!shown.collapsed && shown.overflow.length > 0 ? (
        <button type="button" className={`${styles.tab} ${styles.more}`} aria-haspopup="menu" aria-expanded={Boolean(menu)} data-view-overflow-more data-folded-tabs={shown.overflow.length}
          onClick={(event) => open(event.currentTarget)}>{labels.moreViews(shown.overflow.length)}</button>
      ) : null}
      {menu && typeof document !== "undefined" ? createPortal(
        <div ref={menuRef} className={styles.menu} data-view-overflow-menu="true" style={{ position: "fixed", ...popoverPlacementStyle(menuPlace) }}>
          <DatabaseViewList views={views} activeId={String(index)} readOnly open={Boolean(menuPlace)}
            label={shown.collapsed ? labels.viewsFor(plainTitleOf(database)) : labels.moreViews(shown.overflow.length)}
            onSelect={(view) => { setMenu(null); choose(Number(view.id)); }}
            onActions={() => undefined} onReorder={() => undefined} />
        </div>, document.body) : null}
    </div>
  );
}

type TableMarks = {
  /** A database as it is now (a feed post's), not as a version had it: a linked tab's table shows as it is. */
  live?: boolean;
  /** Its chosen view drawn as that view lays it out, a list, a board or a gallery (PageHistoryDatabaseKinds): a full-page database's or one in a page. */
  asView?: "page" | "inline";
  /** What the version changed in each table's rows, by its key (pageHistoryTableKey). */
  rowChanges?: ReadonlyMap<string, readonly PageHistoryRowMark[]>;
  /** The properties the version renamed, by each table's key. */
  renamedProperties?: ReadonlyMap<string, ReadonlySet<string>>;
  colorOf?: PageHistoryMarks["color"];
  workspaceId?: string;
};

/**
 * A version's database's table: of one of several sources, the chosen tab's
 * source's then, with what the version changed in it. A linked tab's shows
 * faded under a word that the version doesn't keep what a linked database
 * holds: the rows the version holds of its source, whose database is on the
 * same page, none of one elsewhere (page_history_database_sources.go).
 */
export function PageHistoryShownTable({ database, live, asView, rowChanges, renamedProperties, colorOf, workspaceId }: TableMarks & { database: PageHistoryDatabase }) {
  const { t } = useTranslation("updatesPanel");
  const phone = usePhoneHistory();
  const { table, key, source } = useShownTab(database);
  const several = severalSources(database);
  const shownKey = several ? key : database.blockId;
  const shown = viewTabsShown(database) ? table : database;
  const view = shown.views?.[0];
  // An inline one's rows as its view then kept them: filtered and sorted (pageHistoryViewRows).
  const rows = rowChanges?.get(shownKey) ?? (shown.rows ?? []).map((row): PageHistoryRowMark => ({ row }));
  const viewRows = asView ? pageHistoryViewRows(shown, view, rows) : rows;
  const drawn = asView && view && pageHistoryDrawsKind(view) ? (
    <PageHistoryDatabaseKind database={shown} view={view} phone={phone && asView} colorOf={colorOf} workspaceId={workspaceId} rows={viewRows} />
  ) : <PageHistoryDatabaseTable database={shown} marks={asView && viewRows !== rows ? viewRows : rowChanges?.get(shownKey)}
    renamed={renamedProperties?.get(shownKey)} colorOf={colorOf} workspaceId={workspaceId} />;
  if (live || !several || !source?.linked) return drawn;
  return (
    <div className={styles.linked} data-history-linked-table={source.dataSourceId}>
      <div className={styles.linkedTable}>{drawn}</div>
      <div className={styles.linkedNotice}>
        <p className={styles.linkedNoticeBox}>{t("versions.linkedDatabaseNotKept")}</p>
      </div>
    </div>
  );
}

/**
 * An inline database's table in a version's preview; one of several sources
 * stands under a bar of its tabs: its views as tabs, the first open at
 * first, and its tools at the bar's end; choosing a tab shows that source's
 * table then, its rows as the version had them, and names the database by
 * that source. A full-page one's tabs do the same (PageHistoryDatabasePage).
 */
export function PageHistoryInlineDatabaseTable({ database, ...marks }: TableMarks & { database: PageHistoryDatabase }) {
  return (
    <>
      {viewTabsShown(database) ? (
        <div className={styles.bar} data-history-database-tabs={database.blockId}>
          <PageHistoryViewTabs database={database} />
          <PageHistoryDatabaseTools />
        </div>
      ) : null}
      <PageHistoryShownTable database={database} asView="inline" {...marks} />
    </>
  );
}

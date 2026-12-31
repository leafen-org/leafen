"use client";

import { markDashboardMade } from "./dashboardJustMade";
import { NativeDatabaseViewTab, useSprintTabName } from "./DatabaseViewTab";
import { useCommittedOperationScope } from "../product/useCommittedOperationScope";
import { usePageLayoutTabMode } from "./pageLayoutTabEnvironment";
import { arrowAlongRow } from "@/lib/readingDirection";
import { useContext, useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import { holdMeasure } from "./heldStyleWrites";
import { focusOpenedField } from "@/components/editor/openedFieldCaret";
import { watchPageSize } from "../page/pageSizeWatch";
import { TouchSheetLayout, useSidebarLayout } from "@/components/shell/AppShell";
import { usePointerStaysWithin, usePressShowsWithin } from "@/lib/pressShowsWithin";
import { createPortal, flushSync } from "react-dom";
import { useTabList } from "react-aria";
import { Item, useTabListState } from "react-stately";
import type { GraphView, GraphViewType } from "@/contentGraph";
import {
  ArrowUpRightIcon, ChevronDown, Copy, DataPathIcon, EyeIcon, EyeSlashIcon, FileText, LinkIcon, MenuIcon,
  PageLayoutIcon, PaintBrushIcon, Pencil, Plus, SlidersIcon, SmileIcon, Trash
} from "@/icons/leafen";
import { requestPageLayoutBuilder } from "@/lib/databasePageLayout";
import { databaseLinksSource } from "@/lib/nativeDataSourceManagement";
import { requestInlineDatabase } from "@/lib/inlineDatabaseRequests";
import { useProductToast } from "@/lib/productToast";
import { useRouter } from "@/lib/router";
import { askViewDeletion, viewDeletable } from "./databaseViewDeletion";
import { useDataSourceTrash } from "./databaseSourceSteps";
import { useDatabaseFullPageLink, useDatabaseOwnPage, useDatabasePageTitleNamesSource } from "./databaseFullPageLink";
import {
  placeAround, popoverBackdropStyle, popoverPlacementStyle, type PopoverRect, popoverRectOf, usePopoverPlacement,
} from "@/lib/popoverPlacement";
import { databaseViewLabels } from "./databaseViewLabels";
import { useCurrentSprintViewNames, useSprintBoardPage } from "./databaseSprintContext";
import { NOTION_2023_VIEW_TYPES, viewDisplayName, viewOwnName } from "./databaseViewShared";
import { DatabaseViewPicker } from "./DatabaseViewPicker";
import { DatabaseAddViewChoices, DatabaseViewActionChoices, DatabaseViewActionsBeside, DatabaseViewAddBeside, DatabaseViewTabDisplayChoices, type DatabaseViewAction } from "./DatabaseTabMenus";
import { useViewTabDisplay } from "./databaseViewTabDisplay";
import { DatabaseViewList, type ViewListLead } from "./DatabaseViewList";
import { DatabaseTitleTools, lockHeldTitleActions, useViewsHeldByLockAlone } from "./DatabaseTitleTools";
import { WIKI_ADD_VIEW_TYPES, type WikiViews } from "./wikiViewsContext";
import { WIKI_HOME_VIEW_ID } from "@/lib/wikiHome";
import { PhoneViewMenus } from "./DatabaseViewPhoneSheets";
import { useProductPages } from "@/components/product/productPagesContext";
import { sidebarViewDimmed, useViewToSidebar } from "@/components/sidebar/useViewToSidebar";
import { copyViewBeside, DatabaseDataSourcesContext, sourceGoesBeside, surfaceDataSourceName, viewSourceNamed, viewTabSource, viewSourceSwitchable } from "./databaseDataSourcesContext";
import { sameViewTabLine, useDrawnViewTabWidths, viewTabLine } from "./drawnViewTabWidths";
import type { DatabaseViewOperationContext, DatabaseViewOperations, DatabaseViewSnapshot } from "./DatabaseView";
import styles from "./databaseSheet";
import { useDatabaseStructureLocked } from "./databaseStructureLock";
import { useDragReorder } from "@/lib/useDragReorder";
import { copyName } from "@/lib/copyName";
import { useViewTabRequests } from "./useViewTabRequests";
import { useCreatingView, viewTabName } from "./creatingView";
import { viewLimitRefusal } from "./databaseViewLimit";
import { Backdrop } from "@/lib/overlayLayer";

type MenuState =
  | { kind: "add" | "overflow" | "titleAdd"; anchor: PopoverRect }
  | { kind: "view" | "title"; viewId: string; anchor: PopoverRect }
  | null;

// The layouts a view is added with under "새 보기 추가", from the tab row and
// beside a database's title alike, four to a row and the form last.
const ADD_VIEW_TYPES = NOTION_2023_VIEW_TYPES.map(({ type }) => type);
// A phone's sheet, without the form.
const PHONE_ADD_VIEW_TYPES = ADD_VIEW_TYPES.filter((type) => type !== "form");
// A database that links its source offers no form view, its ten layouts five
// to a row.
const LINKED_ADD_VIEW_TYPES = PHONE_ADD_VIEW_TYPES;
const WIKI_VIEW_ACTIONS = new Set(["rename", "edit", "link", "duplicate", "delete"]);
// How soon after a resize a new drawing of the tabs is taken as that resize's.
const RESIZE_DRAWN_MS = 250;

export function DatabaseViewTabs({
  snapshot,
  operations,
  panelId,
  onNewViewSettings,
  onViewSettings,
  onCopyViewLink,
  titleRow = false,
  titleActionsSlot = null,
  wiki,
}: {
  snapshot: DatabaseViewSnapshot;
  operations: DatabaseViewOperations;
  panelId: string;
  onNewViewSettings?(trigger: HTMLElement): void;
  /** Opens the active view's settings, as a duplicated view's open. */
  onViewSettings?(trigger: HTMLElement, screen?: "database"): void;
  onCopyViewLink?(viewId: string): void;
  /** The one view's tools sit beside the database's title instead of its tab. */
  titleRow?: boolean;
  /** On a phone with more views, where the title row's "⌄" goes. */
  titleActionsSlot?: HTMLElement | null;
  /** A wiki's database: its views in one picker with the wiki's Home first. */
  wiki?: WikiViews;
}) {
  const labels = databaseViewLabels();
  // At its limit "새 보기", "새 데이터 소스" and "보기 복제" are dim, saying why.
  const atViewLimit = viewLimitRefusal(snapshot.views.length);
  const creating = useCreatingView(), sprintTabName = useSprintTabName();
  const tabName = (view: GraphView) => sprintTabName(view, viewTabName(view, creating, labels.newView));
  const dataSources = useContext(DatabaseDataSourcesContext), sendSourceToTrash = useDataSourceTrash(dataSources);
  const newViewSettings = useRef<string | null>(null);
  const newSettingsCallback = useRef(onNewViewSettings); newSettingsCallback.current = onNewViewSettings;
  const { notify } = useProductToast();
  const router = useRouter();
  const fullPageHref = useDatabaseFullPageLink();
  const ownPage = useDatabaseOwnPage();
  // A locked database's views stay as they are.
  const structureLocked = useDatabaseStructureLocked();
  // A signed-in reader sets how the tabs show for themselves; a site's visitor doesn't.
  const signedIn = Boolean(useProductPages()?.session);
  const addToSidebar = useViewToSidebar(snapshot.holderPageId), sprintBoard = useSprintBoardPage(snapshot.holderPageId);
  const sprintNames = useCurrentSprintViewNames();
  // Its title row shows unless the page's title names its one source (InlineDatabase).
  const pageTitleNamesSource = useDatabasePageTitleNamesSource();
  const viewsReadOnly = snapshot.readOnly || structureLocked, lockHeld = useViewsHeldByLockAlone(viewsReadOnly);
  // A layout tab is one view, named by its tab.
  const layoutTab = usePageLayoutTabMode() !== null;
  const rootRef = useRef<HTMLDivElement>(null);
  // A menu's opener, and the tab of a view its menu deleted, to which it gives no focus back.
  const menuTriggerRef = useRef<HTMLElement>(null), goneTabRef = useRef<HTMLElement | null>(null), pressedList = useRef(false);
  const tabRefs = useRef(new Map<string, HTMLButtonElement>());
  const createdViewFocusRef = useRef<string | null>(null);
  const [line, setLine] = useState({ cap: 900, share: 0 });
  const [menu, setMenu] = useState<MenuState>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  // How this person shows this database's tabs, and the row whose choices of it are open.
  const [tabDisplay, setTabDisplay] = useViewTabDisplay(snapshot.dataSource.id), drawnTabs = useDrawnViewTabWidths(tabDisplay);
  const [displayRow, setDisplayRow] = useState<HTMLElement | null>(null);
  // The views list's "새 보기" row while the view types are open beside it.
  const [addRow, setAddRow] = useState<HTMLElement | null>(null);
  // A listed view's "⋯" while its actions are open over the list.
  const [listActions, setListActions] = useState<{ viewId: string; anchor: HTMLElement } | null>(null);
  useEffect(() => { if (menu?.kind !== "overflow") { setAddRow(null); setListActions(null); } }, [menu?.kind]);
  useEffect(() => { if (!menu) setDisplayRow(null); }, [menu]);
  const lifecycle = useCommittedOperationScope([snapshot.contextIdentity]);
  // The line holds what is up to its tools; the line's gap before
  // the tools is not the tabs' to take.
  const measureRoom = () => {
    const root = rootRef.current;
    if (!root) return;
    const tools = root.parentElement?.querySelector<HTMLElement>(":scope > [data-database-toolbar]");
    const left = root.getBoundingClientRect().left, toolsLeft = tools?.getBoundingClientRect().left ?? 0;
    const gap = parseFloat(getComputedStyle(root.parentElement ?? root).columnGap) || 0;
    const room = toolsLeft > left ? toolsLeft - left - gap : root.clientWidth;
    const next = viewTabLine(root, tools, room);
    setLine((current) => sameViewTabLine(current, next) ? current : next);
    // "N개 더 보기" alone: the picker the tabs fold into whole stands in its place, as wide as its view's name.
    drawnTabs.note(tabRefs.current, root.querySelector<HTMLElement>(":scope > [data-view-overflow-wrap]:not([data-active])"), parseFloat(getComputedStyle(root).columnGap) || 0);
  };
  // As they resize, with the page's other measures, before their writes
  // (pageSizeWatch): with an observer of its own it measured after them, as
  // a side peek slid in or out, laying the page out again in that frame
  // (some 33 ms on a table of 60 rows, NAS condition, CPU ×2).
  const resizedAt = useRef(-Infinity);
  useEffect(() => {
    const root = rootRef.current;
    if (!root) return;
    const tools = root.parentElement?.querySelector<HTMLElement>(":scope > [data-database-toolbar]");
    const resized = () => { resizedAt.current = performance.now(); measureRoom(); };
    const stopRoot = watchPageSize(root, resized), stopTools = tools ? watchPageSize(tools, resized) : () => {};
    return () => { stopRoot(); stopTools(); };
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [titleRow]);
  // Tools moved by the tabs drawn before (none resized) are measured again once other tabs are drawn, or the
  // room first guessed stays; with the view's other first measures once the page is drawn (holdMeasure), and
  // not while the same tabs stand. Tabs a resize drew are measured as the next frame starts, laid out by then:
  // measured at once, the page was laid out again in the frame of each fold as a side peek slid in (9 ms each,
  // three a slide, a table of 60 rows, NAS condition, CPU ×2).
  const measuredTabs = useRef<string | null>(null);
  const nextFrame = useRef(0);
  useEffect(() => () => cancelAnimationFrame(nextFrame.current), []);
  useLayoutEffect(() => {
    const root = rootRef.current;
    const drawn = root ? `${root.childElementCount}|${root.textContent}` : null;
    if (drawn === measuredTabs.current) return;
    const first = measuredTabs.current === null;
    measuredTabs.current = drawn;
    const measure = measureRoom;
    cancelAnimationFrame(nextFrame.current);
    if (!first && performance.now() - resizedAt.current < RESIZE_DRAWN_MS) {
      nextFrame.current = requestAnimationFrame(() => flushSync(measure));
    } else holdMeasure(measuredTabs, measure);
  });
  // Moving to another view or source closes the menus; a view just made
  // still opens its settings once it shows, through the moves on the way.
  useEffect(() => {
    setMenu(null);
    if (createdViewFocusRef.current !== newViewSettings.current) newViewSettings.current = null;
  }, [snapshot.contextIdentity]);
  useEffect(() => {
    const viewId = createdViewFocusRef.current;
    if (!viewId || snapshot.activeView.id !== viewId) return;
    createdViewFocusRef.current = null;
    const frame = window.requestAnimationFrame(() => {
      const tab = tabRefs.current.get(viewId);
      tab?.focus();
      if (newViewSettings.current === viewId && !viewsReadOnly && rootRef.current) {
        newViewSettings.current = null; newSettingsCallback.current?.(rootRef.current);
      }
    });
    return () => window.cancelAnimationFrame(frame);
  }, [snapshot.activeView.id, viewsReadOnly]);

  const context = (requestKey: string): DatabaseViewOperationContext => ({
    contextIdentity: snapshot.contextIdentity,
    dataSourceId: snapshot.dataSource.id,
    requestGeneration: snapshot.requestGeneration,
    requestKey,
    signal: lifecycle.signal,
    snapshotIdentity: snapshot.snapshotIdentity,
    viewId: snapshot.activeView.id,
  });
  // A tab as drawn (useDrawnViewTabWidths); one being made by its own name, not "새 보기": no more fold as it is made.
  const foldName = (view: GraphView) => sprintTabName(view, viewDisplayName(view));
  // On a phone the row is the view picker alone; a touch screen wider than one keeps the tabs and takes the title's
  // "⌄": the "⌄" and its "새 보기 추가" are sheets there, the tabs' menus the desktop's popovers.
  const { phone: mobile, touch } = useSidebarLayout(true);
  // Its "+" shows under the pointer, kept until it goes out to something else, and on a tablet once the row is pressed (CSS).
  usePointerStaysWithin(rootRef, !touch && !mobile);
  usePressShowsWithin(rootRef, touch && !mobile);
  // Whether every tab showed when last drawn: once some fold, they all show again only with more room (VIEW_TAB_ROOM).
  const allShown = useRef(true);
  // A wiki's views are its picker alone, on the toolbar's row.
  const projected = mobile || wiki ? { visible: [], overflow: snapshot.views.map(({ id }) => id), collapsed: true }
    : drawnTabs.tabs(snapshot.views, snapshot.activeView.id, line, foldName, allShown.current, !viewsReadOnly && !layoutTab);
  useLayoutEffect(() => { allShown.current = !projected.collapsed && projected.overflow.length === 0; });
  const visible = projected.visible.flatMap((id) => snapshot.views.find((view) => view.id === id) ?? []);
  const overflow = projected.overflow.flatMap((id) => snapshot.views.find((view) => view.id === id) ?? []);

  const tabsState = useTabListState({ items: visible, selectedKey: snapshot.activeView.id,
    onSelectionChange: key => { const view = snapshot.views.find(view => view.id === key); if (view) selectView(view); },
    children: view => <Item key={view.id} textValue={viewDisplayName(view)}>{viewDisplayName(view)}</Item> });
  const { tabListProps } = useTabList({ "aria-label": labels.viewsFor(surfaceDataSourceName(null, { id: "", title: snapshot.displayTitle })), keyboardActivation: "automatic" }, tabsState, rootRef);

  async function run<Result>(
    requestKey: string,
    perform: (owner: DatabaseViewOperationContext) => Result | Promise<Result>,
  ) {
    const owner = context(requestKey);
    try {
      return await perform(owner);
    } catch (error) {
      if (operations.isCurrent(owner) && !owner.signal.aborted) operations.onError(error, owner);
      return undefined;
    }
  }

  function openMenu(kind: NonNullable<MenuState>["kind"], element: HTMLElement, viewId?: string) {
    menuTriggerRef.current = element; goneTabRef.current = null; pressedList.current = false;
    const anchor = popoverRectOf(element)!;
    setMenu((kind === "view" || kind === "title") && viewId ? { kind, viewId, anchor } : { kind: kind as "add" | "overflow" | "titleAdd", anchor });
  }

  function selectView(view: GraphView) {
    setMenu(null);
    void run(`view:select:${view.id}`, (owner) => operations.selectView(view, owner));
  }

  // A view made shows at once, chosen on the press's own frame, and is saved behind it; `made` follows it once,
  // from the adapter as it shows it, else (a list that shows it only once saved) then.
  function makeView(requestKey: string, type: GraphViewType, made: (created: GraphView) => void) {
    let shown = false;
    const show = (created: GraphView) => { if (!shown) { shown = true; made(created); } };
    void run(requestKey, async (owner) => {
      const created = await operations.createView(type, owner, show);
      if (created) show(created);
      return created;
    });
  }

  function createView(type: GraphViewType) {
    setMenu(null);
    makeView(`view:create:${type}`, type, (created) => {
      createdViewFocusRef.current = created.id;
      // A new form asks about its questions instead, with no settings beside it; a new dashboard opens in Edit mode.
      newViewSettings.current = type === "form" || type === "dashboard" ? null : created.id;
      if (type === "dashboard") markDashboardMade(created.id);
      selectView(created);
    });
  }

  // The view's settings, from its tab's "⋯": "보기 편집" opens them, "이름
  // 바꾸기" with its name chosen to type over, and "데이터베이스 ›" at its
  // "데이터베이스" screen.
  function openSettings(view: GraphView, nameFirst: boolean, database = false) {
    setMenu(null);
    if (view.id !== snapshot.activeView.id) selectView(view);
    // The name chosen whole, what is typed from the press going in (focusOpenedField): the settings mount a few frames later, and the closing menu hands focus back to the tab first — the name takes it back for a few frames.
    const nameField = () => document.querySelector<HTMLInputElement>("[data-view-settings-name]");
    if (nameFirst) focusOpenedField(nameField, { select: true, from: 2, frames: 30 });
    window.requestAnimationFrame(() => {
      if (!rootRef.current) return;
      onViewSettings?.(rootRef.current, database ? "database" : undefined);
      const keepName = (tries: number, held: number) => {
        const name = nameField(), active = document.activeElement; if (name && (!active || active === document.body || rootRef.current?.contains(active))) name.focus();
        if (tries > 0 && held < 6) window.requestAnimationFrame(() => keepName(tries - 1, name ? held + 1 : held));
      };
      if (nameFirst) keepName(30, 0);
    });
  }

  async function moveView(view: GraphView, delta: -1 | 1) {
    const ordered = [...snapshot.views];
    const index = ordered.findIndex(({ id }) => id === view.id);
    const target = index + delta;
    if (index < 0 || target < 0 || target >= ordered.length) return;
    [ordered[index], ordered[target]] = [ordered[target], ordered[index]];
    const changed = ordered.map((item, position) => ({ ...item, position: String(position).padStart(6, "0") }));
    await run(`view:reorder:${view.id}`, (owner) => operations.updateViews(changed, owner, true));
  }

  // The copy, "<name> (1)" however many copies there are already (copyName), shows at once with its settings open and its name
  // chosen. Its name and settings are written right after it and show with it.
  function duplicateView(view: GraphView) {
    setMenu(null);
    const name = copyName(viewDisplayName(view));
    if (copyViewBeside(dataSources, view, name)) return;
    makeView(`view:duplicate:${view.id}`, view.type, (created) => {
      createdViewFocusRef.current = created.id;
      void run(`view:duplicate-config:${created.id}`, (owner) => operations.updateViews(
        [{ ...created, name, config: { ...view.config } }], owner));
      if (viewsReadOnly && !lockHeld) selectView(created);
      else openSettings(created, !viewsReadOnly);
    });
  }

  // A view asks before it goes, and says it went. Its menu stays open under the question: kept when it is
  // cancelled, and a views list stays open when its view is gone, a phone's too, its "보기 옵션" going back to it.
  // What it asks, a source's last view its source too: askViewDeletion.
  async function deleteView(view: GraphView) {
    // A view that took no name of its own, its layout's, goes unnamed.
    const name = viewOwnName(view).trim();
    const goes = await askViewDeletion(snapshot.views, view, dataSources);
    if (!goes) return;
    // Its tab's menu leaves the focus on the page, not on the tab going (the tab list would hand it to the
    // one beside it, ringed by the next menu closed by a key).
    goneTabRef.current = tabRefs.current.get(view.id) ?? null;
    // Gone from the views list, the list stays open with nothing in it focused, its search unringed, and the
    // next letter typed goes nowhere.
    if (listActions?.viewId === view.id) setListActions(null);
    else setMenu(current => current?.kind === "overflow" ? current : mobile && current?.kind === "view" ? { kind: "overflow", anchor: current.anchor } : null);
    // Its source gone too, its tab goes with it (useDataSourceTrash).
    if (goes === "source") {
      const source = dataSources?.own.find(({ id }) => id === view.dataSourceId);
      if (source) await sendSourceToTrash(source.id, surfaceDataSourceName(dataSources, source));
      return;
    }
    const deleted = await run(`view:delete:${view.id}`, async (owner) => { await operations.deleteView(view, owner); return true; });
    if (deleted) notify(labels.viewDeleted(name), "success");
  }

  // What a wiki's Home asked of these views as it brought them up (WikiHomeViewPicker).
  useEffect(() => {
    const request = wiki?.takeRequest();
    if (!request) return;
    if ("create" in request) { void createView(request.create); return; }
    const view = snapshot.views.find(({ id }) => id === request.viewId);
    if (view) tabActions(view).find(({ id }) => id === request.action)?.act();
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // A form's "양식 삭제" and "기존 데이터 소스 연결하기" ask here (lib/viewTabRequests).
  useViewTabRequests({ databaseId: dataSources?.databaseId, views: snapshot.views, readOnly: viewsReadOnly, atLimit: Boolean(atViewLimit), deleteView, createView });

  // A view tab's "⋯": rename, how the tabs show, the view's settings and its
  // database; its link, the view as a sidebar section — dimmed on the Sprint
  // board, as is renaming its current sprint's view, a linked source's own
  // database or an inline database's own page, and its title hidden or shown
  // wherever it has one; duplicate, and delete while the database has
  // another view. Its "데이터베이스 ›" points the view at another data source,
  // which Leafen's views don't do: it names the database, as the view
  // settings do.
  function tabActions(view: GraphView): DatabaseViewAction[] {
    const inline = snapshot.placement === "inline" && !ownPage, titleHidden = view.config.showDataSourceTitle === false;
    const linked = dataSources?.linked.find(({ dataSourceId }) => dataSourceId === view.dataSourceId);
    const source = viewSourceNamed(dataSources, view, snapshot.dataSource);
    const linkedBeside = linked ? sourceGoesBeside(dataSources, "linked") : null;
    // A dashboard's opens alone from its toolbar's "⤢" only.
    const opens = linked ? linked.href : inline && view.type !== "dashboard" ? fullPageHref : null;
    const shared: DatabaseViewAction[] = [
      ...(onCopyViewLink ? [{ line: "view-link" as const, id: "link", label: labels.copyViewLink, icon: <LinkIcon size="regular" />, act: () => { setMenu(null); onCopyViewLink(view.id); } }] : []),
      // A view no sidebar section can show has its row faded, a grouped view's, a calendar's or a map's with a tip saying
      // why (sidebarViewDimmed).
      ...(addToSidebar ? [{ line: "to-sidebar" as const, id: "sidebar", label: labels.addViewToSidebar, icon: <MenuIcon size="regular" />,
        ...(sprintBoard ? { disabled: true, reason: undefined } : sidebarViewDimmed(view, labels)),
        act: () => { setMenu(null); addToSidebar(view); } }] : []),
      ...(opens ? [{ line: "full" as const, id: "fullPage", label: linked ? labels.openSourceDatabase : labels.openAsFullPage, icon: <ArrowUpRightIcon size="regular" />,
        act: () => { setMenu(null); router.push(opens); } }] : []),
      // The database's title for all its tabs at once (databaseTitleShown.ts); a dashboard's from its settings alone.
      ...(!pageTitleNamesSource && view.type !== "dashboard" ? [{ line: "title-shown" as const, id: "title", label: titleHidden ? labels.showDataSourceTitle : labels.hideDataSourceTitle, icon: <EyeIcon size="regular" weight="regular" />,
        act: () => {
          setMenu(null);
          void run(`view:title:${view.id}`, (owner) => operations.updateViews([{ ...view, config: { ...view.config, showDataSourceTitle: titleHidden ? undefined : false } }], owner, true));
        } }] : []),
    ];
    // As in its settings (viewSourceSwitchable).
    const switchable = viewSourceSwitchable(dataSources, view.dataSourceId, structureLocked || viewsReadOnly);
    const actions: DatabaseViewAction[] = [
      { line: "rename", id: "rename", label: labels.renameView, icon: <Pencil size="regular" />, disabled: sprintNames.has(view.id), act: () => openSettings(view, true) },
      { line: "tabs-as", id: "display", label: labels.showTabsAs, icon: <PaintBrushIcon size="regular" />, next: true, open: Boolean(displayRow),
        act: () => setDisplayRow(menuRef.current?.querySelector<HTMLElement>('[data-view-action="display"]') ?? null) },
      { line: "edit", id: "edit", label: labels.editView, icon: <SlidersIcon size="regular" />, act: () => openSettings(view, false) },
      // A dashboard draws from its widgets' sources, naming none of its own.
      ...(view.type === "dashboard" ? [] :
        [{ line: "source" as const, id: "database", label: labels.database,
          meta: source?.name, metaLinked: Boolean(linked),
          icon: <DataPathIcon size="regular" />,
        next: switchable, disabled: !switchable, act: () => openSettings(view, false, true) }]),
      ...shared,
      { line: "duplicate", id: "duplicate", label: labels.duplicateView, icon: <Copy size="regular" />, act: () => void duplicateView(view),
        ...(linkedBeside ? { note: linkedBeside.words, disabled: !linkedBeside.room } : { disabled: Boolean(atViewLimit), reason: atViewLimit }) },
      ...(viewDeletable(snapshot.views, view) ? [{ line: "delete" as const, id: "delete", label: labels.deleteView, icon: <Trash size="regular" />, danger: true, act: () => void deleteView(view) }] : []),
    ];
    // A wiki's view keeps its name, settings, link, copy and deleting: no tabs to show, no other database.
    return wiki ? actions.filter(({ id }) => WIKI_VIEW_ACTIONS.has(id)) : actions;
  }

  // The chosen tab's menu for someone who can't edit the views: "다음과 같이 표시
  // ›" (theirs alone) and "보기 링크 복사";
  // a published site's visitor has the link alone.
  function readerActions(view: GraphView): DatabaseViewAction[] {
    return [
      ...(signedIn ? [{ line: "tabs-as" as const, id: "display", label: labels.showTabsAs, icon: <PaintBrushIcon size="regular" />, next: true, open: Boolean(displayRow),
        act: () => setDisplayRow(menuRef.current?.querySelector<HTMLElement>('[data-view-action="display"]') ?? null) }] : []),
      ...(onCopyViewLink ? [{ line: "view-link" as const, id: "link", label: labels.copyViewLink, icon: <LinkIcon size="regular" />,
        act: () => { setMenu(null); onCopyViewLink(view.id); } }] : []),
    ];
  }

  // The actions "⋯" beside the title gives a database's one view:
  // its link and copy; the database — a linked source's own, "데이터 소스 보기", its title, its icon and its
  // pages' layout; hiding the title, for all its tabs (databaseTitleShown.ts). With several tabs, each
  // with its own "⋯", the title's starts at the database; a touch screen's "⌄" keeps them all
  // (PhoneViewMenus).
  function titleActions(view: GraphView) {
    const blockId = snapshot.block.id, viewRows = snapshot.views.length === 1 || mobile || touch;
    const layoutPageId = snapshot.dataSource.pageId ?? snapshot.layoutPageId;
    const linked = dataSources?.linked.find(({ dataSourceId }) => dataSourceId === view.dataSourceId);
    const opens = linked ? linked.href : fullPageHref;
    return [
      ...(viewRows && onCopyViewLink ? [{ line: "view-link" as const, id: "link", label: labels.copyViewLink, icon: <LinkIcon size="small" />,
        act: () => { setMenu(null); onCopyViewLink(view.id); } }] : []),
      ...(viewRows ? [{ line: "duplicate" as const, id: "duplicate", label: labels.duplicateView, icon: <Copy size="small" />, disabled: Boolean(atViewLimit), reason: atViewLimit, act: () => void duplicateView(view) }] : []),
      ...(opens ? [{ line: "full" as const, id: "database", label: linked ? labels.viewDataSource : labels.viewDatabase, icon: <ArrowUpRightIcon size="small" />,
        act: () => { setMenu(null); router.push(opens); } }] : []),
      ...(blockId ? [
        { line: "rename" as const, id: "title", label: labels.editTitle, icon: <Pencil size="small" />,
          act: () => { setMenu(null); requestInlineDatabase(blockId, "title"); } },
        { line: "icon" as const, id: "icon", label: labels.editIcon, icon: <SmileIcon size="small" />,
          act: () => { const row = menuRef.current?.querySelector('[data-view-action="icon"]')?.getBoundingClientRect(); setMenu(null); requestInlineDatabase(blockId, "icon", row); } },
      ] : []),
      // An inline database's pages too, from the page it sits on.
      ...(signedIn && !viewsReadOnly && layoutPageId ? [{ line: "customize" as const, id: "layout", label: labels.editLayout, icon: <PageLayoutIcon size="small" />,
        act: () => { setMenu(null); requestPageLayoutBuilder({ pageId: layoutPageId, dataSourceId: snapshot.dataSource.id }); } }] : []),
      { line: "title-shown" as const, id: "hide", label: labels.hideTitle, icon: <EyeSlashIcon size="small" />,
        act: () => {
          setMenu(null);
          void run(`view:hide-title:${view.id}`, (owner) => operations.updateViews([{ ...view, config: { ...view.config, showDataSourceTitle: false } }], owner, true));
        } },
    ];
  }

  // A dragged tab takes the place of the tab it is dropped on, a step of ⌘Z. A view tab drags along this
  // database's tabs only and lands on the side of the tab it is dropped on.
  const tabsId = useId();
  const viewReorder = useDragReorder(`database-view-tab:${tabsId}`,
    (sourceId, targetId, side) => { void dropView(sourceId, targetId, side); }, { axis: "horizontal" });
  async function dropView(sourceId: string, targetId: string, side: "before" | "after") {
    if (!sourceId || sourceId === targetId) return;
    const ordered = [...snapshot.views];
    const sourceIndex = ordered.findIndex(({ id }) => id === sourceId);
    if (sourceIndex < 0) return;
    const [moved] = ordered.splice(sourceIndex, 1);
    const targetIndex = ordered.findIndex(({ id }) => id === targetId);
    if (targetIndex < 0) return;
    ordered.splice(targetIndex + (side === "after" ? 1 : 0), 0, moved);
    if (ordered.every((view, index) => view.id === snapshot.views[index]?.id)) return;
    await run(`view:drop:${sourceId}:${targetId}`, (owner) => operations.updateViews(
      ordered.map((item, position) => ({ ...item, position: String(position).padStart(6, "0") })),
      owner, true,
    ));
  }

  function tab(view: GraphView) {
    const active = view.id === snapshot.activeView.id;
    const reorder = viewReorder.row(view.id, () => true, !viewsReadOnly);
    return (
      <div key={view.id} className={styles.viewTabWrap} data-view-tab-wrap data-active={active ? "true" : undefined}
        {...reorder} data-drag-over={reorder["data-drop-side"] ? "true" : undefined}
        // Alt+←/→ moves a tab along, as dragging does: the menu has no move rows.
        onKeyDownCapture={event => {
          if (viewsReadOnly || !event.altKey || event.metaKey || event.ctrlKey || (event.key !== "ArrowLeft" && event.key !== "ArrowRight")) return;
          event.preventDefault(); event.stopPropagation();
          void moveView(view, arrowAlongRow(event.key, event.currentTarget) === "ArrowLeft" ? -1 : 1);
        }}>
        <NativeDatabaseViewTab view={view} source={viewTabSource(dataSources, view, snapshot.dataSource, snapshot.views)} state={tabsState}
          panelId={panelId} active={active} display={tabDisplay} movable={!viewsReadOnly}
          menuOpen={menu?.kind === "view" && menu.viewId === view.id}
          onOpenMenu={!viewsReadOnly || (snapshot.readOnly && readerActions(view).length > 0)
            ? (element) => openMenu("view", element, view.id) : undefined}
          register={element => { if (element) tabRefs.current.set(view.id, element); else tabRefs.current.delete(view.id); }} />
      </div>
    );
  }

  // Under what opened it, or over it where only that side has room. A touch
  // screen wider than a phone opens a view's own menu as the phone's "보기
  // 옵션" sheet in its middle, and the row's "+" as "새 보기 추가". The "N개 더 보기" list a press opened leaves the focus on the page as it closes.
  const sheetMenu = Boolean(menu) && (mobile || (touch && menu?.kind !== "overflow"));
  const menuPlace = usePopoverPlacement(
    menuRef, menu && !sheetMenu ? (size, viewport) => placeAround(menu.anchor, size, viewport, { gap: 4 }) : null, [menu], undefined,
    { kind: "menu", onEscape: () => setMenu(null), onOutsidePress: () => setMenu(null), returnFocusRef: menuTriggerRef, inside: () => [menuTriggerRef.current],
      shouldRestoreFocus: () => !pressedList.current && (!goneTabRef.current || goneTabRef.current !== menuTriggerRef.current) },
  );
  const listView = menu?.kind === "overflow" && listActions ? snapshot.views.find(({ id }) => id === listActions.viewId) : undefined;
  // A wiki's database takes no other data source; its Home leads its views. Nor does one from a reader who may not
  // change its sources (sourcesChange).
  const addSource = !wiki && !viewsReadOnly && dataSources?.sourcesChange && !dataSources.readOnly ? () => { setMenu(null); void run("source:add", () => dataSources.add()); } : undefined;
  // A touch screen offers no form, as its sheets.
  const addTypes = wiki ? WIKI_ADD_VIEW_TYPES : touch ? PHONE_ADD_VIEW_TYPES
    : databaseLinksSource(snapshot.block, snapshot.dataSource.id) ? LINKED_ADD_VIEW_TYPES : ADD_VIEW_TYPES;
  // Ten layouts, without the form, go five to a row; eleven four.
  const addWide = !addTypes.includes("form");
  const lead: ViewListLead | undefined = wiki && { id: WIKI_HOME_VIEW_ID, label: wiki.homeLabel, icon: <FileText pixels={20} aria-hidden="true" />,
    current: false, index: wiki.homeIndex, onSelect: () => { setMenu(null); wiki.chooseHome(); }, actionsOpen: listActions?.viewId === WIKI_HOME_VIEW_ID,
    onActions: (element) => setListActions(current => current?.anchor === element ? null : { viewId: WIKI_HOME_VIEW_ID, anchor: element }) };
  const activeMenuView = menu?.kind === "view" || menu?.kind === "title"
    ? snapshot.views.find(({ id }) => id === menu.viewId)
    : undefined;
  // A phone's are sheets (at 375px): the title's "⌄" holds "새 보기 추가" first; a reader keeps its link and
  // database; a locked database's list (its tabs opening no menu) and a visitor's have the views alone, no "⋯",
  // a published database's in iOS Safari too.
  const phoneTitleActions = (view: GraphView) => viewsReadOnly
    ? titleActions(view).filter(({ id }) => id === "link" || id === "database")
    : [{ line: "add" as const, id: "add", label: labels.addNewView, icon: <Plus size="small" />, disabled: Boolean(atViewLimit), reason: atViewLimit,
      act: () => setMenu((current) => current && { kind: "titleAdd", anchor: current.anchor }) },
      ...titleActions(view)];
  const phoneMenus = menu && sheetMenu ? (
    <PhoneViewMenus kind={menu.kind} view={activeMenuView} views={snapshot.views} activeId={snapshot.activeView.id} addTypes={PHONE_ADD_VIEW_TYPES} lead={lead} wide={!mobile}
      titleActions={phoneTitleActions} viewActions={(view) => !viewsReadOnly ? tabActions(view) : signedIn && snapshot.readOnly ? readerActions(view) : []}
      onDisplay={setTabDisplay} onSelect={selectView} onCreate={viewsReadOnly ? undefined : (type) => void createView(type)}
      onAddSource={addSource} addDisabled={Boolean(atViewLimit)}
      onOpen={(kind, viewId) => setMenu((current) => current && ((kind === "view" || kind === "title") && viewId
        ? { kind, viewId, anchor: current.anchor } : { kind: kind as "add" | "overflow" | "titleAdd", anchor: current.anchor }))}
      onClose={() => setMenu(null)} />
  ) : null;
  const layer = phoneMenus ? (mobile ? phoneMenus : <TouchSheetLayout>{phoneMenus}</TouchSheetLayout>)
    : menu && typeof document !== "undefined" ? createPortal(
    <>
      <Backdrop under="menu"
        className={styles.menuBackdrop}
        style={popoverBackdropStyle(menuPlace)}
      />
      <div
        className={`${styles.viewMenu} ${menu.kind === "add" || menu.kind === "titleAdd" ? styles.titleAddViewMenuPanel : styles.viewTabMenu}`}
        data-wide={(menu.kind === "add" || menu.kind === "titleAdd") && addWide ? "true" : undefined}
        data-view-overflow-menu={menu.kind === "overflow" ? "true" : undefined}
        data-view-tab-menu={menu.kind === "view" ? "true" : undefined} data-view-title-menu={menu.kind === "title" ? "true" : undefined}
        data-add-view-menu={menu.kind === "add" || menu.kind === "titleAdd" ? "true" : undefined}
        ref={menuRef}
        style={{ position: "fixed", ...popoverPlacementStyle(menuPlace) }}
      >
        {menu.kind === "overflow" && <DatabaseViewList views={[...snapshot.views]} activeId={snapshot.activeView.id} lead={lead}
          readOnly={viewsReadOnly} actionsOpen={listActions?.viewId} onReorder={wiki?.reorder ?? ((source, target, side) => void dropView(source, target, side))}
          onActions={(view, element) => setListActions(current => current?.anchor === element ? null : { viewId: view.id, anchor: element })}
          onAddSource={addSource} addRefusal={atViewLimit}
          label={projected.collapsed ? labels.viewsFor(surfaceDataSourceName(null, { id: "", title: snapshot.displayTitle })) : labels.moreViews(overflow.length)}
          open={Boolean(menuPlace)} onSelect={selectView}
          onAddView={!viewsReadOnly ? setAddRow : undefined} />}
        {menu.kind === "overflow" && addRow && <DatabaseViewAddBeside row={addRow} types={addTypes} wide={addWide}
          onCreate={type => void createView(type)} onClose={() => {
            setAddRow(null);
            (addRow.closest("[data-view-overflow-menu]")?.querySelector<HTMLElement>("input") ?? addRow).focus();
          }} />}
        {(menu.kind === "add" || menu.kind === "titleAdd") && <DatabaseAddViewChoices types={addTypes} heading={labels.addNewView}
          className={styles.titleAddViewGrid} itemClassName={styles.inlineAddViewType}
          open={Boolean(menuPlace)} onCreate={type => void createView(type)}
          onAddSource={addSource} />}
        {menu.kind === "title" && activeMenuView && <DatabaseViewActionChoices key={activeMenuView.id}
          open={Boolean(menuPlace)} label={labels.openActions(viewDisplayName(activeMenuView))} actions={lockHeldTitleActions(titleActions(activeMenuView), lockHeld)} />}
        {menu.kind === "view" && activeMenuView && <DatabaseViewActionChoices key={activeMenuView.id}
          open={Boolean(menuPlace)} label={labels.openActions(viewDisplayName(activeMenuView))}
          actions={viewsReadOnly ? readerActions(activeMenuView) : tabActions(activeMenuView)} />}
        {menu.kind === "overflow" && listActions && listView && <DatabaseViewActionsBeside key={listView.id} anchor={listActions.anchor}
          onClose={() => { setDisplayRow(null); setListActions(null); }}>
          {open => <DatabaseViewActionChoices open={open} label={labels.openActions(viewDisplayName(listView))}
            actions={viewsReadOnly ? readerActions(listView) : tabActions(listView)} />}
        </DatabaseViewActionsBeside>}
        {/* Home's "⋯" holds "이름 바꾸기" alone. */}
        {menu.kind === "overflow" && wiki && lead && listActions?.viewId === WIKI_HOME_VIEW_ID && <DatabaseViewActionsBeside anchor={listActions.anchor}
          onClose={() => setListActions(null)}>
          {open => <DatabaseViewActionChoices open={open} label={labels.openActions(lead.label)} actions={[{ line: "rename" as const, id: "rename", label: labels.renameView,
            icon: <Pencil size="regular" />, act: () => { setListActions(null); setMenu(null); wiki.renameHome(); } }]} />}
        </DatabaseViewActionsBeside>}
        {(menu.kind === "view" || listView) && displayRow && <DatabaseViewTabDisplayChoices row={displayRow} value={tabDisplay}
          onChoose={display => { setTabDisplay(display); setMenu(null); }} onClose={() => setDisplayRow(null)} />}
      </div>
    </>,
    document.body,
  ) : null;

  const titleChevron = (mobile || touch) && !layoutTab && phoneTitleActions(snapshot.activeView).length ? (
    <div className={styles.viewTitleTools} data-view-title-tools data-phone="true">
      <button type="button" className={styles.viewTitleTool} aria-label={labels.collectionActions} aria-haspopup="dialog"
        aria-expanded={menu?.kind === "title"} onClick={(event) => openMenu("title", event.currentTarget, snapshot.activeView.id)}>
        <ChevronDown size="small" />
      </button>
    </div>
  ) : null;

  // Over the title, "+" adds a view and "⋯" opens the view's actions, shown
  // while the pointer is on the row; a row narrowed to its few tools keeps
  // "+" alone (CSS).
  // With several tabs "⋯" alone, in the slot after the title its view gives (DatabaseTitleToolsSlot), and under a lock
  // alone (lockHeldTitleActions); a touch screen's title has one "⌄" after it.
  const titleTools = mobile || touch ? titleChevron : (!viewsReadOnly || lockHeld) && !layoutTab ? <DatabaseTitleTools addLabel={labels.addView} addTip={labels.addNewView}
    actionsLabel={labels.collectionActions} addOpen={menu?.kind === "titleAdd"} actionsOpen={menu?.kind === "title"}
    onAdd={titleRow && !viewsReadOnly ? (opener) => openMenu("titleAdd", opener) : undefined} onActions={(opener) => openMenu("title", opener, snapshot.activeView.id)} /> : null;
  if (titleRow) return <>{titleTools}{layer}</>;

  return (
    <>
      <div {...tabListProps} ref={rootRef} className={styles.viewTabs} data-view-tabs
        data-making-view={snapshot.views.some((view) => view.id === creating) ? "true" : undefined}
        onFocus={event => {
          if ((event.target as Element).closest("[data-view-tab]")) tabListProps.onFocus?.(event);
          else tabsState.selectionManager.setFocused(false);
        }}
        // The arrow keys move between no tabs and choose no view.
        onKeyDown={undefined}>
        {visible.map(tab)}
        {projected.collapsed ? (
          <DatabaseViewPicker view={snapshot.activeView} source={viewTabSource(dataSources, snapshot.activeView, snapshot.dataSource, snapshot.views)}
            name={tabName(snapshot.activeView)} phone={mobile} wiki={Boolean(wiki)} open={menu?.kind === "overflow"}
            onOpen={(event) => { if (menu?.kind !== "overflow" && wiki?.onTrigger?.()) return; openMenu("overflow", event.currentTarget); }} />
        ) : overflow.length > 0 && (
          <div className={`${styles.viewTabWrap}`} data-view-overflow-wrap data-folded-tabs={overflow.length}>
            <button type="button" className={`${styles.viewTab} ${styles.viewOverflowButton}`} aria-haspopup="menu" aria-expanded={menu?.kind === "overflow"}
              data-press-keeps-focus onClick={(event) => { openMenu("overflow", event.currentTarget); pressedList.current = event.detail > 0; }}>
              <span>{labels.moreViews(overflow.length)}</span>
            </button>
          </div>
        )}
        {/* With "N개 더 보기" the list holds "+ 새 보기" instead;
            otherwise a round "+" after the tabs while the pointer is over them. */}
        {!viewsReadOnly && !projected.collapsed && overflow.length === 0 && (
          <div className={styles.addViewWrap}>
            <button type="button" className={styles.addView} aria-label={labels.addView} title={labels.addNewView} aria-haspopup="dialog"
              aria-expanded={menu?.kind === "add"} data-add-view-opener data-press-keeps-focus onClick={(event) => openMenu("add", event.currentTarget)}>
              <Plus size="small" />
            </button>
          </div>
        )}
      </div>
      {titleActionsSlot && titleTools ? createPortal(titleTools, titleActionsSlot) : null}
      {layer}
    </>
  );
}

import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { GraphBlock, GraphDataSource, GraphProperty, GraphRow, GraphView, GraphViewType } from "@/contentGraph";
import { DatabaseFullPageLinkContext, DatabaseNamesAddressContext, DatabaseOwnPageContext } from "@/components/database/databaseFullPageLink";
import {
  DatabaseEmptyRowsContext, DatabaseGroupTrashContext, DatabaseNewRowControlContext, DatabaseOwnValueContext,
  DatabaseRowsAddableContext, DatabaseSearchableContext, DatabaseSettingsFootContext, DatabaseSourceSettingsContext
} from "@/components/database/databaseNewRowControl";
import { NativeDatabaseViewMount } from "@/components/database/NativeDatabaseViewMount";
import { projectRows } from "@/components/database/viewRowProjection";
import { DatabaseLockContext, DatabaseStructureLockContext, type DatabaseLockControls } from "../database/databaseStructureLock";
import type { DatabaseMyTask, DatabaseMyTaskSource } from "@/databaseToolbarConfigWire.generated";
import { newId } from "@/lib/ids";
import { useProductToast } from "@/lib/productToast";
import { chosenDatabaseView, useDatabaseViewChoices, writeDatabaseViewChoice } from "@/lib/databaseViewChoice";
import { rememberRowUntitledNames } from "@/lib/untitledRowNames";
import type { NativeDatabaseViewProductAdapter } from "@/lib/nativeDatabaseViewProductAdapter";
import type { NativeBoardProductAdapter } from "@/lib/nativeBoardProductAdapter";
import type { NativeTableProductAdapter } from "@/lib/nativeTableProductAdapter";
import type { TitleValue } from "@/lib/titleMerge";
import { currentUserFilterValue } from "@/shared/database/queryFilterPolicy";
import type { Session } from "@/types";
import { MyTaskSourceValue } from "./MyTaskSourcePath";
import { useTaskEditsShownAtOnce } from "./useTaskEditsShownAtOnce";
import { useMyTasksUndo, type MyTasksStep } from "./useMyTasksUndo";
import { stepsTogether, useMyTaskWrites } from "./useMyTaskWrites";
import { useMyTaskMaking } from "./useMyTaskMaking";
import { useMyTasksTrash, type MyTaskShown } from "./useMyTasksTrash";
import { myTasksTimelineAdapter } from "./myTasksTimeline";
import { fitMyTaskViews, orderAsList, orderKept, ownOrderKept, taskIdsNewestFirst, withOrder, withOwnRowOrder, type MyTaskViewOrder } from "./myTasksViewOrder";
import { myTasksDropGroupOf, type MyTasksPlacing } from "./myTasksDropGroup";
import { changeMyTasksCover } from "./myTasksCover";
import { useMyTaskViews } from "./myTaskViewsKept";
import { withViewsChanged } from "./myTaskViewsMerge";
import { MyTaskViewsFailed } from "./MyTaskViewsFailed";
import type { MyTasksCover } from "./MyTasksHead";
import { ASSIGNEE, CREATED_BY, CREATED_TIME, DUE, EDITED_BY, EDITED_TIME, GROUP_COLORS, GROUPS, groupOf, LIST_ORDER, MY_TASKS_PATH,
  MY_TASKS_TAB_ICON, SOURCE, STATUS, TABLE_ORDER, taskRow, TITLE, withAssigneeAsMe,
  withSystemProperties, withTableOrder, withTabIcon, type Group } from "./myTaskRows";
import { switchedLayoutConfig } from "../database/viewLayoutDefaults";

/**
 * "내 작업": a database view of its
 * own over the sources — a list by default, its layout, properties, filters,
 * sorts, groups and order of tasks the view's, more views beside it, kept for the person. Its
 * status is the three groups, whatever a source calls them, and what is
 * changed here goes to the task's own database.
 */
export function MyTasksDatabaseView({ session, workspaceId, tasks, sources, newRowControl, emptyRows = null, sourceSettings,
  settingsFoot, widgetHead = null, waiting = null, onLockControls, onFavorite, onCover, onOpenRow, onChanged, onTaskMade }: {
  session: Session;
  workspaceId: string;
  tasks: readonly DatabaseMyTask[];
  sources: readonly DatabaseMyTaskSource[];
  newRowControl: ReactNode;
  /** What its list shows with no task to show (none while it has no source, the page's own "출처 없음" standing there). */
  emptyRows?: ((addRow?: () => void) => ReactNode) | null;
  /** The view's settings' "작업 출처", in place of a database's rows, and "작업이 보이지 않나요?" after its lock. */
  sourceSettings: ReactNode;
  settingsFoot: ReactNode;
  /**
   * Home's widget: its first view alone, its tools in the widget's head and
   * "전체 페이지로 열기" to the page.
   */
  widgetHead?: HTMLElement | null;
  /** The lock and the star, for the page's top bar to show. */
  onLockControls(controls: DatabaseLockControls): void;
  onFavorite(favorite: boolean, change: (favorite: boolean) => void): void;
  /** The page's cover, which its first view keeps as it keeps the star, for the page's head to show and change. */
  onCover?(cover: MyTasksCover): void;
  /** What stands in its place until the person's views are there (myTaskViewsKept.ts). */
  waiting?: ReactNode;
  onOpenRow(rowId: string): void;
  onChanged(): void;
  /** A task made here, or brought back from the trash, shown before the tasks are read again. */
  onTaskMade: MyTaskShown;
}) {
  const { t } = useTranslation("myTasks");
  const { t: tType } = useTranslation("propertyTypes");
  const { notify } = useProductToast();
  const sourceId = `my-tasks:${workspaceId}`;
  const source = useMemo<GraphDataSource>(() => ({ id: sourceId, title: t("title") }), [sourceId, t]);
  const me = session.user.id;
  // Each group has its own option and its sources' statuses' options, whose names their chips show;
  // a group's own stands for it, so a filter lists the group alone, and a view by option, a pick neither (statusOptionsByOption).
  // The options come in one order whatever order tasks are read or sources picked in: the oldest database's first, each in its own order in its group, one named alike
  // once; then any a task carries that its source's status no longer lists.
  const statusConfig = useMemo(() => {
    const named = new Map<string, { id: string; name: string; color: string; group: Group }>();
    const gather = (group: Group, name: string, color: string) => {
      const id = `${group}|${name}`;
      if (name && !named.has(id)) named.set(id, { id, name, color: color || GROUP_COLORS[group], group });
    };
    const oldestFirst = [...sources].sort((left, right) =>
      (left.createdAt ?? 0) - (right.createdAt ?? 0) || left.dataSourceId.localeCompare(right.dataSourceId));
    for (const source of oldestFirst) for (const option of source.statusOptions ?? []) gather(option.group, option.name, option.color);
    for (const task of tasks) gather(groupOf(task), task.statusName, task.statusColor);
    // Each task's status is picked from its own database's options, in its order (statusRowOptions.ts); a checkbox's lists none.
    const own = new Map(sources.map((source) => [source.dataSourceId, (source.statusOptions ?? []).map(({ group, name }) => `${group}|${name}`)]));
    const rowOptionIds = Object.fromEntries(tasks.flatMap((task): Array<[string, string[]]> => own.get(task.dataSourceId)?.length ? [[task.rowId, own.get(task.dataSourceId)!]] : []));
    return {
      rowOptionIds,
      options: [...GROUPS.map((id) => ({ id: `${id}|`, name: t(`group.${id}`), color: GROUP_COLORS[id], standsForGroup: true })), ...named.values()],
      statusGroups: GROUPS.map((id) => ({ id, name: t(`group.${id}`), color: GROUP_COLORS[id],
        optionIds: [`${id}|`, ...[...named.values()].filter((option) => option.group === id).map((option) => option.id)] })),
    };
  }, [sources, t, tasks]);
  const properties = useMemo<GraphProperty[]>(() => [
    { id: TITLE, dataSourceId: sourceId, type: "title", name: t("taskName"), position: "a0", config: {} },
    { id: STATUS, dataSourceId: sourceId, type: "status", name: t("status"), position: "a1", config: statusConfig },
    { id: ASSIGNEE, dataSourceId: sourceId, type: "person", name: t("assignee"), position: "a2", config: {} },
    { id: DUE, dataSourceId: sourceId, type: "date", name: t("dueDate"), position: "a3", config: {} },
    // Its source is no text of the task's: named by the location arrow wherever it is named, as where a task comes from.
    { id: SOURCE, dataSourceId: sourceId, type: "rich_text", name: t("source"), position: "a4", config: { icon: "location:gray" } },
    // Each task's page's own maker and last editor, and when (taskRow), named by their kinds.
    { id: CREATED_BY, dataSourceId: sourceId, type: "created_by", name: tType("labels.created_by"), position: "a5", config: {} },
    { id: CREATED_TIME, dataSourceId: sourceId, type: "created_time", name: tType("labels.created_time"), position: "a6", config: {} },
    { id: EDITED_TIME, dataSourceId: sourceId, type: "last_edited_time", name: tType("labels.last_edited_time"), position: "a7", config: {} },
    { id: EDITED_BY, dataSourceId: sourceId, type: "last_edited_by", name: tType("labels.last_edited_by"), position: "a8", config: {} },
  ], [sourceId, statusConfig, t, tType]);
  const latestProperties = useRef(properties);
  latestProperties.current = properties;
  // A task without a title goes by its own database's default template's name.
  useMemo(() => rememberRowUntitledNames(tasks.map((task) => ({ id: task.rowId, untitledName: task.untitledName }))), [tasks]);
  const byRow = useMemo(() => new Map(tasks.map((task) => [task.rowId, task])), [tasks]);
  const latestTasks = useRef(byRow);
  latestTasks.current = byRow;
  // Each change made here is a step of the page's ⌘Z, put back through the way it was made.
  const recordStep = useMyTasksUndo(sourceId);
  const { gone, trashAsks, trashAskAhead, deleteRows, taskMadeStep } = useMyTasksTrash({ session, sources, list: tasks, tasks: latestTasks, recordStep, onChanged, onTaskShown: onTaskMade });
  // What is changed here shows at once, before the server has it (useTaskEditsShownAtOnce).
  const { shown: shownEdits, write: writeShown } = useTaskEditsShownAtOnce(tasks, onChanged);
  const rows = useMemo<GraphRow[]>(() => tasks.filter(({ rowId }) => !gone.has(rowId))
    .map((task, index) => taskRow(task, sourceId, `a${String(index).padStart(6, "0")}`, shownEdits.get(task.rowId)?.values)), [gone, shownEdits, sourceId, tasks]);
  const firstView = useMemo<GraphView>(() => ({
    id: `${sourceId}:list`, dataSourceId: sourceId, containerId: sourceId, type: "list", name: t("viewName"), position: "a0",
    config: {
      // Its tab's checkbox, and its filters folded until the filter button opens them.
      icon: MY_TASKS_TAB_ICON, filterBarHidden: true,
      // What it shows — its status, when it is due and where it comes from — in its list's order, its status first; who it
      // is assigned to and who made and last changed it and when after them, hidden. Made a table, the task comes first
      // (TABLE_ORDER).
      statusCheckboxPropertyId: STATUS, tasksAcrossSources: true, visibleProperties: [STATUS, DUE, SOURCE],
      propertyOrder: [...LIST_ORDER], layoutSettings: { table: { propertyOrder: [...TABLE_ORDER] } },
      // Not grouped, as a new person's in a new workspace;
      // the status grouping seen in a shared workspace that day was that view's own, set by someone.
      sorts: [{ propertyId: DUE, direction: "asc" }],
      quickFilters: [
        { propertyId: ASSIGNEE, operator: "contains", value: [currentUserFilterValue()] },
        { propertyId: STATUS, operator: "equals", value: ["todo", "inProgress"] },
      ],
    },
  }), [sourceId, t]);
  const { views, failed: viewsFailed, known: viewsKnown, waiting: viewsWaiting, kept: keptViews } = useMyTaskViews({ session, workspaceId, firstView,
    asShown: (view) => withTableOrder(withSystemProperties(withTabIcon(withAssigneeAsMe(view, me)))) });
  // The view it opens on is a database page's: the one a view's link names (보기 링크 복사), else the one the person last
  // chose here in this browser, else its first tab — the first as its tabs stand now, one moved there too.
  useDatabaseViewChoices(!widgetHead);
  const chooseView = useCallback((viewId: string) => writeDatabaseViewChoice(me, sourceId, viewId), [me, sourceId]);
  // As they are now, not as last drawn: what is changed next is changed over them.
  const latestViews = useMemo(() => ({ get current() { return keptViews.views(); } }), [keptViews]);
  // Each view shows its tasks in its own order (myTasksViewOrder.ts), those it never placed newest first; it is saved with one once the screen gave it one.
  const taskIds = useMemo(() => taskIdsNewestFirst(tasks), [tasks]);
  const latestTaskIds = useRef(taskIds);
  latestTaskIds.current = taskIds;
  const shownViews = useMemo(() => views.map((view) => withOwnRowOrder(view, taskIds)), [taskIds, views]);
  // An order the server can't keep is told and the view keeps the one it had (fitMyTaskViews). A drop writes down its group's tasks
  // (myTasksDropGroup.ts) with what the move (`placing`) sets, tasks made here and not yet read among them (`made`, `remember`).
  const made = useRef(new Map<string, GraphRow>()), remember = useCallback((row: GraphRow) => (made.current.set(row.id, row), row), []);
  const saveViews = useCallback(async (next: readonly GraphView[], placing?: MyTasksPlacing) => {
    const taskIds = latestTaskIds.current, was = latestViews.current, groupOf = myTasksDropGroupOf({ properties: latestProperties.current,
      currentUserId: me, pageId: sourceId, workspaceId }, latestRows.current, made.current.values(), placing?.values);
    const { views: kept, refused } = fitMyTaskViews(next.map((view) => ownOrderKept(view, was.find(({ id }) => id === view.id), taskIds, groupOf, placing?.ids)), was, taskIds);
    if (refused) notify(t("orderFull"), "error");
    await keptViews.save(kept);
  }, [keptViews, latestViews, me, notify, sourceId, t, workspaceId]);
  // What the page keeps for itself, in its first view's settings: shown at once, put back where the server refuses it.
  const savePage = useCallback((config: GraphView["config"]) => saveViews(latestViews.current.map((view, index) =>
    index ? view : { ...view, config: { ...view.config, ...config } })), [latestViews, saveViews]);
  const activeView = widgetHead ? shownViews[0] : chosenDatabaseView(shownViews, me, sourceId, undefined);
  const shownView = useRef(activeView.id);
  shownView.current = activeView.id;
  // "보기 잠금" keeps its views as they are; its tasks stay editable, as a database's lock.
  const locked = views[0]?.config.viewsLocked === true;
  const [unlockedForMe, setUnlockedForMe] = useState(false);
  const lockControls = useMemo<DatabaseLockControls>(() => {
    const setLocked = (next: boolean) => {
      setUnlockedForMe(false);
      void savePage({ viewsLocked: next || undefined }).catch(() => undefined);
    };
    return { locked, page: true, views: true, unlockedForMe, lock: () => setLocked(true), unlockForEveryone: () => setLocked(false),
      unlockForMe: () => setUnlockedForMe(true), relock: () => setUnlockedForMe(false) };
  }, [locked, savePage, unlockedForMe]);
  // What the page shows of its views — its lock, star and cover — it shows once they are there.
  useEffect(() => { if (!viewsWaiting) onLockControls(lockControls); }, [lockControls, onLockControls, viewsWaiting]);
  const favorite = views[0]?.config.myTasksFavorite === true;
  useEffect(() => { if (!viewsWaiting) onFavorite(favorite, (next) => void savePage({ myTasksFavorite: next || undefined }).catch(() => undefined)); },
    [favorite, onFavorite, savePage, viewsWaiting]);
  const cover = typeof views[0]?.config.myTasksCover === "string" ? views[0].config.myTasksCover : "";
  const coverPosition = typeof views[0]?.config.myTasksCoverPosition === "number" ? views[0].config.myTasksCoverPosition : 50;
  useEffect(() => { if (!viewsWaiting) onCover?.({ cover, coverPosition, change: (next) => changeMyTasksCover(latestViews, savePage, next) }); },
    [cover, coverPosition, latestViews, onCover, savePage, viewsWaiting]);
  const block = useMemo<GraphBlock>(() => ({
    id: sourceId, parentId: null, afterId: null, position: "a0", type: "inline_database",
    content: { dataSourceId: sourceId, viewId: activeView.id },
  }), [activeView.id, sourceId]);
  // Its status filter's list opens the options of the databases a task the view shows is in (statusFilterFolded).
  const shownKey = useMemo(() => JSON.stringify([...new Set(projectRows({ currentUserId: me, pageId: sourceId, properties, rows, view: activeView, workspaceId, related: null })
    .flatMap((row) => statusConfig.rowOptionIds[row.id] ?? []))]), [activeView, me, properties, rows, sourceId, statusConfig, workspaceId]);
  const shownProperties = useMemo(() => properties.map((property) => property.id === STATUS
    ? { ...property, config: { ...property.config, shownOptionIds: JSON.parse(shownKey) as string[] } } : property), [properties, shownKey]);
  const graph = useMemo(() => ({ properties: shownProperties, rows }), [shownProperties, rows]);
  const sourcesById = useMemo(() => new Map(sources.map((candidate) => [candidate.dataSourceId, candidate])), [sources]);
  const ownValue = useCallback((rowId: string, propertyId: string) => {
    const task = propertyId === SOURCE ? byRow.get(rowId) : undefined;
    return task ? <MyTaskSourceValue task={task} source={sourcesById.get(task.dataSourceId)} /> : null;
  }, [byRow, sourcesById]);
  // A new task goes to a source the reader may add to; with none, no "+ 새 작업" offers one.
  const addable = sources.some((candidate) => candidate.canEdit);

  const viewAdapter = useMemo<NativeDatabaseViewProductAdapter>(() => ({
    changeTitle() {}, changeIcon() {}, changeDescription() {}, changeCover() {}, showRowContent() {},
    selectView: (_block, view) => chooseView(view.id),
    setLocked() {}, setArchived() {}, setLinkedPresentation() {},
    // A new view of another layout than the one it is made from shows as that view would made that layout (switchedLayoutConfig).
    // A step of the page's ⌘Z, which takes its tab away, the view it was made from shown again; ⌘⇧Z puts its tab back as it was.
    createView: async (_block, _source, type: GraphViewType, _isCurrent, from, _config, shown) => {
      const base = from ? ownOrderKept(from, latestViews.current.find(({ id }) => id === from.id), latestTaskIds.current) : firstView;
      const view: GraphView = { id: newId(), dataSourceId: sourceId, containerId: sourceId, type, name: from?.name ?? t("viewName"),
        position: `a${latestViews.current.length}`, config: base.type === type ? { ...base.config } : switchedLayoutConfig(base.config, base.type, type, latestProperties.current) };
      let taken = view;
      const add = () => saveViews([...latestViews.current, taken]);
      const step = { key: `view:${newId()}`, again: () => void add().catch(() => undefined), back: () => {
        taken = latestViews.current.find(({ id }) => id === view.id) ?? taken;
        if (from && shownView.current === view.id) chooseView(from.id);
        void saveViews(latestViews.current.filter(({ id }) => id !== view.id)).catch(() => undefined);
      } };
      recordStep(step);
      const saved = add();
      chooseView(view.id);
      shown?.(view);
      await saved.catch((error: unknown) => {
        // Refused, its tab is gone again; not taken yet, it shows here and goes as the server answers.
        if (!latestViews.current.some(({ id }) => id === view.id)) recordStep.drop(step.key);
        throw error;
      });
      return view;
    },
    updateViews: async (next) => {
      await saveViews(withViewsChanged(latestViews.current, next));
    },
    // A step of the page's ⌘Z, which puts its tab back where it stood, the view shown since staying.
    deleteView: async (view) => {
      const at = latestViews.current.findIndex(({ id }) => id === view.id), taken = latestViews.current[at];
      if (!taken || latestViews.current.length < 2) return;
      const away = () => saveViews(latestViews.current.filter(({ id }) => id !== view.id));
      const back = () => saveViews([...latestViews.current.slice(0, at), taken, ...latestViews.current.slice(at)]);
      const step = { key: `view:${newId()}`, back: () => void back().catch(() => undefined), again: () => void away().catch(() => undefined) };
      recordStep(step);
      await away().catch((error: unknown) => {
        // Refused, its tab is back; not taken yet, it is gone here and goes as the server answers.
        if (latestViews.current.some(({ id }) => id === view.id)) recordStep.drop(step.key);
        throw error;
      });
    },
    restoreView: async (view) => { await saveViews([...latestViews.current, view]); },
    addDashboardWidget: async () => null, duplicateDashboardWidget: async () => null,
    retypeDashboardWidget: async () => {}, removeDashboardWidget: async () => null, arrangeDashboard: async () => {},
    turnViewIntoDashboard: async () => false,
  }), [chooseView, firstView, latestViews, recordStep, saveViews, sourceId, t]);

  // What a row's cells change goes to its task (useMyTaskWrites), and a task made from any view starts with what its place gives it (useMyTaskMaking).
  const latestRows = useRef(rows);
  latestRows.current = rows;
  const { ownOption, commitRows } = useMyTaskWrites({ session, workspaceId, sources, tasks: latestTasks, rows: latestRows, shownEdits, writeShown, recordStep });
  const makeTask = useMyTaskMaking({ session, workspaceId, sources, sourceId, ownOption, writeShown, remember, recordStep, taskMadeStep, onTaskMade, onChanged });
  const saveView = useCallback((view: GraphView) => saveViews(latestViews.current.map((candidate) => candidate.id === view.id ? view : candidate)), [latestViews, saveViews]);
  // A task moved in a view's own order: the view saved with it, and the order it had to put back with ⌘Z — no step when it wasn't kept.
  const placeInOrder = useCallback((placed: GraphView, placing: MyTasksPlacing) => {
    const orderOf = () => orderKept(latestViews.current.find(({ id }) => id === placed.id)?.config), was = JSON.stringify(orderOf());
    const setOrder = (order: MyTaskViewOrder) => void saveViews(latestViews.current.map((view) => view.id === placed.id ? { ...view, config: withOrder(view.config, order) } : view))
      .catch(() => undefined);
    const before = orderAsList(latestViews.current.find(({ id }) => id === placed.id)?.config, latestTaskIds.current);
    const saved = saveViews(latestViews.current.map((view) => view.id === placed.id ? placed : view), placing), after = orderOf();
    const step: MyTasksStep | undefined = JSON.stringify(after) === was ? undefined : { back: () => setOrder(before), again: () => setOrder(after) };
    return { step, saved };
  }, [latestViews, saveViews]);
  // The step a timeline's bar just made, moved along the days: its row let go in another place joins it (moveRows, `withDates`).
  const barDates = useRef<MyTasksStep | null>(null);
  const tableAdapter = useMemo(() => ({
    createRow: async (_source: GraphDataSource, _parent: string | null, _after: string | null, isCurrent: () => boolean, values?: Readonly<Record<string, unknown>>) => {
      const row = await makeTask(values);
      return isCurrent() ? row : null;
    },
    publishCreatedRow: (row: GraphRow) => row,
    fillCreatedRow: () => undefined,
    // Shown at once and sent behind (useTaskEditsShownAtOnce).
    commitRows: async (next: readonly GraphRow[], _isCurrent: () => boolean, typed?: boolean, typedOn?: TitleValue | null) => { commitRows(next, { typed, typedOn }); },
    // A list's, table's, gallery's or timeline's tasks moved in the view's own order, a step of ⌘Z; those dropped in
    // another status's group take its status in that step, as a board's card (commitRows).
    moveRows: async (_rows: readonly GraphRow[], view: GraphView | undefined, rowIds: readonly string[], _isCurrent: () => boolean,
      values?: Readonly<Record<string, GraphRow["values"]>>, withDates?: boolean) => {
      const placed = view ? placeInOrder(view, { ids: rowIds, values }) : { step: null, saved: undefined };
      const moved = Object.entries(values ?? {}).flatMap(([rowId, set]) => latestRows.current.filter(({ id }) => id === rowId).map((row) => ({ ...row, values: set })));
      const dates = withDates ? barDates.current : null, alongside = [...(dates ? [dates] : []), ...(placed.step ? [placed.step] : [])];
      if (dates?.key) recordStep.drop(dates.key);
      barDates.current = null;
      commitRows(moved, { alongside: alongside.length ? stepsTogether(alongside) : undefined });
      await placed.saved;
    },
    restoreValues: async () => false,
    commitProperties: async () => {},
    deleteProperties: async () => {},
    trashAsks, trashAskAhead, deleteRows,
    duplicateRows: async () => [],
    // What a task's menu changed shows once the tasks are read again.
    rowsChanged: onChanged,
    updateView: saveView,
  }) as unknown as NativeTableProductAdapter, [commitRows, deleteRows, makeTask, onChanged, placeInOrder, recordStep, saveView, trashAskAhead, trashAsks]);

  // A board's cards move between the status groups; a new card goes where the "+ 새 작업" line's does, in its group.
  const boardAdapter = useMemo<NativeBoardProductAdapter>(() => ({
    // A card's move is a step of the page's own ⌘Z (commitRows), none of a page editor's.
    stepMove: async () => false,
    createRow: (_source, propertyId, value) => makeTask({ [propertyId]: value }),
    moveRow: async (rowId, change) => {
      const row = latestRows.current.find(({ id }) => id === rowId);
      if (!row || change.propertyId !== STATUS || typeof change.value !== "string") return;
      // The card stands in its new group and place at once, as a database's board's, its
      // status alone changed as a cell's is — one step of ⌘Z with its place (commitRows).
      const placed = change.view ? placeInOrder(change.view, { ids: [rowId], values: { [rowId]: { [STATUS]: { type: "status", value: change.value } } } }) : undefined;
      commitRows([{ ...row, values: { [STATUS]: { type: "status", value: change.value } } }], { alongside: placed?.step });
      await placed?.saved;
    },
    updateOptions: async () => {},
    updateView: saveView,
  }), [commitRows, makeTask, placeInOrder, saveView]);

  // A timeline's bars take and give the tasks' due dates, its groups' "+ 새로 만들기" make a task in them (myTasksTimeline.ts).
  const timelineAdapter = useMemo(() => myTasksTimelineAdapter({
    makeTask,
    commitRows: (written, dates) => {
      const step = commitRows(written.flatMap(({ id, values }) => latestRows.current.filter((row) => row.id === id).map((row) => ({ ...row, values }))), { key: newId() });
      barDates.current = dates ? step : null;
    },
    updateView: saveView,
  }), [commitRows, makeTask, saveView]);

  if (viewsWaiting) return <>{waiting}</>;
  return (
    <DatabaseSourceSettingsContext.Provider value={sourceSettings}>
    <DatabaseSettingsFootContext.Provider value={settingsFoot}>
    <DatabaseLockContext.Provider value={lockControls}>
    <DatabaseStructureLockContext.Provider value={locked && !unlockedForMe}>
    <DatabaseNewRowControlContext.Provider value={newRowControl}>
    <DatabaseEmptyRowsContext.Provider value={emptyRows}>
    <DatabaseRowsAddableContext.Provider value={addable}>
    <DatabaseSearchableContext.Provider value={sources.length > 0}>
    <DatabaseGroupTrashContext.Provider value={false}>
    <DatabaseOwnValueContext.Provider value={ownValue}>
      {viewsFailed ? <MyTaskViewsFailed inCard={Boolean(widgetHead)} onRead={() => void keptViews.read().catch(() => undefined)} /> : null}
      {/* Until its views are read, the one drawn in their place isn't named in the address, which would choose it. */}
      <DatabaseOwnPageContext.Provider value={!widgetHead}><DatabaseNamesAddressContext.Provider value={viewsKnown}><DatabaseFullPageLinkContext.Provider value={widgetHead ? MY_TASKS_PATH : null}>
        <NativeDatabaseViewMount block={block} source={source} displayTitle={t("title")} dataSources={[source]} filterGraph={graph}
          views={widgetHead ? [activeView] : shownViews} activeView={activeView} properties={shownProperties} rows={rows}
          databaseViewAdapter={viewAdapter} tableAdapter={tableAdapter} boardAdapter={boardAdapter} timelineAdapter={timelineAdapter}
          pageId={sourceId} workspaceId={workspaceId} session={session} embedded={Boolean(widgetHead)} widgetHead={widgetHead ? { slot: widgetHead, mode: "home" } : null}
          onOpenRow={(rowId) => onOpenRow(rowId)} listOnly="tasks" configurationReady={false} />
      </DatabaseFullPageLinkContext.Provider></DatabaseNamesAddressContext.Provider></DatabaseOwnPageContext.Provider>
    </DatabaseOwnValueContext.Provider>
    </DatabaseGroupTrashContext.Provider>
    </DatabaseSearchableContext.Provider>
    </DatabaseRowsAddableContext.Provider>
    </DatabaseEmptyRowsContext.Provider>
    </DatabaseNewRowControlContext.Provider>
    </DatabaseStructureLockContext.Provider>
    </DatabaseLockContext.Provider>
    </DatabaseSettingsFootContext.Provider>
    </DatabaseSourceSettingsContext.Provider>
  );
}

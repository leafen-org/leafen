import { compareGraphOrder } from "@/contentGraph";
import type { GraphProperty, GraphView, GraphViewType } from "@/contentGraph";
import { CARD_PREVIEW_PAGE_CONTENT } from "./cardPreviewModePolicy";
import { isBoardValueGroupProperty } from "./boardValueGrouping";
import { isTableGroupProperty, NO_TABLE_GROUP } from "./tableGrouping";
import { DASHBOARD_LAYOUT_KEYS } from "@/lib/dashboardLayout";
import { viewWrapsAtFirst } from "@/lib/viewFirstWrap";
import { chartFirstAxis, chartGroupChangePatch } from "./chartGroupingConfiguration";
import { isChartGroupableProperty } from "./chartViewBuckets";
import { chartDrawnAxisId } from "./chartDrawnAxis";
import type { DbProperty } from "@/lib/types";
import { inPublicOrder } from "./propertyPublicOrder";
import { madeInitialLoadLimit } from "./queryProjection";
import { boardOptionGroupOrder } from "./optionGroupOrder";
export { newDashboardWidgetConfig } from "./dashboardWidgetChart";

type ViewConfig = Readonly<Record<string, unknown>>;
type PropertyLike = Pick<GraphProperty, "id" | "type" | "position" | "publicOrder"> & { config?: unknown };

/** Properties in the order a view picks its first of a kind in: their API's (inPublicOrder), then their own. */
const pickOrder = <T extends PropertyLike>(properties: readonly T[]) => inPublicOrder([...properties].sort(compareGraphOrder));

/** The kinds a chart's first axis is chosen among before any other (chartFirstAxis), whose start withChartAxis sets. */
const CHART_FIRST_TIERS: ReadonlySet<string> = new Set(["select", "status", "multi_select", "date", "person", "number"]);

/** What a grouping says beyond its property that a pick starts without (regroupedViewConfig). */
const GROUPING_AFRESH = [
  "groupSort", "groupOrder", "groupByMode", "hiddenGroups", "pinnedGroups", "shownGroups", "numberGroupBy", "numberGroupRange", "dateGroupBy",
  "textGroupBy",
] as const;

/**
 * A view's settings once it is grouped from a pick, wherever that is (the
 * grouping screen, a board's layout settings, a property made for it). A pick
 * from a list, the property grouped by already too, hides empty groups again;
 * a property `made` for the view leaves them shown, as a new board's own
 * status does. Another property's groups start in their own order, any
 * layout's option groups as a new board's do (boardOptionGroupOrder; a new
 * table by select or tags), none hidden.
 * A pick starts the grouping afresh, the property grouped by already too
 * (GROUPING_AFRESH): its sort, its groups' order, hidden and pinned, how its
 * numbers, dates and texts group, its column colors, counts and week's first
 * day kept.
 */
export function regroupedViewConfig(
  config: ViewConfig, to: string, properties: readonly PropertyLike[], layout: GraphViewType,
  made = false,
): Record<string, unknown> {
  const property = properties.find((candidate) => candidate.id === to);
  const next: Record<string, unknown> = { ...config, groupBy: to };
  // On a board grouped by options, people or a box, empty groups show until asked not to (boardGroupSettings).
  if (!made) {
    delete next.hideEmptyGroups;
    if (layout === "board" && !isBoardValueGroupProperty(property)) next.hideEmptyGroups = true;
    // A board's people added from "+ 신규 그룹" go with it, the same person picked again too.
    if (layout === "board") delete next.keptGroups;
  }
  for (const key of GROUPING_AFRESH) delete next[key];
  // A status shows its options at first, "내 작업"'s — its sources' statuses
  // together — its groups, whatever the view showed before.
  if (config.tasksAcrossSources === true && property?.type === "status") next.groupByMode = "group";
  const order = boardOptionGroupOrder(property, layout === "board" ? undefined : NO_TABLE_GROUP);
  if (order) next.groupOrder = order;
  return next;
}

function withBoardGrouping(config: Record<string, unknown>, properties: readonly PropertyLike[]) {
  const groupBy = boardGroupDefault(properties);
  if (!groupBy) return;
  config.groupBy = groupBy;
  const order = boardOptionGroupOrder(properties.find((property) => property.id === groupBy));
  if (order && !Array.isArray(config.groupOrder)) config.groupOrder = order;
}

/**
 * A chart's X axis when it names none: its first by the chart's rule
 * (chartFirstAxis), as a new chart's and one made from another layout are —
 * never the grouping it was made with. Along a status, dates or numbers it
 * sorts the chart the axis's own way. Its format says the same for a
 * table made a chart and one from "+": along a status that its axis
 * shows its empty groups, x_axis hide_empty_groups false, where a status
 * picked later says nothing (chartGroupChangePatch); along dates or numbers
 * nothing of its empty groups, its own or its axis's, until "0 값 생략" says it
 * (chartEmptyGroupsUnsaid) — an axis picked later says its own, as
 * chartGroupChangePatch writes it, while the chart's own stays unsaid.
 */
function withChartAxis(config: Record<string, unknown>, properties: readonly PropertyLike[]) {
  const first = chartFirstAxis(pickOrder(properties).filter(isChartGroupableProperty));
  if (!first) return;
  config.chartGroupBy = first.property.id;
  if (first.dateBy) config.chartDateBy = first.dateBy;
  if (first.property.type === "status") Object.assign(config, { chartSort: "x_ascending", chartAxisHideEmptyGroups: false });
  if (first.property.type === "date" || first.property.type === "number") {
    Object.assign(config, { chartSort: "x_ascending", chartEmptyGroupsUnsaid: true });
  }
  // Along any other the chart sorts as a pick of it does: by hand along a checkbox or who made a row, the axis's own
  // way along the title or text, x_ascending.
  if (!CHART_FIRST_TIERS.has(first.property.type)) {
    const { chartSort } = chartGroupChangePatch(first.property as unknown as DbProperty, properties as unknown as DbProperty[]);
    if (chartSort) config.chartSort = chartSort;
  }
  // Its numbers split by each value with no ranges.
  if (first.property.type === "number") config.chartAxisRanges = { property: first.property.id, group_by: "unique" };
}

/**
 * How a view shows sub-items once it is a chart: a chart counts sub-items
 * beside their parents, so a view made a chart — new from "+" or from
 * another layout — shows them flattened from then on unless it was told
 * how, and made a table, a board or another layout again its sub-items
 * screen says "병합된 목록으로 표시"; one told to nest them still nests them.
 */
function withChartSubitems(config: Record<string, unknown>) {
  const subtasks = typeof config.subtasks === "object" && config.subtasks !== null ? config.subtasks as Record<string, unknown> : {};
  if (typeof subtasks.displayMode === "string" && subtasks.displayMode) return;
  config.subtasks = { ...subtasks, displayMode: "flattened" };
}

/**
 * What a view added from "+" keeps of how it shows sub-items: their toggle
 * in its title column.
 */
function withAddedViewSubitems(config: Record<string, unknown>, properties: readonly PropertyLike[]) {
  const title = properties.find((property) => property.type === "title");
  if (!title) return;
  const subtasks = typeof config.subtasks === "object" && config.subtasks !== null ? config.subtasks as Record<string, unknown> : {};
  config.subtasks = { ...subtasks, toggleColumnId: title.id };
}

/**
 * What each layout keeps of its own: its shown properties and their order,
 * its card preview, size and layout, and its wrapping.
 */
const LAYOUT_KEYS = [
  "visibleProperties", "hiddenProperties", "visiblePropertyIds", "propertyOrder",
  "coverProperty", "cardSize", "cardLayout", "fitImage", "wrap",
] as const;

/**
 * The order a layout left with none of its own keeps: none (null), so it
 * comes back listing its title first and the rest by name. A layout kept
 * before layouts had orders of their own names no order at all, and takes
 * the view's when it comes back (keptLayoutOrder).
 */
const NO_OWN_ORDER = null;

/**
 * The order a layout comes back with: its own; none where it kept none; the
 * one the view shows now where it was kept before layouts had their own, so
 * the view's order stays as it was through its next switch.
 */
function keptLayoutOrder(kept: Readonly<Record<string, unknown>>, current: unknown): unknown {
  return "propertyOrder" in kept ? kept.propertyOrder ?? undefined : current;
}

/**
 * Where a view opens its pages is the view's, not a layout's: a table set to
 * open them whole opened them whole as a board, a gallery, a list, a
 * calendar, a timeline, a feed and a map, and as a table again; one set to
 * its own default, the side, kept the side as a gallery, whose own is the
 * middle; one never set took each layout's own (defaultOpenPageIn) — the
 * middle as a gallery, the side as a board. A view saved while each layout
 * kept its own takes the one its new layout kept when it has none of its
 * own.
 */
const OPEN_PAGE_IN = "openPageIn";

/**
 * Grouping is the view's, not a layout's. A board keeps it too. A chart,
 * whose grouping it never draws by, leaves it, keeping the X axis it drew
 * for its return; the grouping a table, list or gallery had before it became
 * a chart comes back instead (GROUPING_BEFORE_CHART).
 */
const GROUPING_KEYS = [
  "groupBy", "groupByMode", "groupSort", "groupOrder", "hiddenGroups", "pinnedGroups", "shownGroups", "hideEmptyGroups",
  "textGroupBy", "subGroupBy", "subGroup", "boardColumnColors",
] as const;

/**
 * Whether a view's grouping leaves out its empty groups: a board's by
 * options, people or a box only when told to, any other only when not told
 * not to (boardHidesEmptyGroups, tableHidesEmptyGroups).
 */
function hidesEmptyGroups(config: ViewConfig, layout: GraphViewType, properties: readonly PropertyLike[]) {
  const byOptions = layout === "board" && !isBoardValueGroupProperty(properties.find((property) => property.id === config.groupBy));
  return byOptions ? config.hideEmptyGroups === true : config.hideEmptyGroups !== false;
}

/**
 * Where a table, list or gallery made a chart keeps the grouping it had: the
 * chart's own grouping screen shows none, and made a board or a table again
 * the view groups by it, its empty groups as they showed — a grouping picked
 * on the chart's screen meanwhile goes, as any chart's does. A board's
 * grouping stays the chart's own (its grouping screen shows it,
 * GROUPING_KEYS), its sub-groups kept here (subGroupingOf).
 */
const GROUPING_BEFORE_CHART = "groupingBeforeChart";

/** A board's sub-groups' property and their own settings, a grouping's keys (boardSubgroupConfig). */
const SUB_GROUPING_KEYS = ["subGroupBy", "subGroup"] as const;

/** Of a grouping, what lies beside GROUPING_KEYS: how its dates and weeks group, and the groups made by hand. */
const GROUPING_DETAIL_KEYS = ["dateGroupBy", "startDayOfWeek", "keptGroups"] as const;

/**
 * A board's sub-groups as the grouping they are off the board: a board keeps
 * its columns apart from the one grouping every other layout reads, and its
 * sub-groups are that grouping — a board by 상태 sub-grouped by 종류 made a
 * table grouped by 종류, hiding its empty groups as the sub-groups did, and
 * made a board again its columns were 종류, with no sub-groups; made a chart,
 * it said a group's 25 and the table it became grouped by 종류. A board's
 * columns never group another layout while it has sub-groups.
 */
function subGroupingOf(config: ViewConfig, properties: readonly PropertyLike[]): Record<string, unknown> | undefined {
  const by = config.subGroupBy;
  if (typeof by !== "string" || !properties.some((property) => property.id === by)) return undefined;
  const sub = typeof config.subGroup === "object" && config.subGroup !== null && !Array.isArray(config.subGroup)
    ? config.subGroup as Record<string, unknown> : {};
  // Folded sub-groups stay with the board's lanes; a grouping folds its groups on each device (useCollapsedGroups).
  const { collapsedGroups: _folded, ...settings } = sub;
  void _folded;
  return { ...settings, groupBy: by };
}

/**
 * Whether a view's rows are grouped, whatever its layout draws: by a
 * property it names that is still there, a chart's grouping kept apart for
 * its return too — a calendar or a chart still is.
 * A chart's own grouping, its grouping screen's — a board's columns it was
 * made from — groups none of its rows: a board made a chart said 50, the
 * table it became not grouped.
 */
export function viewGroupsRows(config: ViewConfig | undefined, properties: readonly { id: string }[], layout?: GraphViewType) {
  const before = config?.[GROUPING_BEFORE_CHART] as ViewConfig | undefined;
  const by = layout !== "chart" && typeof config?.groupBy === "string" ? config.groupBy : before?.groupBy;
  return typeof by === "string" && properties.some((property) => property.id === by);
}

/** The layouts whose first settings show the title alone (layoutDefaults). */
const TITLE_ALONE_LAYOUTS = new Set<GraphViewType>(["board", "gallery", "list", "calendar", "timeline", "feed"]);

/** Where a view keeps the settings of the layouts it was before, by layout. */
const LAYOUT_SETTINGS = "layoutSettings";

/**
 * A board groups by a status first, then a select, a person, a multi-select and a relation, the first of the kind in
 * the order their API lists them (inPublicOrder), and by nothing else — so a new board and a table turned into a
 * board group by the status "Stage" before the select "Status", a person made after a multi-select comes before it,
 * and a board whose group went falls to a status, a select, a person, a multi-select, a relation and then asks
 * for one with a checkbox, dates, text and numbers left. The server's agent boards and deletions go by
 * the same (mcpBoardGroupPreference).
 */
const BOARD_GROUP_PREFERENCE = ["status", "select", "person", "multi_select", "relation"] as const;

export function boardGroupDefault(properties: readonly PropertyLike[]) {
  const ordered = pickOrder(properties);
  for (const type of BOARD_GROUP_PREFERENCE) {
    const found = ordered.find((property) => property.type === type);
    if (found) return found.id;
  }
  return undefined;
}

/**
 * The property a board groups by: the one its settings name where a board
 * can group by it, else its default — a board always has one. Its
 * cards, its settings and its toolbar read it here, so a board made
 * without one (an agent's, an import's) shows the same group everywhere.
 */
export function boardGroupPropertyId(config: ViewConfig | undefined, properties: readonly PropertyLike[]) {
  const own = properties.find((property) => property.id === config?.groupBy);
  return own && isTableGroupProperty(own) ? own.id : boardGroupDefault(properties);
}

/**
 * A layout's first settings, as new views and switches show them: a
 * board, gallery, list, calendar, timeline or feed shows the title alone (a
 * feed's "속성 표시 여부 0"), so properties added later stay hidden there;
 * a board groups by its default property and wraps all its content
 * (viewWrapsAtFirst); a table wraps only as its database's first view
 * (newViewDefaults) — added beside others, made from another layout, turned
 * to another source or as a new source's view it starts unwrapped; a gallery
 * previews the page's content; a chart runs along its first axis
 * (withChartAxis).
 */
export function layoutDefaults(type: GraphViewType, properties: readonly PropertyLike[], config: ViewConfig = {}): Record<string, unknown> {
  const defaults: Record<string, unknown> = {};
  if (TITLE_ALONE_LAYOUTS.has(type)) defaults.visibleProperties = [];
  if (type === "board" && viewWrapsAtFirst(type)) defaults.wrap = true;
  if (type === "gallery") defaults.coverProperty = CARD_PREVIEW_PAGE_CONTENT;
  if (type === "board" && typeof config.groupBy !== "string") withBoardGrouping(defaults, properties);
  if (type === "chart" && typeof config.chartGroupBy !== "string") withChartAxis(defaults, properties);
  return defaults;
}

/**
 * What a new list shows beside its title — never a number, text, checkbox
 * or URL. Made from a list it shows the title alone, and a view made a
 * list does too.
 */
const NEW_LIST_SHOWN_KINDS = new Set<string>(["person", "date", "multi_select", "select", "status"]);

/** Of a table's settings, what a view added beside it takes for its table: which properties it shows, in what order and how wide. */
const NEW_TABLE_TAKES = ["hiddenProperties", "visibleProperties", "propertyOrder", "propertyWidths"] as const;

/**
 * Whether a table keeps a property made later out of its columns: one that
 * hides some property, or lists the ones it shows, does; one never touched
 * shows every property of its source, and so does one whose columns were only
 * moved, sized or wrapped — it shows the new one after its own, by name.
 */
export function tableKeepsItsShownProperties(config: ViewConfig | undefined) {
  const hidden = config?.hiddenProperties;
  return config?.visibleProperties !== undefined || (Array.isArray(hidden) && hidden.length > 0);
}

/**
 * A view as it keeps properties made later out of the table it is or comes
 * back as: a table that keeps its shown properties hides them
 * (tableKeepsItsShownProperties), and so does the table it left behind as
 * another layout (LAYOUT_SETTINGS) — the view they were made from too, whose
 * own layout shows them — so it comes back as a table that stayed would show.
 * `shows` is the view they were made from: as a table it shows them.
 */
export function viewHidingMadeProperties<T extends { type: string; config: ViewConfig }>(view: T, made: readonly string[], shows = false): T {
  const hide = (table: ViewConfig) => !made.length || !tableKeepsItsShownProperties(table) ? table
    : { ...table, hiddenProperties: [...new Set([...(Array.isArray(table.hiddenProperties) ? table.hiddenProperties as string[] : []), ...made])] };
  if (view.type === "table") return shows || hide(view.config) === view.config ? view : { ...view, config: hide(view.config) };
  const kept = view.config[LAYOUT_SETTINGS] as Record<string, ViewConfig> | undefined;
  const table = typeof kept?.table === "object" && kept.table !== null ? kept.table : undefined;
  const hidden = table && hide(table);
  return !hidden || hidden === table ? view : { ...view, config: { ...view.config, [LAYOUT_SETTINGS]: { ...kept, table: hidden } } };
}

type NewViewContext = {
  /** The view it was made from, and the other views of its source. */
  from?: { type: string; config?: ViewConfig };
  siblings?: readonly { type: string; config?: ViewConfig }[];
};

/** A new view's first settings: its layout's (a new chart's X axis among
 * them, layoutDefaults), a new list's one property shown. A dashboard's
 * widget (`made` "widget") stands beside the dashboard, so its table is never
 * its database's first. */
export function newViewDefaults(type: GraphViewType, properties: readonly PropertyLike[], made?: NewViewContext | "widget"): Record<string, unknown> {
  // It keeps its own row order from the start, newest rows first (viewRowOrder.ts); a table made
  // with no other view beside it is its database's first and wraps all its content (layoutDefaults).
  const databaseFirst = !made && type === "table" && viewWrapsAtFirst(type), context = made === "widget" ? undefined : made;
  const defaults: Record<string, unknown> = { ...layoutDefaults(type, properties), ...(databaseFirst ? { wrap: true } : {}), rowOrder: [] };
  if (context) withAddedViewSubitems(defaults, properties);
  // Added beside other views it keeps the count it is made with through its layouts (madeInitialLoadLimit).
  const loads = context ? madeInitialLoadLimit(type) : undefined;
  if (loads) defaults.madeLoadLimit = loads;
  if (type === "chart") withChartSubitems(defaults);
  // Added beside other views it shows, once a table, what the table it was
  // made from shows, in its order and widths: a table at once, and not
  // wrapping however it does; any other layout the first time it becomes
  // one, as the table showed when this view was made. A table made from
  // another layout takes nothing, any other layout made from one takes the
  // source's first table's.
  const from = context?.from, table = from?.type === "table" ? from : type === "table" ? undefined : context?.siblings?.find((view) => view.type === "table");
  const takes: Record<string, unknown> = {};
  for (const key of NEW_TABLE_TAKES) if (table?.config?.[key] !== undefined) takes[key] = table.config[key];
  if (type === "table" && context) return { ...defaults, ...takes };
  if (Object.keys(takes).length) defaults[LAYOUT_SETTINGS] = { table: { ...takes, propertyOrder: takes.propertyOrder ?? NO_OWN_ORDER } };
  if (type !== "list" || context?.from?.type === "list") return defaults;
  const found = pickOrder(properties).find((property) => NEW_LIST_SHOWN_KINDS.has(property.type));
  return found ? { ...defaults, visibleProperties: [found.id] } : defaults;
}

/** Of its source's table, what a linked view's first table takes besides a new table's: which columns wrap on their own. */
const LINKED_TABLE_TAKES = ["wrappedColumns"] as const;

/**
 * A linked view's first settings, while it waits in "새 보기" and once that
 * is left unchosen or "+ 새 표 보기" made. `from` is its source's first view.
 */
export function linkedViewDefaults(from: { viewType: string; viewConfig?: ViewConfig }): Record<string, unknown> {
  // It is its database's first table, made with no count of its own: made a feed it shows a feed's 10 (madeInitialLoadLimit).
  const { madeLoadLimit: _made, ...defaults } = newViewDefaults("table", [], { from: { type: from.viewType, config: from.viewConfig } });
  void _made;
  if (from.viewType === "table") for (const key of LINKED_TABLE_TAKES) if (from.viewConfig?.[key] !== undefined) defaults[key] = from.viewConfig[key];
  return defaults;
}

/**
 * The columns a table turned to another source starts with: those of that
 * source's first view where it is a table — which show, in what order, how
 * wide, which wrap on their own — as a linked view's first table takes them
 * (linkedViewDefaults), so the columns stand as the source's own table sets
 * them, not by their names. `from` is the source's first view.
 */
export function switchedTableColumns(from: { viewType: string; viewConfig?: ViewConfig }): Record<string, unknown> {
  const columns: Record<string, unknown> = {};
  if (from.viewType !== "table") return columns;
  for (const key of [...NEW_TABLE_TAKES, ...LINKED_TABLE_TAKES]) if (from.viewConfig?.[key] !== undefined) columns[key] = from.viewConfig[key];
  return columns;
}

/**
 * A view's settings once it becomes another layout: the layout it leaves
 * keeps its own settings for when it comes back; the one it becomes takes
 * the settings it kept, or its first ones.
 */
export function switchedLayoutConfig(
  config: ViewConfig, from: GraphViewType, to: GraphViewType, properties: readonly PropertyLike[],
): Record<string, unknown> {
  if (from === to) return { ...config };
  const kept = (typeof config[LAYOUT_SETTINGS] === "object" && config[LAYOUT_SETTINGS] !== null
    ? config[LAYOUT_SETTINGS] : {}) as Record<string, Record<string, unknown>>;
  const leaving: Record<string, unknown> = {};
  const next: Record<string, unknown> = { ...config };
  for (const key of LAYOUT_KEYS) {
    if (key in next) leaving[key] = next[key];
    delete next[key];
  }
  leaving.propertyOrder = Array.isArray(config.propertyOrder) ? config.propertyOrder : NO_OWN_ORDER;
  // An empty dashboard's rows, should it name widgets that are gone, don't go on with the view.
  if (from === "dashboard") for (const key of DASHBOARD_LAYOUT_KEYS) delete next[key];
  // A chart reading its axis from its configuration (chartDrawnAxis.ts) names it, before that goes with its grouping.
  const axis = from === "chart" && typeof config.chartGroupBy !== "string"
    ? chartDrawnAxisId({ type: "chart", config } as unknown as GraphView, properties as unknown as DbProperty[]) : undefined;
  if (from === "chart") {
    for (const key of GROUPING_KEYS) delete next[key];
    // The grouping it had as a table, list or gallery comes back, its empty groups as they showed (GROUPING_BEFORE_CHART).
    const before = config[GROUPING_BEFORE_CHART];
    if (typeof before === "object" && before !== null) Object.assign(next, before);
    delete next[GROUPING_BEFORE_CHART];
  }
  if (axis) next.chartGroupBy = axis;
  // A board's grouping goes on as the group it shows, its default when its settings name none (boardGroupPropertyId),
  // or as its sub-groups where it has them, apart while it is a chart (subGroupingOf); a view made a board has none.
  const shown = from === "board" ? boardGroupPropertyId(config, properties) : undefined;
  if (shown) next.groupBy = shown;
  const sub = from === "board" ? subGroupingOf(config, properties) : undefined;
  if (from === "board" || to === "board") for (const key of SUB_GROUPING_KEYS) delete next[key];
  if (sub && to === "chart") next[GROUPING_BEFORE_CHART] = { ...sub, hideEmptyGroups: hidesEmptyGroups(sub, "table", properties) };
  else if (sub) {
    for (const key of [...GROUPING_KEYS, ...GROUPING_DETAIL_KEYS]) delete next[key];
    Object.assign(next, sub);
  }
  // A table's, list's or gallery's grouping is kept apart while it is a chart, hiding its empty groups or not as it did.
  if (to === "chart" && from !== "board" && typeof next.groupBy === "string") {
    const grouping: Record<string, unknown> = { hideEmptyGroups: hidesEmptyGroups(next, from, properties) };
    for (const key of GROUPING_KEYS) {
      if (key in next && key !== "hideEmptyGroups") grouping[key] = next[key];
      delete next[key];
    }
    next[GROUPING_BEFORE_CHART] = grouping;
  }
  // Its empty groups stay as they showed, each layout reading its setting its own way — sub-groups' as
  // a table reads them.
  if (typeof next.groupBy === "string") {
    const hides = hidesEmptyGroups(next, sub && to !== "chart" ? "table" : from, properties);
    if (hidesEmptyGroups(next, to, properties) !== hides) next.hideEmptyGroups = hides;
  }
  // A layout's kept settings never bring back a grouping (views saved before kept one there),
  // nor where pages open over the view's own (OPEN_PAGE_IN).
  const returning = kept[to] && Object.fromEntries(Object.entries(kept[to])
    .filter(([key]) => !(GROUPING_KEYS as readonly string[]).includes(key) && !(key === OPEN_PAGE_IN && OPEN_PAGE_IN in next)));
  // Its order is its own (keptLayoutOrder); a layout never been comes first with none, its title first and the rest by name.
  if (returning) {
    const order = keptLayoutOrder(kept[to], config.propertyOrder);
    if (order === undefined) delete returning.propertyOrder;
    else returning.propertyOrder = order;
  }
  const { [to]: _taken, ...others } = kept;
  void _taken;
  next[LAYOUT_SETTINGS] = { ...others, [from]: leaving };
  const switched: Record<string, unknown> = { ...next, ...(returning ?? layoutDefaults(to, properties, next)) };
  if (to === "board" && typeof switched.groupBy !== "string") withBoardGrouping(switched, properties);
  if (to === "chart" && typeof switched.chartGroupBy !== "string") withChartAxis(switched, properties);
  if (to === "chart") withChartSubitems(switched);
  // "내 작업" keeps what it shows through its layouts and boards its status groups.
  if (config.tasksAcrossSources === true) {
    switched.visibleProperties = config.visibleProperties;
    if (to === "board") switched.groupByMode = "group";
  }
  return switched;
}

import { useEffect, useRef, useState } from "react";
import { usePageLayoutTabFilter } from "./pageLayoutTabEnvironment";
import { useFilterThisPage } from "./filterThisPage";
import type { GraphProperty, GraphView } from "@/contentGraph";
import { CountChevronDown, Plus, SplitChevronDown, X } from "@/icons/leafen";
import type { DbProperty, FilterGroup, ViewFilter } from "@/lib/types";
import { ownWords } from "@/lib/textDirection";
import { QuickFilterEditor } from "./DatabaseQuickFilterEditor";
import { QuickFilterSheet } from "./DatabaseQuickFilterSheet";
import { dateFilterSummary, isDateFilterProperty } from "./DateFilterEditor";
import { defaultOperator, defaultValue, effectiveFilterOperator, filterOperatorLabel, filterOperatorSign, filterPropertyForComparison, withRollupFilterTargets } from "./databaseFilterPolicy";
import { PropertyIcon } from "./PropertyIcon";
import { viewSorts } from "./DatabaseSortSettings";
import { advancedFilterParts, advancedFilterPickerRow } from "./DatabaseAdvancedFilter";
import { keepFocusBehindWindow } from "./useFilterWindowKeys";
import { keepFocusAtPress } from "./DatabasePropertyVisibilityList";
import type { DatabaseFilterSnapshot } from "./databaseFilterSnapshot";
import type { DatabaseFilterBarRequest } from "./databaseFilterBar";
import { NO_VALUE_FILTERS } from "./databaseFilterLabels";
import { filterValueText as valueText } from "./databaseFilterValueText";
import { databaseViewLabels } from "./databaseViewLabels";
import { i18next } from "@/i18n";
import { propertyPickerOrder, toolbarListFit, viewWithQuickFilterInAdvanced, viewWithQuickFiltersInAdvanced } from "./databaseToolbarModel";
import { useFilterPageNames } from "./filterPickLists";
import { filterAwaitsValue } from "@/shared/database/queryFilterPolicy";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { keyCameLast, keysLedToLastPress } from "@/lib/lastPress";
import { giveFocusBack } from "@/lib/focusGiveBack";
import { PopoverLayer } from "@/lib/popoverLayer";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { SheetWindowContext } from "@/components/shell/sheetWindow";
import { NativeMenuItem, useNativeMenu } from "@/lib/nativeMenu";
import { nativeBoardQueryBounds } from "./boardViewModel";
import { queryConfigOverBounds } from "./queryBudget";
import { sameViewQuery } from "./databasePersonalQuery";
import { FilterBarPill, QuickFilterAddPicker, QuickFilterAddSheet } from "./QuickFilterAddPicker";
import { focusQuickFilterEditor } from "./quickFilterFirstFocus";
import { FilterPageMakerScope } from "./filterPageMaker";
import type { PropertyCellEnvironment } from "./propertyCellTypes";
import styles from "./DatabaseQuickFilterBar.module.css";
import touchStyles from "./DatabaseQuickFilterSaveTouch.module.css";
import { AdvancedFilterPill, SortPill } from "./DatabaseQuickFilterPills";
import { LockedQuickFilterPill } from "./LockedQuickFilterPill";

// Quick filters are the view's filter-bar pills: one condition per property,
// kept apart from the advanced filter and applied together with it. Older
// imported entries that hold a whole group still apply and show as one pill
// that can only be removed. While the viewer applies filters or sorts of
// their own, the bar offers to reset them and, to an editor, to save them
// for everyone.

type QuickFilter = ViewFilter | FilterGroup;

const NO_RECT = { top: 0, bottom: 0, left: 0, right: 0 };

function isSingleFilter(filter: QuickFilter): filter is ViewFilter {
  return typeof (filter as ViewFilter).propertyId === "string";
}

function groupSize(group: FilterGroup): number {
  return group.filters.length + (group.groups ?? []).reduce((total, child) => total + groupSize(child), 0);
}

/**
 * What a pill says after its property's name: a number's comparison as
 * its sign ("Count = 3"); anything else after a colon — the value alone
 * for "값과 동일한 데이터" ("Stage: Early,Late"), "선택 값과 동일하지 않음" and the value
 * for its opposite, else the operator and the value ("Notes: 시작 값 fi")
 * or the operator alone ("Count: 비어 있음").
 */
export function quickFilterSummary(filter: ViewFilter, property: DbProperty, properties: readonly DbProperty[] = [],
  pageName?: (id: string) => string, thisPageName?: string): string {
  property = filterPropertyForComparison(property, properties);
  if (isDateFilterProperty(property)) {
    const summary = dateFilterSummary(filter, property);
    return summary ? `: ${summary}` : "";
  }
  const operator = effectiveFilterOperator(property, filter.operator);
  const label = filterOperatorLabel(operator, property);
  const value = NO_VALUE_FILTERS.has(operator) || operator === "relative_to_today" ? "" : valueText(filter.value, property, pageName, thisPageName);
  if (!value) return `: ${label}`;
  const sign = filterOperatorSign(operator, property);
  if (sign) return ` ${sign} ${value}`;
  if (operator === "equals") return `: ${value}`;
  if (operator === "does_not_equal") return `: ${databaseViewLabels().filterNotEqualTo} ${value}`;
  return `: ${label} ${value}`;
}

export function databaseToolbarProperties(properties: readonly GraphProperty[]): DbProperty[] {
  return properties.map((property, position) => ({
    id: property.id,
    databaseId: property.dataSourceId,
    name: property.name,
    position,
    type: property.type,
    config: property.config,
  }) as DbProperty);
}

/**
 * One quick filter's pill and, while open, its editor under it: the bar's
 * pills and the view settings' filter list draw it alike. A filter still
 * waiting for its value shows only its property.
 * The editor is a window of its own over the page, 4px under the pill's box (a
 * dashboard's is 26px, DashboardMultiSourceFilter.module.css) and at most half the
 * window tall to the fraction (361.5 in 723), over a widget's or the view
 * settings' filter list alike: inside them it scrolled them, their head out of sight;
 * a bar that scrolls sideways cut it off. A touch screen's is a phone's sheet,
 * and wider than a phone that sheet is the window in the screen's middle, as
 * the toolbar's "필터 추가" goes on to a filter's value (DatabaseTouchFilterMenu).
 */
export function QuickFilterPill({ filter, properties, snapshot, writable, open, unsaved = false, onOpenChange, onChange, onRemove, onToAdvanced }: {
  filter: ViewFilter;
  /** The viewer's own, not yet the view's: an orange dot at its top right. */
  unsaved?: boolean;
  properties: DbProperty[];
  snapshot: DatabaseFilterSnapshot;
  writable: boolean;
  open: boolean;
  onOpenChange(open: boolean): void;
  onChange(filter: ViewFilter): void;
  onRemove(): void;
  /** Moves it into the view's advanced filter, from its editor's "⋯". */
  onToAdvanced?(): void;
}) {
  const labels = databaseViewLabels();
  const { phone, touch } = useSidebarLayout(true);
  // A touch screen wider than a phone edits it as a phone does, in the window in its middle (below).
  const sheet = phone || touch;
  const thisPage = useFilterThisPage();
  const wrapRef = useRef<HTMLSpanElement>(null);
  const pillRef = useRef<HTMLButtonElement>(null);
  const editorRef = useRef<HTMLDivElement>(null);
  // On a phone its sheet's own choices and menus rise over it and stay inside it.
  // On a desktop a press beside it goes on to what it pressed, as the bar's own (below).
  const layer = useOverlayLayer(open, { kind: "popover", ref: editorRef,
    inside: () => [wrapRef.current, ...(sheet ? document.querySelectorAll("[data-phone-sheet], [data-phone-sheet-menu], [data-phone-sheet-shade]") : [])],
    onEscape: () => onOpenChange(false), onOutsidePress: () => onOpenChange(false), pressGoesOn: !sheet });
  const place = usePopoverPlacement(editorRef, open && !sheet ? (size, viewport) => placeAround(
    popoverRectOf(wrapRef.current) ?? NO_RECT, size, viewport, { gap: 4, align: "start", cap: viewport.height / 2 }) : null, [], undefined, false);
  useEffect(() => {
    if (!open) return;
    // A pill out of sight in a bar scrolled sideways comes into it first; the editor then takes the focus.
    pillRef.current?.scrollIntoView({ block: "nearest", inline: "nearest" });
    focusQuickFilterEditor(editorRef.current, sheet);
  }, [open, sheet]);
  const property = properties.find(({ id }) => id === filter.propertyId);
  const pageName = useFilterPageNames([{ property: property && filterPropertyForComparison(property, properties), value: filter.value }], snapshot);
  if (!property) return null;
  if (filter.locked) return <LockedQuickFilterPill filter={filter} property={property} summary={quickFilterSummary(filter, property, properties, pageName)} />;
  return (
    <span ref={wrapRef} className={styles.pillWrap} data-quick-filter-box>
      <button ref={pillRef} type="button" className={styles.pill} data-quick-filter={filter.propertyId}
        data-awaits-value={filterAwaitsValue(filter) ? "true" : undefined}
        aria-haspopup="dialog" aria-expanded={open} disabled={!writable}
        aria-label={labels.editQuickFilter(property.name)}
        onClick={() => onOpenChange(!open)}>
        {/* Its property's mark first, the filter list's own drawn 1.2 times. */}
        <PropertyIcon property={property} size="small" />
        {/* Its property's name in 500 and its value in 400. */}
        <span>
          <span className={styles.pillName} {...ownWords()}>{property.name}</span>
          {filterAwaitsValue(filter) ? "" : quickFilterSummary(filter, property, properties, pageName,
            thisPage && (property.config?.relationDatabaseId ?? property.databaseId) === thisPage.dataSourceId ? thisPage.name : undefined)}
        </span>
        <CountChevronDown size="tiny" trim className={styles.pillChevron} aria-hidden="true" />
        {unsaved ? <span className={styles.unsaved} aria-hidden="true" data-unsaved /> : null}
      </button>
      {open && sheet ? (
        // On a phone, a sheet over the filters' sheet, headed by its condition; on a wider touch
        // screen the same in the window in its middle, as a filter just added there (sheetWindow.ts).
        <SheetWindowContext.Provider value={!phone}>
          <QuickFilterSheet filter={filter} property={property} properties={properties} snapshot={snapshot} sheetRef={editorRef}
            zIndex={layer.zIndex} alone={!phone} onKeyDown={layer.onKeyDown} onChange={(patch) => onChange({ ...filter, ...patch })}
            onRemove={onRemove} onToAdvanced={onToAdvanced} onClose={() => onOpenChange(false)} />
        </SheetWindowContext.Provider>
      ) : open ? (
        <PopoverLayer><div ref={editorRef} className={`${styles.popover} ${styles.placed}`} role="dialog" aria-label={labels.editQuickFilter(property.name)}
          data-quick-filter-editor data-quick-filter-dates={isDateFilterProperty(property) ? "" : undefined} tabIndex={-1}
          style={{ ...popoverPlacementStyle(place), zIndex: layer.zIndex }} onKeyDown={layer.onKeyDown}>
          <QuickFilterEditor filter={filter} property={property} properties={properties} snapshot={snapshot}
            onChange={(patch) => onChange({ ...filter, ...patch })}
            onRemove={onRemove} onToAdvanced={onToAdvanced} onClose={() => onOpenChange(false)} />
        </div></PopoverLayer>
      ) : null}
    </span>
  );
}

export function DatabaseQuickFilterBar({
  view,
  properties,
  snapshot,
  writable,
  ownQuery,
  hidden = false,
  kept = false,
  onPopulated,
  request,
  onRequestDone,
  onUpdateView,
  advanced = true,
  advancedRequest = 0,
  sortRequest = 0,
  addLabel,
  toolbarSheet = false,
  cells,
}: {
  view: GraphView;
  properties: readonly GraphProperty[];
  snapshot: DatabaseFilterSnapshot;
  writable: boolean;
  /** The viewer's own filters and sorts, not the view's: they reset them, and an editor saves them for everyone. */
  ownQuery?: { saved?: GraphView; onReset(): void; onSaveForEveryone?(): void; onSaveAsNewView?(): void } | null;
  /** Whether the viewer hid the bar with the toolbar's "필터". */
  hidden?: boolean;
  /** Left open with "+ 필터" after its filters were cleared (databaseFilterBar). */
  kept?: boolean;
  /** It shows filters or sorts: from now it stays open when they are cleared. */
  onPopulated?(): void;
  /** A column menu's "filter": that property's pill, added when the bar has none, opens. */
  request?: DatabaseFilterBarRequest | null;
  onRequestDone?(): void;
  onUpdateView(view: GraphView): void;
  /** Whether a pill can move to the advanced filter; the library has none. */
  advanced?: boolean;
  /** A filter the view's sub-item option sets, shown first and changed only there. */
  /** Opens the advanced filter's rules each time it changes, as an empty view's "필터 편집하기" or the toolbar's "고급 필터 추가" does. */
  advancedRequest?: number | { at: number; from?: HTMLElement | null };
  /** Opens the sorts' editor each time it changes, as a sort picked from the toolbar does. */
  sortRequest?: number | { at: number; from?: HTMLElement | null };
  /** "+ 필터" where the bar's own "필터 추가" is shorter, as in a group's preview. */
  addLabel?: string;
  /** On a phone the view's filters and sorts are its toolbar sheet's alone. */
  toolbarSheet?: boolean;
  /** The view's cells' ways: a relation filter's value field makes a page with them where its search finds none (useFilterPageMaker). */
  cells?: PropertyCellEnvironment;
}) {
  const labels = databaseViewLabels();
  const { phone, touch } = useSidebarLayout(true);
  // A touch screen wider than a phone lists "+ 필터"'s properties in a half sheet from its foot (QuickFilterAddSheet).
  const addSheet = touch && !phone;
  const quick = (Array.isArray(view.config.quickFilters) ? view.config.quickFilters : []) as QuickFilter[];
  const toolbarProperties = databaseToolbarProperties(properties);
  const filterProperties = withRollupFilterTargets(toolbarProperties, snapshot.propertiesByDatabase);
  const [open, setOpen] = useState<number | "add" | "sort" | "advanced" | "save" | null>(null);
  const layoutTabFilter = usePageLayoutTabFilter();
  const tabFilter = layoutTabFilter?.viewId === view.id ? layoutTabFilter : null;
  const barRef = useRef<HTMLDivElement>(null);
  const requested = useRef<number | null>(null);
  const openedFrom = useRef<{ open: number | "sort" | "advanced"; from: HTMLElement | null } | null>(null);
  const commit = (next: QuickFilter[]) => onUpdateView({
    ...view, config: { ...view.config, quickFilters: next.length ? next : undefined },
  });

  useEffect(() => {
    if (!request) return;
    const index = quick.findIndex((filter) => isSingleFilter(filter) && filter.propertyId === request.propertyId);
    if (index >= 0) {
      setOpen(index);
      openedFrom.current = { open: index, from: request.from ?? null };
      onRequestDone?.();
      return;
    }
    if (requested.current === request.at) return;
    requested.current = request.at;
    const property = filterProperties.find(({ id }) => id === request.propertyId);
    if (writable && property) {
      commit([...quick, { propertyId: property.id, operator: defaultOperator(property, filterProperties), value: defaultValue(property, filterProperties) }]);
    } else onRequestDone?.();
  });

  const openRequested = (open: "advanced" | "sort", request: typeof sortRequest) => {
    if (!request) return; setOpen(open); openedFrom.current = { open, from: typeof request === "object" ? request.from ?? null : null };
    if (open === "advanced") keepFocusBehindWindow(openedFrom.current.from);
  };
  useEffect(() => openRequested("advanced", advancedRequest), [advancedRequest]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => openRequested("sort", sortRequest), [sortRequest]); // eslint-disable-line react-hooks/exhaustive-deps
  // What the toolbar's "필터" or "정렬" opened here (a pill's editor, the sorts, the sorts' pill pressed) gives the focus back to that button as it closes, where the focus has no place left. The page or view holding the
  // bar, focused by the press, is no place. Its advanced filter's window gives none.
  useEffect(() => {
    const opened = openedFrom.current;
    if (!opened || open === opened.open) return;
    openedFrom.current = null; const from = opened.from;
    if (open !== null || !from || opened.open === "advanced") return;
    return giveFocusBack({ to: from, keepScroll: true, unlessOpened: true, ring: () => keyCameLast() || keysLedToLastPress(), when: () => {
      const active = document.activeElement, bar = barRef.current, holder = !!active && active !== from && !!bar && active.contains(bar);
      // The sorts' pill a press opened them from keeps no place either.
      return !active || active === document.body || !active.isConnected || holder || opened.open === "sort" && active.matches("[data-quick-sort]");
    } });
  }, [open]);

  // An open pill's editor or the sorts is a layer over the page: Escape or a
  // press outside the bar closes it, and on a desktop the press goes on to
  // what it pressed, as the bar's windows have no shade. A select's
  // choices are a layer of their own over it.
  const barLayer = useOverlayLayer(open !== null, { kind: "popover", ref: barRef, restoreFocus: false, onEscape: () => setOpen(null), onOutsidePress: () => setOpen(null), pressGoesOn: !phone,
    // On a phone a pill's editor is a sheet at the page's end, still the bar's, as are the sheets it opens;
    // the advanced filter's window is over the page, still the bar's.
    inside: () => [...document.querySelectorAll("[data-phone-sheet], [data-phone-sheet-menu], [data-phone-sheet-shade], [data-quick-advanced-filter-editor]")] });

  const usedProperties = new Set(quick.filter(isSingleFilter).map(({ propertyId }) => propertyId));
  const addable = propertyPickerOrder(filterProperties.filter(({ id }) => !usedProperties.has(id)));
  // The add menu holds the keys while open. Closed, it leaves the focus on
  // the page when a press opened it, the next key going nowhere; opened by
  // the keys, Escape returns to its button.
  const addButtonRef = useRef<HTMLButtonElement>(null), addMenuRef = useRef<HTMLDivElement>(null), addByKeys = useRef(false);
  // Its "고급 필터 추가" or "고급 필터" hands its place to the advanced filter's
  // window, the focus left on nothing.
  const toAdvanced = useRef(false);
  const addLayer = useOverlayLayer(open === "add", { kind: "popover", ref: addMenuRef, restoreFocus: addByKeys.current, onEscape: () => setOpen(null),
    onOutsidePress: () => setOpen(null), pressGoesOn: !phone && !addSheet,
    inside: () => [addButtonRef.current], returnFocusRef: addButtonRef, shouldRestoreFocus: () => !toAdvanced.current });
  const addPlace = usePopoverPlacement(addMenuRef, open === "add" && !addSheet ? (size, viewport) => placeAround(
    popoverRectOf(addButtonRef.current) ?? NO_RECT, size, viewport, { gap: 4, align: "start", margin: 8, ...toolbarListFit(viewport.height) }) : null, [], undefined, false);
  const addQuick = (property: DbProperty) => {
    commit([...quick, { propertyId: property.id, operator: defaultOperator(property, filterProperties), value: defaultValue(property, filterProperties) }]);
    setOpen(quick.length);
  };
  // "⌄" beside "모두에게 저장" holds "새 보기로 저장" and, while there are quick filters, "고급 통합 필터" — they become one
  // advanced filter, still unsaved, its editor open (as a pill's "고급 필터에 추가"): a menu 4px under the pair from its start,
  // kept 12px inside the window.
  const saveButtonRef = useRef<HTMLButtonElement>(null), saveMenuRef = useRef<HTMLDivElement>(null), saveGroupRef = useRef<HTMLSpanElement>(null);
  const saveLayer = useOverlayLayer(open === "save", { kind: "popover", ref: saveMenuRef, onEscape: () => setOpen(null), onOutsidePress: () => setOpen(null), pressGoesOn: !phone,
    inside: () => [saveButtonRef.current], returnFocusRef: saveButtonRef });
  const savePlace = usePopoverPlacement(saveMenuRef, open === "save" ? (size, viewport) => placeAround(
    popoverRectOf(saveGroupRef.current) ?? NO_RECT, size, viewport, { gap: 4, align: "start" }) : null, [], undefined, false);
  const saveItems = [...(ownQuery?.onSaveAsNewView ? ["new"] : []), ...(advanced && quick.length > 0 ? ["merge"] : [])];
  const saveMenu = useNativeMenu({ items: saveItems, open: open === "save", menuRef: saveMenuRef,
    label: labels.saveOptionsMore, keyOf: (key) => key, textOf: (key) => key === "merge" ? labels.mergeIntoAdvancedFilter : labels.saveAsNewView,
    onAction: (key) => {
      if (key !== "merge") { setOpen(null); ownQuery?.onSaveAsNewView?.(); return; }
      onUpdateView(viewWithQuickFiltersInAdvanced(view));
      setOpen("advanced");
    } });
  const sorts = viewSorts(view);
  const advancedParts = advanced ? advancedFilterParts({ view, properties: filterProperties, snapshot, onUpdateView }) : null;
  const advancedCount = advancedParts?.count ?? 0;
  const populated = quick.length > 0 || sorts.length > 0 || advancedCount > 0 || Boolean(ownQuery) || Boolean(tabFilter);
  const shownPopulated = populated && !hidden;
  useEffect(() => { if (shownPopulated) onPopulated?.(); }, [shownPopulated, onPopulated]);
  if (hidden || (toolbarSheet && phone) || (!populated && !kept)) return null;
  const overBounds = queryConfigOverBounds(view.config, nativeBoardQueryBounds);
  // What the viewer changed from the view's own carries an orange dot.
  const saved = ownQuery?.saved;
  const savedQuick = (saved && Array.isArray(saved.config.quickFilters) ? saved.config.quickFilters : []) as QuickFilter[];
  const filterUnsaved = (filter: ViewFilter) => Boolean(saved) && !sameViewQuery({ quickFilters: [filter] },
    { quickFilters: savedQuick.filter((kept) => isSingleFilter(kept) && kept.propertyId === filter.propertyId) });
  const sortsUnsaved = Boolean(saved) && !sameViewQuery({ sorts: view.config.sorts }, { sorts: saved?.config.sorts });
  const advancedUnsaved = Boolean(saved) && !sameViewQuery(
    { filterGroup: view.config.filterGroup, filters: view.config.filters, filterConjunction: view.config.filterConjunction },
    { filterGroup: saved?.config.filterGroup, filters: saved?.config.filters, filterConjunction: saved?.config.filterConjunction });

  return (<FilterPageMakerScope cells={cells}>
    <div ref={barRef} className={styles.bar} role="toolbar" aria-label={labels.quickFilters} data-quick-filter-bar data-dashboard-filter-bar={view.type === "dashboard" ? "" : undefined}>
      {/* One line that scrolls sideways past its end, "초기화 · 모두에게 저장" kept after it. */}
      <div className={styles.pills} data-quick-filter-pills>
      {sorts.length > 0 && (
        <>
          <SortPill view={view} properties={toolbarProperties} writable={writable} open={open === "sort"} unsaved={sortsUnsaved} zIndex={barLayer.zIndex}
            onOpenChange={(next, pressed) => {
              // Pressed open, the sorts hand the focus to the toolbar's "정렬" as they close, as its own sorts do.
              if (next && pressed) openedFrom.current = { open: "sort", from: barRef.current?.closest("[data-database-view]")?.querySelector<HTMLElement>('[data-database-toolbar-menu="sort"]') ?? null };
              setOpen(next ? "sort" : null);
            }} onUpdateView={onUpdateView} />
          <span className={styles.divider} aria-hidden="true" />
        </>
      )}
      {advancedCount > 0 && (
        <AdvancedFilterPill view={view} properties={filterProperties} snapshot={snapshot} writable={writable}
          open={open === "advanced"} unsaved={advancedUnsaved} onOpenChange={(next) => setOpen(next ? "advanced" : null)} onUpdateView={onUpdateView} />
      )}
      {tabFilter ? (
        // A one-way relation tab's rows, set by the page's layout (PageLayoutTabFilterContext).
        <span className={styles.pill} data-layout-tab-filter aria-disabled="true"><span>{tabFilter.label}</span></span>
      ) : null}
      {quick.map((filter, index) => {
        if (!isSingleFilter(filter)) {
          const count = groupSize(filter);
          return (
            <span key={`group:${index}`} className={styles.pill} data-quick-filter-group={index}>
              <span>{labels.quickFilterGroup(count)}</span>
              {writable && (
                <button type="button" aria-label={labels.removeQuickFilter(labels.quickFilterGroup(count))}
                  onClick={() => commit(quick.filter((_item, current) => current !== index))}>
                  <X size="tiny" />
                </button>
              )}
            </span>
          );
        }
        return (
          <FilterBarPill Pill={QuickFilterPill} key={filter.propertyId} filter={filter} properties={filterProperties}
            snapshot={snapshot} writable={writable} open={open === index} unsaved={filterUnsaved(filter)} onOpenChange={(next) => setOpen(next ? index : null)}
            onChange={(next) => commit(quick.map((item, current) => current === index ? next : item))}
            onRemove={() => {
              setOpen(null);
              commit(quick.filter((_item, current) => current !== index));
            }}
            onToAdvanced={advanced ? () => {
              // Its rule's pill opens with the rule's editor.
              onUpdateView(viewWithQuickFilterInAdvanced(view, index));
              setOpen("advanced");
            } : undefined} />
        );
      })}
      {/* Kept with every property filtered, its list then "결과 없음". */}
      {writable && (
        <span className={styles.pillWrap}>
          <button ref={addButtonRef} type="button" className={styles.add} aria-haspopup="menu" aria-expanded={open === "add"}
            data-quick-filter-add onClick={(event) => { toAdvanced.current = false; addByKeys.current = event.detail === 0; setOpen(open === "add" ? null : "add"); }}>
            <Plus size="tiny" trim /><span>{addLabel ?? labels.addQuickFilter}</span>
          </button>
          {/* The toolbar's "필터" picker: a focused "필터 기준" search, the properties, and
              "고급 필터 추가" (QuickFilterAddPicker); a wider touch screen's in a half sheet. */}
          {open === "add" && (() => {
            const footer = advancedParts ? advancedFilterPickerRow(advancedParts.items, {
              onAdd: () => { toAdvanced.current = true; advancedParts.add(); setOpen("advanced"); },
              onOpen: () => { toAdvanced.current = true; setOpen("advanced"); },
            }) : undefined;
            const pick = (picked: DbProperty) => { const property = addable.find(({ id }) => id === picked.id); if (property) addQuick(property); };
            return addSheet ? <QuickFilterAddSheet properties={addable} footer={footer} sheetRef={addMenuRef} zIndex={addLayer.zIndex}
              onKeyDown={addLayer.onKeyDown} onPick={pick} onClose={() => setOpen(null)} /> : (
              <PopoverLayer><div ref={addMenuRef} className={`${styles.popover} ${styles.placed} ${styles.addPicker}`} role="dialog" aria-label={labels.addQuickFilter} data-property-picker-window=""
                style={{ ...popoverPlacementStyle(addPlace), zIndex: addLayer.zIndex }}>
                <QuickFilterAddPicker properties={addable} footer={footer} onPick={pick} />
              </div></PopoverLayer>
            );
          })()}
        </span>
      )}
      {overBounds.filters && (
        <span className={styles.overBound} role="status" data-filters-over-bound>
          {i18next.t("databaseView:filtersOverBound", { count: nativeBoardQueryBounds.maxFilters, max: nativeBoardQueryBounds.maxFilters })}
        </span>
      )}
      {overBounds.groups && (
        <span className={styles.overBound} role="status" data-filter-groups-over-bound>
          {i18next.t("databaseView:filterGroupsOverBound")}
        </span>
      )}
      {overBounds.sorts && (
        <span className={styles.overBound} role="status" data-sorts-over-bound>
          {i18next.t("databaseView:sortsOverBound", { count: nativeBoardQueryBounds.maxSorts, max: nativeBoardQueryBounds.maxSorts })}
        </span>
      )}
      </div>
      {/* "초기화" and "모두에게 저장" go away once pressed, so a mouse press on either leaves the focus where it was
          (the sort or filter button a closed window gave it back to, its ring kept) for the next key to go on from. */}
      {ownQuery && (
        <span className={`${styles.ownQuery} ${touchStyles.group}`} data-own-view-query title={labels.ownViewQueryHint}>
          <button type="button" className={`${styles.reset} ${touchStyles.reset}`} data-own-view-query-reset onMouseDown={keepFocusAtPress} onClick={ownQuery.onReset}>
            {labels.resetOwnViewQuery}
          </button>
          {ownQuery.onSaveForEveryone && (
            <span ref={saveGroupRef} className={styles.pillWrap}>
              <button type="button" className={`${styles.saveForEveryone} ${touchStyles.save}`} data-save-view-for-everyone
                onMouseDown={keepFocusAtPress} onClick={ownQuery.onSaveForEveryone}>
                {labels.saveViewForEveryone}
              </button>
              {saveItems.length > 0 && (
                <button ref={saveButtonRef} type="button" className={`${styles.saveForEveryone} ${touchStyles.save} ${touchStyles.more}`} aria-label={labels.saveOptionsMore}
                  aria-haspopup="menu" aria-expanded={open === "save"} data-save-view-options onClick={() => setOpen(open === "save" ? null : "save")}>
                  <SplitChevronDown size="small" aria-hidden="true" />
                </button>
              )}
              {open === "save" && (
                <PopoverLayer><div {...saveMenu.menuProps} ref={saveMenuRef} className={`${styles.popover} ${styles.placed} ${styles.saveMenu}`}
                  style={{ ...popoverPlacementStyle(savePlace), zIndex: saveLayer.zIndex }}>
                  {saveItems.map((key) => (
                    <NativeMenuItem key={key} state={saveMenu.state} itemKey={key} className={styles.menuItem}
                      data-save-as-new-view={key === "new" ? "" : undefined} data-merge-into-advanced={key === "merge" ? "" : undefined}>
                      {({ labelProps }) => <span {...labelProps}>{key === "merge" ? labels.mergeIntoAdvancedFilter : labels.saveAsNewView}</span>}
                    </NativeMenuItem>
                  ))}
                </div></PopoverLayer>
              )}
            </span>
          )}
        </span>
      )}
    </div>
  </FilterPageMakerScope>);
}

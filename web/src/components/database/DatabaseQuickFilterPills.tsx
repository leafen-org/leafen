import { useRef } from "react";
import type { GraphView } from "@/contentGraph";
import { CountChevronDown, FilterIcon, SortIcon, StraightArrowDown, StraightArrowUp } from "@/icons/leafen";
import type { DbProperty } from "@/lib/types";
import { PhoneSheet } from "../shell/PhoneSheet";
import { DatabaseSortSettings, viewSorts } from "./DatabaseSortSettings";
import { advancedFilterParts } from "./DatabaseAdvancedFilter";
import { AdvancedFilterWindow } from "./DatabaseAdvancedFilterEditor";
import { advancedPillPress } from "./useFilterWindowKeys";
import type { DatabaseFilterSnapshot } from "./databaseFilterSnapshot";
import { databaseViewLabels } from "./databaseViewLabels";
import { toolbarListFit } from "./databaseToolbarModel";
import { PopoverLayer } from "@/lib/popoverLayer";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { SheetWindowContext } from "@/components/shell/sheetWindow";
import { ownWords } from "@/lib/textDirection";
import styles from "./DatabaseQuickFilterBar.module.css";

// The filter bar's sorts pill and its advanced filter pill (DatabaseQuickFilterBar), each with its window or phone sheet.

const NO_RECT = { top: 0, bottom: 0, left: 0, right: 0 };

/**
 * The view's sorts as the bar's first pill: one sort names its property after an arrow of its
 * direction, more read "정렬 2개"; pressing it opens the sorts' editor under it, placed as the
 * toolbar's lists (toolbarListFit).
 */
export function SortPill({ view, properties, writable, open, unsaved = false, visitor, zIndex, onOpenChange, onUpdateView }: {
  view: GraphView;
  /** The bar's layer, which the sorts' window is drawn in over the page. */
  zIndex?: number;
  unsaved?: boolean;
  /** Someone reading the page by its link or on its site. */
  visitor?: boolean;
  properties: DbProperty[];
  writable: boolean;
  open: boolean;
  /** `pressed`: opened by a press, not the keys. */
  onOpenChange(open: boolean, pressed?: boolean): void;
  onUpdateView(view: GraphView): void;
}) {
  const labels = databaseViewLabels();
  const { phone } = useSidebarLayout(true);
  const sorts = viewSorts(view);
  const only = sorts.length === 1 ? sorts[0] : undefined;
  const name = only ? properties.find(({ id }) => id === only.propertyId)?.name ?? "" : labels.sortCountPill(sorts.length);
  const Icon = only ? (only.direction === "desc" ? StraightArrowDown : StraightArrowUp) : SortIcon;
  const pillRef = useRef<HTMLButtonElement>(null), panelRef = useRef<HTMLDivElement>(null);
  const place = usePopoverPlacement(panelRef, open && !phone ? (size, viewport) => placeAround(
    popoverRectOf(pillRef.current) ?? NO_RECT, size, viewport, { gap: 4, align: "start", marginY: 8, ...toolbarListFit(viewport.height) }) : null, [], undefined, false);
  return (
    <span className={styles.pillWrap}>
      <button ref={pillRef} type="button" className={styles.pill} data-quick-sort aria-haspopup="dialog" aria-expanded={open}
        disabled={!writable} aria-label={labels.editSorts} onClick={(event) => onOpenChange(!open, event.detail > 0)}>
        <Icon size={only ? "tiny" : "small"} trim aria-hidden="true" />
        <span {...(only ? ownWords() : undefined)}>{name}</span>
        <CountChevronDown size="tiny" trim className={styles.pillChevron} aria-hidden="true" />
        {unsaved ? <span className={styles.unsaved} aria-hidden="true" data-unsaved /> : null}
      </button>
      {open && phone ? (
        // On a phone, the sheet the toolbar's "정렬" opens.
        <PhoneSheet title={labels.sorts} label={labels.editSorts} onClose={() => onOpenChange(false)} data={{ "data-quick-sort-editor": "" }}>
          <DatabaseSortSettings view={view} properties={properties} onUpdateView={onUpdateView} sheet />
        </PhoneSheet>
      ) : open ? (
        <PopoverLayer><div ref={panelRef} className={`${styles.popover} ${styles.placed} ${styles.sortPopover}`} role="dialog" aria-label={labels.editSorts}
          data-quick-sort-editor style={{ ...popoverPlacementStyle(place), zIndex }}>
          <DatabaseSortSettings view={view} properties={properties} onUpdateView={onUpdateView} visitor={visitor} />
        </div></PopoverLayer>
      ) : null}
    </span>
  );
}

/**
 * The view's advanced filter as a pill after the sorts: "규칙 N개", which
 * opens its rules' editor under it. A touch screen edits them as a phone
 * does, in the "고급 필터" sheet; wider than a phone that sheet is the window
 * in the screen's middle over a darker shade, "완료" at its head's end, as a
 * quick filter's value (sheetWindow.ts).
 */
export function AdvancedFilterPill({ view, properties, snapshot, writable, open, unsaved = false, onOpenChange, onUpdateView }: {
  view: GraphView;
  unsaved?: boolean;
  properties: DbProperty[];
  snapshot: DatabaseFilterSnapshot;
  writable: boolean;
  open: boolean;
  onOpenChange(open: boolean): void;
  onUpdateView(view: GraphView): void;
}) {
  const labels = databaseViewLabels();
  const { phone, touch } = useSidebarLayout(true);
  const advanced = advancedFilterParts({ view, properties, snapshot, onUpdateView });
  const pillRef = useRef<HTMLButtonElement>(null);
  const close = () => onOpenChange(false);
  if (advanced.count === 0) return null;
  return (
    <span className={styles.pillWrap}>
      <button ref={pillRef} type="button" className={styles.pill} data-quick-advanced-filter aria-haspopup="dialog" aria-expanded={open}
        disabled={!writable} {...advancedPillPress(open, () => onOpenChange(!open))}>
        <FilterIcon size="small" trim aria-hidden="true" />
        <span>{labels.advancedFilterPill(advanced.items)}</span>
        <CountChevronDown size="tiny" trim className={styles.pillChevron} aria-hidden="true" />
        {unsaved ? <span className={styles.unsaved} aria-hidden="true" data-unsaved /> : null}
      </button>
      {open && phone ? (
        // On a phone, the "고급 필터" sheet; "필터 제거" closes it with the pill.
        <PhoneSheet title={labels.sheetAdvancedFilter} label={labels.advancedFilterPill(advanced.items)} onClose={close}
          data={{ "data-quick-advanced-filter-editor": "" }}>
          {advanced.sheetEditor(close)}
        </PhoneSheet>
      ) : open && touch ? (
        <SheetWindowContext.Provider value={true}>
          <PhoneSheet size="screen" title={labels.sheetAdvancedFilter} label={labels.advancedFilterPill(advanced.items)} onClose={close}
            action={{ label: labels.sheetDone, onPress: close }} data={{ "data-quick-advanced-filter-editor": "" }}>
            {advanced.sheetEditor(close)}
          </PhoneSheet>
        </SheetWindowContext.Provider>
      ) : open ? (
        <AdvancedFilterWindow anchor={pillRef} label={labels.advancedFilterPill(advanced.items)} onClose={close}>
          {advanced.editor}
        </AdvancedFilterWindow>
      ) : null}
    </span>
  );
}

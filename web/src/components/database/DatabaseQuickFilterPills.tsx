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
import { ownWords } from "@/lib/textDirection";
import styles from "./DatabaseQuickFilterBar.module.css";

// The filter bar's sorts pill and its advanced filter pill (DatabaseQuickFilterBar), each with its window or phone sheet.

const NO_RECT = { top: 0, bottom: 0, left: 0, right: 0 };

/**
 * The view's sorts as the bar's first pill, as Notion's (seen 2026-10-01): one
 * sort names its property after an arrow of its direction, more read "정렬
 * 2개"; pressing it opens the sorts' editor under it, placed as the toolbar's lists (toolbarListFit).
 */
export function SortPill({ view, properties, writable, open, unsaved = false, zIndex, onOpenChange, onUpdateView }: {
  view: GraphView;
  /** The bar's layer, which the sorts' window is drawn in over the page. */
  zIndex?: number;
  unsaved?: boolean;
  properties: DbProperty[];
  writable: boolean;
  open: boolean;
  onOpenChange(open: boolean): void;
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
        disabled={!writable} aria-label={labels.editSorts} onClick={() => onOpenChange(!open)}>
        <Icon size={only ? "tiny" : "small"} trim aria-hidden="true" />
        <span {...(only ? ownWords() : undefined)}>{name}</span>
        <CountChevronDown size="tiny" trim className={styles.pillChevron} aria-hidden="true" />
        {unsaved ? <span className={styles.unsaved} aria-hidden="true" data-unsaved /> : null}
      </button>
      {open && phone ? (
        // On a phone, the sheet the toolbar's "정렬" opens (Notion's, seen 2026-10-21).
        <PhoneSheet title={labels.sorts} label={labels.editSorts} onClose={() => onOpenChange(false)} data={{ "data-quick-sort-editor": "" }}>
          <DatabaseSortSettings view={view} properties={properties} onUpdateView={onUpdateView} sheet />
        </PhoneSheet>
      ) : open ? (
        <PopoverLayer><div ref={panelRef} className={`${styles.popover} ${styles.placed} ${styles.sortPopover}`} role="dialog" aria-label={labels.editSorts}
          data-quick-sort-editor style={{ ...popoverPlacementStyle(place), zIndex }}>
          <DatabaseSortSettings view={view} properties={properties} onUpdateView={onUpdateView} />
        </div></PopoverLayer>
      ) : null}
    </span>
  );
}

/**
 * The view's advanced filter as a pill after the sorts, as Notion's (seen
 * 2026-10-04): "규칙 N개", which opens its rules' editor under it.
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
  const { phone } = useSidebarLayout(true);
  const advanced = advancedFilterParts({ view, properties, snapshot, onUpdateView });
  const pillRef = useRef<HTMLButtonElement>(null);
  if (advanced.count === 0) return null;
  return (
    <span className={styles.pillWrap}>
      <button ref={pillRef} type="button" className={styles.pill} data-quick-advanced-filter aria-haspopup="dialog" aria-expanded={open}
        disabled={!writable} {...advancedPillPress(open, () => onOpenChange(!open))}>
        <FilterIcon size="small" trim aria-hidden="true" />
        <span>{labels.advancedFilterPill(advanced.count)}</span>
        <CountChevronDown size="tiny" trim className={styles.pillChevron} aria-hidden="true" />
        {unsaved ? <span className={styles.unsaved} aria-hidden="true" data-unsaved /> : null}
      </button>
      {open && phone ? (
        // On a phone, the "고급 필터" sheet (Notion's, seen 2026-10-21); "필터 제거" closes it with the pill.
        <PhoneSheet title={labels.sheetAdvancedFilter} label={labels.advancedFilterPill(advanced.count)} onClose={() => onOpenChange(false)}
          data={{ "data-quick-advanced-filter-editor": "" }}>
          {advanced.sheetEditor(() => onOpenChange(false))}
        </PhoneSheet>
      ) : open ? (
        <AdvancedFilterWindow anchor={pillRef} label={labels.advancedFilterPill(advanced.count)} onClose={() => onOpenChange(false)}>
          {advanced.editor}
        </AdvancedFilterWindow>
      ) : null}
    </span>
  );
}

import {
  createContext,
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode,
  type RefObject,
  useContext,
  useEffect,
  useLayoutEffect,
  useRef,
} from "react";
import { createPortal } from "react-dom";
import { FocusScope, useDialog } from "react-aria";
import { createFocusManager } from "@react-aria/focus";
import { editorStepsPageHistory } from "./tableCellKeys";
import { pickerFilledFromCell } from "./cellFilledPicker";
import { heldBack, useCellPickerHold } from "./cellPickerHold";
import { tabLeavesCellEditor } from "./tableCellEditorTab";
import { revealOpenedCell } from "./tableCellReveal";
import { whenPointersLetGo } from "@/lib/openingPress";
import type { SearchKeys } from "@/lib/overlayKinds";
import { Backdrop, layerOpenOver } from "@/lib/overlayLayer";
import { placeAround, popoverBackdropStyle, popoverPlacementStyle, popoverRectOf, usePopoverPlacement, type PopoverRect, placeBesideRow } from "@/lib/popoverPlacement";
import { inlineEndX, inlineStartX } from "@/lib/readingDirection";

export function openEditorFromCellBackground(
  event: React.MouseEvent<HTMLDivElement>,
  openEditor: () => void,
) {
  const target = event.target instanceof HTMLElement ? event.target : null;
  if (target?.closest("button, a, input, textarea, select")) return;
  openEditor();
}

/**
 * Where a cell's picker opens for something else than its cell: the table's
 * selection bar, editing every selected row at once. A picker that covers
 * its cell covers the host's button and one that opens under its cell, the
 * date's, opens under the button, as a verification's does there; either gives focus back to the button and
 * tells the host while it is open.
 */
export type CellPickerHost = {
  buttonRef: RefObject<HTMLElement | null>;
  /** Called as a picker opens; what it returns, as it closes. */
  opened(): () => void;
};
export const CellPickerHostContext = createContext<CellPickerHost | null>(null);

// What a value's editor opens over, wherever the value shows: a table's
// cell, a timeline table's, a page's property value — in its list, a
// template's, a wiki's line over the title, a layout's pinned ones — or the
// selection bar's property button.
const VALUE_CELLS = '[role="gridcell"], [data-timeline-table-cell], [data-row-property-value], [data-property-value-box], [data-cell-picker-host]';
// A page's property value starts its box 4px into its cell, where its text
// starts 6px further (DatabaseRowPage.module.css `.rowPropertyValueInset`).
const PAGE_VALUE_BOX_INSET = 4;
// A row page's related page line reaches 48px before its page, the box its
// "+" picker covers (`[data-row-relation-chip]`).
const RELATION_LINE_REACH = 48;

/** The cell holding a value whose editor the trigger opens, if it shows in one. */
export function propertyValueCell(trigger: Element | null | undefined): HTMLElement | null {
  return trigger?.closest<HTMLElement>(VALUE_CELLS) ?? null;
}

// The box a value's editor covers or hangs from, by its start, 1px before the value: a
// table's cell with the line over it, as wide as the cell, where it stood as the editor
// opened though its row moved or left since (cellPickerHold.ts); a page's value
// level with its box, to its end; a row page's related page line from 48px
// before it.
function valueBox(cell: HTMLElement) {
  const rect = cell.getBoundingClientRect();
  if (cell.matches('[role="gridcell"], [data-timeline-table-cell]')) {
    const { x, y } = heldBack(cell);
    return { top: rect.top - 1 + y, bottom: rect.bottom - 1 + y, start: inlineStartX(rect, -1, cell) + x, width: rect.width };
  }
  const inset = cell.matches("[data-row-property-value]") ? PAGE_VALUE_BOX_INSET
    : cell.matches("[data-row-relation-chip]") ? -RELATION_LINE_REACH : 0;
  const start = inlineStartX(rect, inset - 1, cell);
  return { top: rect.top, bottom: rect.bottom - 1, start, width: Math.abs(inlineEndX(rect, 0, cell) - start) };
}

/** A value's top, which a picker covering it opens from (or rises from). */
function valueCellTop(cell: HTMLElement): PopoverRect {
  return {
    contextElement: cell,
    get top() { return valueBox(cell).top; },
    get bottom() { return valueBox(cell).top; },
    get left() { return valueBox(cell).start; },
    get right() { return valueBox(cell).start; },
  };
}

/** How tall the value was as its window opened, kept while that window is open. */
type OpenedHeight = { height?: number; screen?: string };

/**
 * A value's foot, the line the date's window and the formula's editor hang
 * from, in a line of any height: under it, or over it, its own foot on the
 * line, where only that side has room (FOOT_PLACEMENT). The line stays as far
 * under the value's top as it was when the window opened: an end date or a
 * time turned on wraps the value onto one more line, and the window, going
 * down with the cell's foot, took the arrow or the day about to be pressed
 * from under the pointer. The screen's own size changed measures it again.
 */
export function valueCellFoot(cell: HTMLElement, opened: OpenedHeight = {}): PopoverRect {
  const foot = () => {
    const box = valueBox(cell), screen = `${window.innerWidth} ${window.innerHeight}`;
    if (opened.screen !== screen) Object.assign(opened, { height: box.bottom - box.top, screen });
    return box.top + (opened.height ?? 0);
  };
  return {
    contextElement: cell,
    get top() { return foot(); },
    get bottom() { return foot(); },
    get left() { return valueBox(cell).start; },
    get right() { return valueBox(cell).start; },
  };
}

/**
 * How what hangs from a value's foot is placed: under the line where it fits,
 * else over it where it fits there, else under it moved up into the window, on
 * the side it took while it stays open. It shows at once, as a date
 * window under its cell (popoverAppear.ts).
 */
export const FOOT_PLACEMENT = { gap: 0, whole: true, holdSide: true, appear: "none" } as const;

export function CellMenuPortal<T extends HTMLElement>({
  triggerRef,
  onClose,
  ariaLabel,
  className,
  backdropClassName,
  width = 240,
  scroll = true,
  cover = false,
  fitWidth = false,
  widestLine = false,
  coverRef,
  beside = false,
  rise = false,
  under = false,
  sideBy,
  gap = 2,
  align = "start",
  halfHigh = false,
  restoreFocus = true,
  shouldRestoreFocus,
  searchKeys,
  focusFirst = true,
  tabLeavesCell = false,
  containFocus = true,
  bareTakesFocus = false,
  onKeyDown,
  popoverRef,
  children,
}: {
  triggerRef: RefObject<T | null>;
  onClose: () => void;
  ariaLabel: string;
  className: string;
  backdropClassName?: string;
  width?: number;
  scroll?: boolean;
  /** Opens over the value holding the trigger, from its top left, at least as wide as it. */
  cover?: boolean;
  /**
   * Grows past its width to its widest line, up to the window less its
   * margins, and moves back in from the window's edge.
   */
  fitWidth?: boolean;
  /**
   * As wide as its widest line that doesn't wrap, never under its width and
   * at most the window less its margins.
   */
  widestLine?: boolean;
  /** What it covers instead of the trigger's value: a row page's related page line, its "+". */
  coverRef?: RefObject<HTMLElement | null>;
  /**
   * Opens beside the window holding the trigger row, its top on the row's,
   * not over the rows under it; "row", beside the row's own end, over the
   * window's edge (placeBesideRow `onRow`).
   */
  beside?: boolean | "row";
  /** Moved up to show whole where the window ends. */
  rise?: boolean;
  /** Hangs from the foot of the value holding the trigger, not from the trigger (FOOT_PLACEMENT). */
  under?: boolean;
  /** The height its side is chosen by, where that is its full height rather than its present one (a relation's). */
  sideBy?: number;
  /** Its distance from the trigger it opens under or over; a board's "+ 신규 그룹" picker's is none. */
  gap?: number;
  /**
   * Where it lines up with its trigger: its start, centred on it as an automation's database picker, or its end, as
   * a status option's group list hangs from its row (OptionGroupList).
   */
  align?: "start" | "end" | "center";
  /**
   * Stops at half the window's height, all of it scrolling.
   */
  halfHigh?: boolean;
  /** What ⌘K and ⌘P do over it (overlayKinds.ts); a date's editor keeps ⌘K. */
  searchKeys?: SearchKeys;
  /** Whether its closing hands the focus back to its opener; a card's slot's leaves it on the page. */
  restoreFocus?: boolean;
  /** Asked as it closes: false leaves the focus on nothing, as a verification's chosen length does. */
  shouldRestoreFocus?: () => boolean;
  /** Whether its opening puts the focus on its first control; a schedule's details take none. */
  focusFirst?: boolean;
  /** In a table, Tab closes it and chooses the cell beside, as the cell pickers and files list do (tableCellEditorTab.ts). */
  tabLeavesCell?: boolean;
  /** Tab goes round it; without, a window opened from it (a thread its marked words opened) takes the focus too. */
  containFocus?: boolean;
  /**
   * A press on its bare part (a word, a line, its edge) takes the focus out of a field in it to the window itself;
   * without, the field keeps it.
   */
  bareTakesFocus?: boolean;
  onKeyDown?: (event: ReactKeyboardEvent<HTMLDivElement>) => void;
  popoverRef?: RefObject<HTMLDivElement | null>;
  children: ReactNode | ((placed: boolean) => ReactNode);
}) {
  const ownRef = useRef<HTMLDivElement>(null), menuRef = popoverRef ?? ownRef;
  const entered = useRef(false);
  const host = useContext(CellPickerHostContext);
  const returnFocusRef = host?.buttonRef ?? triggerRef;
  useEffect(() => host?.opened(), [host]);
  useCellPickerHold(triggerRef);
  // One its cell fills (cellFilledPicker.ts) leaves the focus on the cell: Aria's dialog takes none while it is said to be entering.
  const { dialogProps } = useDialog({ "aria-label": ariaLabel, isEntering: pickerFilledFromCell(triggerRef.current) }, menuRef);
  // Under the trigger, or over it where only that side has room, else cut on
  // the roomier side, and on that side while it stays open. A cell's picker
  // covers its cell: its top left on the cell's, flipping up from there.
  const cell = cover ? coverRef?.current ?? propertyValueCell(triggerRef.current) : null;
  const foot = under ? propertyValueCell(triggerRef.current) : null, openedHeight = useRef<OpenedHeight>({});
  // A table's cell it opens from comes into the table's and the page's room
  // first, as its written value's box does (tableCellReveal.ts), so it is
  // placed by where the cell then stands: before its placing's own (once
  // the press that opened it lets go, where it opened before that).
  useLayoutEffect(() => {
    const opened = propertyValueCell(triggerRef.current);
    if (opened?.matches("[data-table-cell]")) whenPointersLetGo(() => { if (opened.isConnected) revealOpenedCell(opened); });
  }, [triggerRef]);
  // A wider value widens it to the value's box; a picker asking for more keeps its own.
  const shownWidth = cell ? Math.max(width, Math.round(valueBox(cell).width)) : width;
  const pos = usePopoverPlacement(menuRef, (size, viewport) => {
    if (beside) return placeBesideRow(triggerRef.current, size, viewport, beside === "row");
    const row = popoverRectOf(triggerRef.current) ?? { top: 0, bottom: 0, left: 0, right: 0 };
    if (foot) return placeAround(valueCellFoot(foot, openedHeight.current), size, viewport, FOOT_PLACEMENT);
    return placeAround(cell ? valueCellTop(cell) : row, size, viewport,
      { gap: cell ? 0 : gap, align: cell ? "start" : align, minHeight: 160, rise, holdSide: true, sideBy, ...(halfHigh ? { cap: viewport.height / 2 } : {}),
        // A value's own editor over its cell shows at once (popoverAppear.ts).
        ...(cell ? { appear: "none" as const } : {}) });
  }, [triggerRef, shownWidth, cell, foot, beside, rise, sideBy, gap, align, halfHigh], undefined, { kind: "menu", searchKeys: searchKeys ?? "over", onEscape: onClose, onOutsidePress: onClose,
    inside: () => [triggerRef.current, host?.buttonRef.current], restoreFocus, returnFocusRef, shouldRestoreFocus });
  const placed = popoverPlacementStyle(pos);
  // In a table, where Tab leaves it, the focus isn't held in it: a files
  // list leaves it on nothing once a link is added, and Tab then is
  // still this window's while nothing is open over it.
  const inTableCell = tabLeavesCell && Boolean(triggerRef.current?.closest("[data-table-cell]"));
  useEffect(() => {
    if (!inTableCell) return undefined;
    const onTab = (event: KeyboardEvent) => {
      const active = document.activeElement, menu = menuRef.current;
      if (active && active !== document.body || !menu?.isConnected || layerOpenOver(menu)) return;
      tabLeavesCellEditor(event, triggerRef.current, onClose);
    };
    window.addEventListener("keydown", onTab);
    return () => window.removeEventListener("keydown", onTab);
  });
  useEffect(() => {
    if (!pos || entered.current) return;
    entered.current = true;
    if (!focusFirst || pickerFilledFromCell(triggerRef.current)) return;
    if (menuRef.current === document.activeElement || !menuRef.current?.contains(document.activeElement)) createFocusManager(menuRef).focusFirst({ tabbable: true });
  }, [Boolean(pos)]);
  const contained = containFocus && !inTableCell;
  const content = typeof children === "function" ? children(Boolean(pos)) : children;
  // Where a bare press takes the focus, the window itself is inside its focus scope, which keeps the focus there
  // rather than sending it back to the field it left.
  const popover = (
    <div
      ref={menuRef}
      className={className}
      style={{
        position: "fixed",
        zIndex: 1001,
        // The window's margins bound it (popoverPlacementStyle's maxWidth).
        ...(fitWidth ? { width: "max-content", minWidth: shownWidth }
          : widestLine ? { width: "min-content", minWidth: shownWidth } : { width: shownWidth }),
        ...placed,
        // A menu with its own scrolling list keeps it; the cut only bounds it.
        ...(scroll ? {} : { overflowY: undefined }),
      }}
      {...dialogProps}
      onKeyDown={(event) => {
        if (editorStepsPageHistory(triggerRef.current, event.nativeEvent)) {
          event.preventDefault();
          event.stopPropagation();
          return;
        }
        onKeyDown?.(event);
        // A Tab the cell's window keeps (a file's name being written) goes round it, as its focus scope did.
        if (inTableCell && event.key === "Tab" && !event.defaultPrevented && !event.altKey && !event.ctrlKey && !event.metaKey) {
          event.preventDefault();
          const round = createFocusManager(menuRef);
          if (event.shiftKey) round.focusPrevious({ wrap: true, tabbable: true }); else round.focusNext({ wrap: true, tabbable: true });
        }
      }}
      // Before its search or field: a picker's Tab picks nothing here.
      onKeyDownCapture={tabLeavesCell ? (event) => { tabLeavesCellEditor(event, triggerRef.current, onClose); } : undefined}
    >
      {bareTakesFocus ? content : <FocusScope contain={contained}>{content}</FocusScope>}
    </div>
  );
  return createPortal(
    <>
      <Backdrop under="menu"
        className={backdropClassName}
        style={popoverBackdropStyle(pos) ?? { zIndex: 1000 }}
      />
      {bareTakesFocus ? <FocusScope contain={contained}>{popover}</FocusScope> : popover}
    </>,
    document.body,
  );
}

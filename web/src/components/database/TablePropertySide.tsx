import { useLayoutEffect, useRef, type HTMLAttributes, type PointerEvent, type RefObject } from "react";
import { NativeMenuItem, useNativeMenu } from "@/lib/nativeMenu";
import { noteBesideList, trackPointer } from "@/lib/submenuHoverHold";
import { useBesideListLeaving } from "@/lib/besideListLeaving";
import { useSubmenuHover } from "../PageMenu";
import styles from "./databaseSheet";
import { useDatabaseStructureLocked } from "./databaseStructureLock";

/**
 * The pointer resting on a column menu's "정렬 ›", "계산 ›", "유형 변경 ›" or "속성 편집
 * ›" opens its list SUBMENU_SETTLE_MS after it came onto the row, as a press
 * does at once; resting that long on another row with a list opens that one
 * in its place, and on a row without one closes it, the focus the list held
 * going to the menu itself and the pointer's row lit; a row passed over
 * sooner, or one crossed on the way to the list, does neither (the one rule
 * of every list beside a row, PageMenu useSubmenuHover). A status
 * column's "다음과 같이 표시: ›" opens only on a press, and a button's "자동화 편집" opens its window. The
 * menu drawn up over its header where the window ends, a › row coming under
 * the still pointer of the press that opened it opens its list the same way
 * (`onMenuPointerOver`).
 */
export function useTablePropertySideHover<Kind extends string>({ open, menuRef, sideRef, onOpen, onClose, light }: {
  open: Kind | null;
  menuRef: RefObject<HTMLElement | null>;
  sideRef: RefObject<HTMLElement | null>;
  onOpen(kind: Kind, row: HTMLElement): void;
  onClose(): void;
  /** Lights the menu's row by its key. */
  light(key: string): void;
}) {
  // The row whose list the pointer opens takes the menu's light, as the one it closes the list on does, whichever led
  // before (Aria lights a row the pointer comes onto only while the pointer leads).
  const hover = useSubmenuHover(open, (kind, row) => { onOpen(kind as Kind, row); if (row.dataset.key) light(row.dataset.key); }, () => {
    const menu = menuRef.current, row = menu?.querySelector<HTMLElement>("[data-native-menu-item]:hover");
    if (sideRef.current?.contains(document.activeElement)) menu?.focus({ preventScroll: true });
    onClose();
    if (row?.dataset.key) light(row.dataset.key);
  });
  // Noted by its row, for the pointer on its way to it across the menu's other rows (pointerHeadsFor).
  useLayoutEffect(() => {
    const list = sideRef.current;
    const row = open ? menuRef.current?.querySelector(`[data-page-submenu-row="${CSS.escape(open)}"]`) : null;
    if (!list || !row) return undefined;
    trackPointer();
    return noteBesideList(row, list);
  }, [open, menuRef, sideRef]);
  return { onMenuPointerMove: hover.onPointerMove, onMenuPointerOver: hover.onPointerOver, onSidePointerMove: (event: PointerEvent<HTMLElement>) => { if (event.pointerType !== "touch") hover.hold(); } };
}

/**
 * A column menu's list beside it, drawn anew for each row's list (keyed by
 * it): another row's list taking its place, or Escape or ← closing it with
 * the menu staying, the one left fades out (besideListLeaving.ts); gone
 * with the menu, it goes at once.
 */
export function TablePropertySide({ sideRef, row, children, ...attributes }: {
  sideRef: RefObject<HTMLDivElement | null>;
  /** The menu's row the list is beside. */
  row(): Element | null;
} & HTMLAttributes<HTMLDivElement>) {
  useBesideListLeaving(true, () => sideRef.current, row);
  return <div ref={sideRef} tabIndex={-1} {...attributes}>{children}</div>;
}

/** "정렬" beside the column menu: its two directions in words alone, cut at the end where long. */
export function TableSortSideMenu({ label, focusOnOpen, ascending, descending, onSort }: {
  label: string; focusOnOpen: boolean; ascending: string; descending: string; onSort(direction: "asc" | "desc"): void;
}) {
  const menuRef = useRef<HTMLDivElement>(null);
  const directions = [{ key: "asc" as const, label: ascending }, { key: "desc" as const, label: descending }];
  const menu = useNativeMenu({ items: directions, open: true, menuRef, label, focusOnOpen, highlightOnOpen: true,
    keyOf: (direction) => direction.key, textOf: (direction) => direction.label, onAction: (direction) => onSort(direction.key) });
  return (
    <div {...menu.menuProps} ref={menuRef}>
      {directions.map((direction) => (
        <NativeMenuItem key={direction.key} state={menu.state} itemKey={direction.key} className={styles.propertyHeaderItem}>
          {({ labelProps }) => <span {...labelProps} className={styles.propertyHeaderItemText}>{direction.label}</span>}
        </NativeMenuItem>
      ))}
    </div>
  );
}

/**
 * Whether a column's menu is a locked database's: its structure not the
 * reader's (its lock, or a share to edit its content alone), its header still
 * opens a menu, which keeps its filter and sort alone, both lit where they
 * apply — no name, no other row. Its filter and sort stay the reader's own
 * until someone who may saves them (useDatabasePersonalQueries).
 */
export function useLockedColumnHead() {
  return useDatabaseStructureLocked();
}

/** The rows of a locked database's column menu (useLockedColumnHead): its filter and sort, lit where they apply; else all. */
export function columnHeadRows<Row extends { key: string; disabled?: boolean; dividerBefore?: boolean }>(locked: boolean,
  applies: { filter: boolean; sort: boolean }, rows: Row[]): Row[] {
  if (!locked) return rows;
  return rows.filter((row) => row.key === "filter" || row.key === "sort")
    .map((row) => ({ ...row, dividerBefore: false, disabled: !(row.key === "filter" ? applies.filter : applies.sort) }));
}

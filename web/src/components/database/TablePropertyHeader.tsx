import { memo, useMemo, useRef, useState, type CSSProperties, type PointerEvent, type Ref } from "react";
import { useTranslation } from "react-i18next";
import type { GraphProperty } from "@/contentGraph";
import type { DbProperty } from "@/lib/types";
import type { DragReorder } from "@/lib/useDragReorder";
import { POINTER_REORDER_END } from "@/lib/dragReorderPointer";
import { HeadInfoMark } from "./headInfoMark";
import { usePropertyDescriptionTip } from "./PropertyDescriptionTip";
import { PropertyAccessLock } from "./PropertyAccessMarks";
import { ButtonPropertyHeadMark, buttonPropertyUnfinished } from "./ButtonPropertyHeadMark";
import { RollupTargetTypeMark, useRollupTargetTypeTip } from "./RollupTargetWarning";
import { rollupWarnsOfTargetType } from "./rollupTargetType";
import { PropertyIcon } from "./PropertyIcon";
import { useDatabaseStructureLocked } from "./databaseStructureLock";
import { stickyPad, tableColumnMinWidth } from "./tableInteractionModel";
import { cellLineName, cellOnNamedLine } from "./tableCellLine";
import styles from "./databaseSheet";
import { inlineSign } from "@/lib/readingDirection";
import { columnWidthAfterKey } from "./columnWidthKeys";
import { tableColumnWidth } from "./tableViewModel";
import { ownWords } from "@/lib/textDirection";
import { useSidebarLayout } from "@/components/shell/AppShell";

type TablePropertyHeaderProps = {
  property: GraphProperty;
  width: number;
  readOnly: boolean;
  /** The table's columns, which a header drags along. */
  reorder: DragReorder;
  onOpenMenu(property: GraphProperty, returnTo: HTMLElement): void;
  onResize(propertyId: string, width: number): void;
  /** Where a frozen column sticks, from the left of the scrolling table. */
  stickyLeft?: CSSProperties["left"];
  frozenEdge?: boolean;
  /** The properties read so far by data source, which tell whether a rollup's rolled-up property changed type. */
  propertiesBySource?: Readonly<Record<string, readonly { id: string; type: string; config?: unknown }[] | undefined>>;
};

/**
 * A column's head, drawn again only when what it shows changes: the table is
 * drawn again for each value typed into it, and its heads with their menus
 * and tips took a tenth of each character's work.
 */
export function TablePropertyHeader(props: TablePropertyHeaderProps) {
  // A locked database's properties and columns stay as they are; its header still opens its filter and sort
  // (useLockedColumnHead) where a pointer presses it — a touch screen's column sheet stays shut as it was.
  const structureLocked = useDatabaseStructureLocked(), { phone, touch } = useSidebarLayout(true);
  const readOnly = props.readOnly || structureLocked, menuOff = props.readOnly || (structureLocked && (phone || touch));
  const latest = useRef(props);
  latest.current = props;
  const handlers = useMemo(() => ({
    onOpenMenu: (property: GraphProperty, returnTo: HTMLElement) => latest.current.onOpenMenu(property, returnTo),
    onResize: (propertyId: string, width: number) => latest.current.onResize(propertyId, width),
  }), []);
  const drag = props.reorder.row(props.property.id, () => true, !readOnly);
  const warning = useRollupTargetTypeTip(rollupWarnsOfTargetType(props.property, props.propertiesBySource));
  const unfinished = buttonPropertyUnfinished(props.property, props.propertiesBySource?.[props.property.dataSourceId] as readonly DbProperty[] | undefined);
  return <KeptPropertyHeader property={props.property} width={props.width} readOnly={readOnly} menuOff={menuOff} stickyLeft={props.stickyLeft} warning={warning}
    unfinished={unfinished}
    frozenEdge={props.frozenEdge} dragRef={drag.ref} dragging={drag["data-dragging"]} dropSide={drag["data-drop-side"]}
    dragSource={drag["data-native-drag-source"]} {...handlers} />;
}

/** The rollups among a table's columns whose heads warn of a rolled-up property's changed type, for the heads kept as drawn. */
export function rollupWarnedHeadsKey(properties: readonly GraphProperty[], propertiesBySource: TablePropertyHeaderProps["propertiesBySource"]) {
  return properties.filter((property) => rollupWarnsOfTargetType(property, propertiesBySource)).map((property) => property.id).join(",");
}

type KeptPropertyHeaderProps = Omit<TablePropertyHeaderProps, "reorder" | "propertiesBySource"> & {
  /** What its name's tip says of a rollup whose rolled-up property changed type; empty otherwise. */
  warning: string;
  /** A button column one of whose actions lacks what it needs: its head ends in "⚠". */
  unfinished: boolean;
  /** Its press opens no menu. */
  menuOff: boolean;
  dragRef: Ref<HTMLDivElement>;
  dragging?: string;
  dropSide?: string;
  dragSource?: string;
};

const KeptPropertyHeader = memo(function KeptPropertyHeader({
  property,
  width,
  readOnly,
  menuOff,
  onOpenMenu,
  onResize,
  stickyLeft,
  frozenEdge,
  dragRef,
  dragging,
  dropSide,
  dragSource,
  warning,
  unfinished,
}: KeptPropertyHeaderProps) {
  const { t } = useTranslation("tableView");
  const resizeWidth = useRef(width);
  const [previewWidth, setPreviewWidth] = useState<number | null>(null);
  const displayedWidth = previewWidth ?? width;
  const { description, handlers: tipHandlers, tip } = usePropertyDescriptionTip(property, "above", { warning });

  function beginResize(event: PointerEvent<HTMLDivElement>) {
    if (readOnly) return;
    event.preventDefault();
    const startX = event.clientX;
    const startWidth = width;
    // Its end border, dragged toward the reading direction's end, widens it.
    const sign = inlineSign(event.currentTarget);
    resizeWidth.current = width;
    const move = (next: globalThis.PointerEvent) => {
      resizeWidth.current = Math.max(tableColumnMinWidth(property.type), startWidth + (next.clientX - startX) * sign);
      setPreviewWidth(resizeWidth.current);
    };
    const finish = () => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", finish);
      setPreviewWidth(null);
      if (resizeWidth.current !== width) onResize(property.id, resizeWidth.current);
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", finish, { once: true });
  }

  // A chosen cell stays chosen through a column's move, in its place in the
  // column order, its Escape then choosing its row; the head's button took
  // the focus as the drag began. A press that drags nothing opens the head's
  // menu as before.
  function keepChosenCellThroughMove(event: PointerEvent<HTMLDivElement>) {
    const head = event.currentTarget, active = document.activeElement;
    const grid = head.closest<HTMLElement>('[role="grid"]');
    if (!grid || !(active instanceof HTMLElement) || !active.matches("[data-table-cell]") || !grid.contains(active)) return;
    // By its line's name: rows someone else brings in over it while the column is held move its place.
    const line = cellLineName(active), column = active.dataset.colIndex ?? "";
    const done = new AbortController();
    head.addEventListener("click", () => done.abort(), { capture: true, signal: done.signal });
    const moved = () => {
      done.abort();
      window.requestAnimationFrame(() => window.requestAnimationFrame(() => cellOnNamedLine(grid, line, column)?.focus({ preventScroll: true })));
    };
    // The browser's drag (a finger's) ends with "dragend", the pointer's with its own (dragReorderPointer).
    head.addEventListener("dragend", moved, { signal: done.signal });
    head.addEventListener(POINTER_REORDER_END, moved, { signal: done.signal });
  }

  return (
    <div
      ref={dragRef}
      data-dragging={dragging}
      data-native-drag-source={dragSource}
      onPointerDownCapture={readOnly ? undefined : keepChosenCellThroughMove}
      data-drag-over={dropSide ? "true" : undefined}
      data-drop-side={dropSide}
      className={styles.headCell}
      role="columnheader"
      style={{
        width: displayedWidth, minWidth: displayedWidth,
        ...(stickyLeft === undefined ? {} : { ...stickyPad, position: "sticky", insetInlineStart: stickyLeft, zIndex: 3, background: "var(--table-surface, var(--bg-app))" }),
      }}
      data-frozen={stickyLeft === undefined ? undefined : "true"}
      data-frozen-edge={frozenEdge ? "true" : undefined}
      data-property-id={property.id}
      {...tipHandlers}
    >
      <button
        type="button"
        className={styles.headCellBtn}
        disabled={menuOff}
        aria-label={t("propertyOptionsFor", { name: property.name })}
        aria-description={[warning, description].filter(Boolean).join(" ") || undefined}
        onClick={(event) => onOpenMenu(property, event.currentTarget)}
      >
        {/* Its type's icon stays under the pointer, the head only lit, drawn as large as a property
            list's (DatabaseTableChrome.module.css). */}
        <span className={styles.headGlyph} aria-hidden="true">
          <span className={styles.headGlyphIcon}><PropertyIcon property={property} size="regular" /></span>
        </span>
        <span className={styles.headName} {...ownWords("frame")}>{property.name}</span>
        {warning ? <RollupTargetTypeMark place="head" /> : null}
        {unfinished ? <ButtonPropertyHeadMark /> : null}
        {property.access?.restricted ? <PropertyAccessLock /> : null}
        {description && <span className={styles.headInfo} aria-hidden="true" data-property-described><HeadInfoMark /></span>}
      </button>
      {!readOnly && (
        <div
          className={styles.colResize}
          role="separator"
          aria-label={t("resizeColumnValue", { name: property.name, count: Math.round(displayedWidth), width: Math.round(displayedWidth) })}
          aria-orientation="vertical"
          tabIndex={0}
          onPointerDown={beginResize}
          onKeyDown={(event) => {
            const next = columnWidthAfterKey(event, width, tableColumnWidth({}, property.id, property.type));
            if (next === null) return;
            event.preventDefault();
            onResize(property.id, next);
          }}
        />
      )}
      {tip}
    </div>
  );
});

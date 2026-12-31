import { useRef, useState, type PointerEvent as ReactPointerEvent } from "react";
import { followPress } from "../../../../shared-web/src/followPress";
import { inlineSign } from "@/lib/readingDirection";
import styles from "./databaseSheet";
import { PropertyAccessKey } from "./PropertyAccessMarks";
import { usePropertyDescriptionTip } from "./PropertyDescriptionTip";
import { PropertyIcon } from "./PropertyIcon";
import { columnWidthAfterKey } from "./columnWidthKeys";
import { timelineTableColumnWidth } from "./timelineTableModel";
import type { TimelineTableColumn } from "./TimelineRows";
import { propertyGiving } from "@/lib/propertyAccess";
import { ownWords } from "@/lib/textDirection";

/** A table panel column's head, whose edge drags its width or takes its keys (columnWidthKeys). */
export function TimelineTableColumnHead({
  column,
  onResize,
  t,
}: {
  column: TimelineTableColumn;
  onResize?: (propertyId: string, width: number) => void;
  t(key: string, values?: Record<string, unknown>): string;
}) {
  const [preview, setPreview] = useState<number | null>(null);
  const dragged = useRef(column.width);
  const width = preview ?? column.width;
  function begin(event: ReactPointerEvent<HTMLSpanElement>) {
    if (!onResize) return;
    event.preventDefault();
    const startX = event.clientX, sign = inlineSign(event.currentTarget);
    dragged.current = column.width;
    const move = (next: PointerEvent) => {
      dragged.current = Math.max(60, Math.min(2000, column.width + (next.clientX - startX) * sign));
      setPreview(dragged.current);
    };
    followPress({
      moved: move,
      released: () => {
        setPreview(null);
        if (dragged.current !== column.width) onResize(column.property.id, dragged.current);
      },
      givenUp: () => setPreview(null),
    });
  }
  // Its name says who has what by it where a page rule goes by it, as a table's head does.
  const { name, type } = column.property;
  const { said, handlers, tip } = usePropertyDescriptionTip({ ...propertyGiving(column.property), name, type }, "above");
  return (
    <span className={`${styles.timelineTableCell} ${styles.timelineTableColumnHead}`} style={{ width, position: "relative" }}
      data-timeline-table-column={column.property.id} aria-description={said} {...handlers}>
      {/* Its property's icon before its name, as a table's head and the title's here. */}
      <span className={styles.headGlyphIcon} aria-hidden="true"><PropertyIcon property={column.property} size="regular" /></span>
      <span className={styles.timelineTableColumnName} {...ownWords()}>{column.property.name}</span>
      <PropertyAccessKey property={column.property} place="head" />
      {onResize && (
        <span className={styles.timelineTableColumnResize} role="separator" aria-orientation="vertical" tabIndex={0}
          aria-label={t("tableView:resizeColumnValue", { name: column.property.name, count: Math.round(width), width: Math.round(width) })}
          data-timeline-table-resize={column.property.id}
          onPointerDown={begin}
          onKeyDown={(event) => {
            const next = columnWidthAfterKey(event, column.width, timelineTableColumnWidth(column.property.type));
            if (next === null) return;
            event.preventDefault();
            onResize(column.property.id, next);
          }} />
      )}
      {tip}
    </span>
  );
}

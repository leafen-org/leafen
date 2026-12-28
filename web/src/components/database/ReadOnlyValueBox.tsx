"use client";

import { useContext, useRef, useState, type MouseEvent, type ReactNode, type RefObject } from "react";
import type { Page } from "@/lib/types";
import { CellMenuPortal } from "./PropertyCellMenu";
import { CellReadOnlyContext } from "./cellReadOnly";
import { CellCommentsContext, type CellComments } from "./cellCommentsContext";
import { RichTextCellShown } from "./RichTextCellShown";
import { rowCellSpans } from "./richTextCellModel";
import { openShownCellMark } from "./shownCellMarks";
import styles from "./databaseSheet";

type BoxProperty = { id: string; name: string; type?: string; config?: unknown };

/**
 * A text value that only shows here opens its box at a press (shownValueBoxes),
 * as one being written does, its words in it and no key writing in it; a
 * press on the words a thread was left on there opens that thread, the box
 * staying, and Escape closes the thread first, then the box. A table cell, a
 * list, board and gallery value and a row page value do so. A press on a link
 * in the words is the link's.
 */
export function opensReadOnlyBox(property: { type?: string }, event: MouseEvent<HTMLElement>) {
  return property.type === "rich_text" && event.button === 0 && !event.shiftKey && !event.metaKey && !event.ctrlKey && !event.altKey
    && !(event.target instanceof Element && event.target.closest("a"));
}

/**
 * Whether a text value that only shows here has a box to open: always on a
 * row a lock keeps (rowValuesLocked), where the box is how its words are
 * read; for one who only reads it, while a thread open on some of its words
 * marks them, the box being where they reach those threads. Without one,
 * their press does what it does on any value they only see: a card's or a
 * list row's opens the row, a table's chooses its cell, a row page's nothing.
 */
export function shownValueBoxes(locked: boolean, page: Page, propertyId: string, comments: CellComments | null) {
  if (locked) return true;
  const ids = rowCellSpans(page, propertyId, page.properties?.[propertyId])?.flatMap((span) => span.commentId?.split(" ") ?? []) ?? [];
  return ids.length > 0 && Boolean(comments?.wordsOpen(ids.filter(Boolean)));
}

/**
 * The box a shown value's press opens (opensReadOnlyBox), over the value
 * holding `trigger`. Drawn over the page, its presses reach that value through
 * React too: what holds it leaves alone a press that isn't on its own room.
 */
export function ReadOnlyValueBox({ triggerRef, page, property, onClose }: {
  triggerRef: RefObject<HTMLElement | null>;
  page: Page;
  property: BoxProperty;
  onClose(): void;
}) {
  const comments = useContext(CellCommentsContext);
  const value = page.properties?.[property.id];
  return (
    // Closed by Escape, the value it opened over keeps the focus: a table's cell stays chosen.
    <CellMenuPortal triggerRef={triggerRef} cover focusFirst={false} containFocus={false} onClose={onClose}
      ariaLabel={property.name} className={styles.slotTypedMenu} width={240}>
      <div data-read-only-value-box={property.id}
        onClick={(event: MouseEvent<HTMLElement>) => { openShownCellMark(event, comments, page.id, property); }}>
        <CellReadOnlyContext.Provider value>
          <RichTextCellShown spans={rowCellSpans(page, property.id, value)} value={value} ariaLabel={property.name}
            className={`${styles.cellInput} ${styles.richCellInput}`} shiftBreaks onWake={ignore} />
        </CellReadOnlyContext.Provider>
      </div>
    </CellMenuPortal>
  );
}

const ignore = () => undefined;

/**
 * One shown value's box at a time for a row's values: `press` opens it at a
 * press on a value that has one (`boxes`, shownValueBoxes; opensReadOnlyBox)
 * and says whether it did, `box` draws it with the row as it is now. A press
 * in the box itself, which reaches the value through React, is the box's.
 */
export function useReadOnlyValueBox() {
  const [shown, setShown] = useState<{ trigger: RefObject<HTMLElement | null>; property: BoxProperty } | null>(null);
  return {
    press(event: MouseEvent<HTMLElement>, property: BoxProperty, boxes: boolean) {
      const value = event.currentTarget;
      if (!boxes || !value.contains(event.target as Node) || !opensReadOnlyBox(property, event)) return false;
      setShown({ trigger: { current: value }, property });
      return true;
    },
    box(page: Page) {
      return shown ? <ReadOnlyValueBox triggerRef={shown.trigger} page={page} property={shown.property} onClose={() => setShown(null)} /> : null;
    },
  };
}

/** The box over a card's or a list row's value pressed at `at` (the value's box), as its own value's editor stands (CardValueEditorHost). */
export function ReadOnlyValueBoxAt({ at, page, property, onClose }: {
  at: { left: number; top: number; width: number; height: number };
  page: Page;
  property: BoxProperty;
  onClose(): void;
}) {
  const triggerRef = useRef<HTMLSpanElement>(null);
  // 1px over the value, as a value's own editor there (SelectedRowsPropertyEditor).
  return (
    <span className={styles.selectionPointHost} style={{ left: at.left, top: at.top - 1, width: at.width, height: at.height }} data-cell-picker-host>
      <span ref={triggerRef} />
      <ReadOnlyValueBox triggerRef={triggerRef} page={page} property={property} onClose={onClose} />
    </span>
  );
}

/** A page's value that only shows; `boxed`, its text pressed opens its box to read where it has one (a row page's list of values). */
export function ShownValueLine({ boxed, page, property, className, children }: {
  boxed: boolean;
  page: Page;
  property: BoxProperty;
  className: string;
  children: ReactNode;
}) {
  const valueBox = useReadOnlyValueBox();
  const comments = useContext(CellCommentsContext);
  return (
    <span className={className} data-row-property-typed-value onClick={boxed ? (event) => {
      valueBox.press(event, property, shownValueBoxes(Boolean(page.isLocked), page, property.id, comments));
    } : undefined}>
      {children}
      {boxed ? valueBox.box(page) : null}
    </span>
  );
}

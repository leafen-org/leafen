"use client";

import { type KeyboardEvent, type RefObject, useMemo, useRef } from "react";
import { useTranslation } from "react-i18next";
import type { GraphProperty } from "@/contentGraph";
import { fieldEnter, fieldEscape } from "@/lib/fieldKeyBoundary";
import type { DbProperty, Page } from "@/lib/types";
import { PropertyCell } from "./PropertyCell";
import { CellMenuPortal } from "./PropertyCellMenu";
import type { PropertyCellEnvironment } from "./propertyCellTypes";
import styles from "./databaseSheet";

/** The value types a card's or a list row's box writes with a table cell's own editor. */
export const CARD_TEXT_EDITOR_TYPES: ReadonlySet<string> = new Set(["title", "rich_text"]);

/**
 * A card's or a list row's text value written in its box over the value: the
 * table cell's own editor, so its formatting, links and mentions stay as they
 * are typed and the words a thread was left on stay marked, a press on them
 * there opening that thread under them, the box staying — as Notion's list,
 * board and gallery (seen 2026-12-06 in Chrome at 1440, dpr 2: the first press
 * on the value opens its box alone, its marked words in it; a press on them
 * there opens the thread; Escape closes the thread first, then the box). A
 * plain field there showed the value's words alone and wrote them back so,
 * dropping all of that. Enter or Escape ends it, as the field did.
 */
export function CardTextValueEditor({ buttonRef, environment, page, property, onClose }: {
  buttonRef: RefObject<HTMLButtonElement | null>;
  environment: PropertyCellEnvironment;
  page: Page;
  property: GraphProperty;
  onClose(): void;
}) {
  const { t } = useTranslation("propertyCell");
  const boxRef = useRef<HTMLDivElement>(null);
  const prop = useMemo(() => ({
    id: property.id, databaseId: property.dataSourceId, name: property.name, type: property.type, config: property.config, position: 0,
  }) as DbProperty, [property]);
  // Its editor's Enter or Escape lets the caret go (richTextCellEngine): the box goes with it; a mention picked by Enter keeps it.
  const ended = (event: KeyboardEvent<HTMLDivElement>) => {
    if (!fieldEnter(event) && !fieldEscape(event)) return;
    if (!boxRef.current?.contains(document.activeElement)) onClose();
  };
  return (
    <CellMenuPortal triggerRef={buttonRef} cover restoreFocus={false} onClose={onClose} ariaLabel={t("edit", { name: property.name })}
      className={styles.slotTypedMenu} width={240} popoverRef={boxRef} onKeyDown={ended}
      // The thread its marked words open takes the caret where it is pressed.
      containFocus={false}>
      <PropertyCell {...environment} row={page} prop={prop} autoFocus />
    </CellMenuPortal>
  );
}

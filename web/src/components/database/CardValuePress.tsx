"use client";

import { useContext, useEffect, useMemo, useRef, useState, type MouseEvent, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { DbProperty, Page } from "@/lib/types";
import { copyText } from "@/lib/copyText";
import { useOptionalProductToast } from "@/lib/productToast";
import { placeAtPoint, popoverBackdropStyle, popoverPlacementStyle, usePopoverPlacement, type PopoverRect } from "@/lib/popoverPlacement";
import { graphPropertyOf, typed } from "./CardPropertySlots";
import { FormulaEditorDialog } from "./FormulaEditorDialog";
import { PersonValueLookArea } from "./PersonBadge";
import { DatabaseButtonCell } from "./PropertyComputedCells";
import { PropertyTypeConfig } from "./PropertyTypeConfig";
import { SelectedRowsPropertyEditor, selectionEditableProperties } from "./TableSelectionProperties";
import { useDatabaseStructureLocked } from "./databaseStructureLock";
import type { PropertyCellEnvironment } from "./propertyCellTypes";
import styles from "./databaseSheet";
import menuStyles from "./TablePropertyMenu.module.css";
import { fieldEnter, fieldEscape } from "@/lib/fieldKeyBoundary";
import { cardLine, useChooseCard } from "./cardSelection";
import { databasePagesIn } from "@/lib/dataSourcePage";
import { Backdrop } from "@/lib/overlayLayer";
import { opensReadOnlyBox, ReadOnlyValueBoxAt, shownValueBoxes } from "./ReadOnlyValueBox";
import { CellCommentsContext } from "./cellCommentsContext";
import { DatabaseOwnValueContext } from "./databaseNewRowControl";
import { rowValuesReadOnly } from "./rowValuesLocked";
import { inlineSign, inlineStartX } from "@/lib/readingDirection";

/*
 * A card's or a list row's value, pressed, does there what its cell does,
 * gallery and list: a value one picks or types opens its picker or field over
 * it, a checkbox checks or clears at once, a formula opens its editor, a
 * rollup its small form ("관계형", "속성", "계산") and an ID is copied ("속성 복사 완료");
 * a button shows as its button, which runs it. The rest — a time or person
 * Leafen fills in — opens the row as the card does, as does the room beside a
 * card's value; a link in a value opens the link. Where the values can't
 * change, a press opens the row.
 */

type Box = { left: number; top: number; width: number; height: number };
type Press = "editor" | "checkbox" | "formula" | "rollup" | "copy";

// A card's value is pressed 5px around it, its line's other room opening the
// card; a checkbox's line and a file's are pressed whole, 1px in from its
// ends.
const CARD_VALUE_RING = 5;
const WHOLE_LINE = new Set(["checkbox", "files"]);

function pressOf(property: DbProperty, structureEditable: boolean): Press | null {
  if (property.type === "checkbox") return "checkbox";
  if (property.type === "unique_id") return "copy";
  if (property.type === "formula" || property.type === "rollup") return structureEditable ? property.type : null;
  if (property.type === "title") return null;
  return selectionEditableProperties([graphPropertyOf(property)]).length ? "editor" : null;
}

/** Where a value's box starts, which its window's corner stands on. */
const startOf = (box: Box) => inlineStartX({ left: box.left, right: box.left + box.width });

function rectBox(rect: DOMRect | Box): Box {
  return { left: rect.left, top: rect.top, width: rect.width, height: rect.height };
}

// What a value shows takes the room its words, pictures and chips take, not
// the boxes around them, which may run the line's width.
const DRAWN = new Set(["svg", "img", "input", "canvas", "video"]);

function drawnExtent(element: HTMLElement): { left: number; right: number } | null {
  let left = Infinity, right = -Infinity;
  const take = (rect: DOMRect) => {
    if (!rect.width) return;
    left = Math.min(left, rect.left);
    right = Math.max(right, rect.right);
  };
  const walk = (node: Node) => {
    for (const child of node.childNodes) {
      if (child.nodeType === Node.TEXT_NODE) {
        if (!child.textContent?.trim()) continue;
        const range = document.createRange();
        range.selectNodeContents(child);
        take(range.getBoundingClientRect());
      } else if (child instanceof Element) {
        const style = getComputedStyle(child);
        if (style.display === "none") continue;
        if (DRAWN.has(child.localName) || style.backgroundColor !== "rgba(0, 0, 0, 0)" && style.backgroundColor !== "transparent") {
          take(child.getBoundingClientRect());
        } else walk(child);
      }
    }
  };
  walk(element);
  return left < right ? { left, right } : null;
}

/** Where the press landed, or null where it opens the row. */
function pressedBox(element: HTMLElement, line: boolean, whole: boolean, event: MouseEvent<HTMLElement>): Box | null {
  const own = element.getBoundingClientRect();
  if (!line) return rectBox(own);
  if (whole) return { left: own.left + 1, top: own.top, width: own.width - 2, height: own.height };
  const drawn = drawnExtent(element);
  if (!drawn) return null;
  const box = { left: drawn.left - CARD_VALUE_RING, top: own.top, width: drawn.right - drawn.left + CARD_VALUE_RING * 2, height: own.height };
  return event.clientX >= box.left && event.clientX <= box.left + box.width ? box : null;
}

export function CardValuePress({ property, page, environment, readOnly = false, shown = false, line = false, className, children, ...marks }: {
  property: DbProperty;
  page: Page;
  /** Edits it in place; without it, a press opens the row as the card's other room does. */
  environment?: PropertyCellEnvironment;
  /** Its view takes no edits of values: they only show, but on an item shared with the reader to edit on its own (rowValuesReadOnly). */
  readOnly?: boolean;
  /** Its values only show: a text value's press opens its box to read where it has one (shownValueBoxes), else the row. */
  shown?: boolean;
  /** A card's line, pressed around its value; a list's value is pressed whole. */
  line?: boolean;
  className: string;
  children: ReactNode;
  "data-card-full-line"?: string;
}) {
  const { t } = useTranslation("propertyCell");
  const toast = useOptionalProductToast();
  const structureLocked = useDatabaseStructureLocked();
  const comments = useContext(CellCommentsContext);
  const [open, setOpen] = useState<{ press: "editor" | "formula" | "rollup" | "read"; box: Box } | null>(null);
  // A row whose values are locked for the reader (rowValuesLocked, its page's isLocked) only shows them, as its table cells do;
  // so does one in a view they only read, but for an item shared with them to edit on its own.
  const viewOnly = rowValuesReadOnly(readOnly, page, property.type);
  const valuesShown = shown || viewOnly || Boolean(page.isLocked);
  // A value its page draws its own way ("내 작업"'s source) is no value of the row's: it opens no box, a press on it being its own
  // and one beside it the card's or row's (DatabaseOwnValueContext).
  const own = useContext(DatabaseOwnValueContext)?.(page.id, property.id) != null;
  const editing = viewOnly || own ? undefined : environment;
  const press = editing && !page.isLocked ? pressOf(property, !structureLocked && !editing.operations.addOptionsOnly) : null;
  // A button shows as its ringed button on a card or a row.
  const button = property.type === "button" && editing;

  function onClick(event: MouseEvent<HTMLElement>) {
    const element = event.currentTarget;
    // A button's press is its own.
    if (button && (event.target as Element).closest("button")) {
      event.stopPropagation();
      return;
    }
    // Its picker, drawn over the page, sends its presses here through React.
    if (own || !element.contains(event.target as Node)) return;
    if (!press && valuesShown && opensReadOnlyBox(property, event) && shownValueBoxes(Boolean(page.isLocked), page, property.id, comments)) {
      const box = pressedBox(element, line, false, event);
      if (!box) return;
      event.stopPropagation();
      setOpen({ press: "read", box });
      return;
    }
    if (!press || !editing) return;
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    const box = pressedBox(element, line, WHOLE_LINE.has(property.type), event);
    if (!box) return;
    event.stopPropagation();
    if (press === "checkbox") {
      void editing.operations.setValue(page.id, property, !page.properties?.[property.id], editing.context);
    } else if (press === "copy") {
      void copyText(element.innerText.trim()).then((copied) => { if (copied) toast?.notify(t("valueCopied")); });
    } else setOpen({ press, box });
  }

  const ownRef = useRef<HTMLSpanElement>(null);
  const keyClosing = useValueBoxKeyClosing(open !== null && open.press === "editor");
  const choose = useChooseCard();
  const close = () => {
    setOpen(null);
    // Closed by Enter or Escape, its value's picker or box leaves its row or card chosen, the keys going on from it:
    // ↑ ↓ to the next, Enter opening it, Escape letting it go (cardSelection.tsx).
    const line = keyClosing.current ? cardLine(ownRef.current) : undefined;
    if (line) choose?.(line);
  };
  return (
    <span {...marks} ref={ownRef} className={className} data-card-value-press={press ? property.id : undefined}
      data-card-button={button ? "" : undefined} data-value-type={property.type}
      role={press && !line ? "button" : undefined} tabIndex={press && !line ? -1 : undefined} onClick={onClick}>
      {button ? <DatabaseButtonCell row={page} prop={property} {...editing} />
        // People show as a card's or, in a list's row, as faces alone.
        : <PersonValueLookArea look={line ? "card" : "faces"}>{children}</PersonValueLookArea>}
      {open?.press === "read" && typeof document !== "undefined" ? createPortal(
        <ReadOnlyValueBoxAt at={open.box} page={page} property={property} onClose={close} />, document.body) : null}
      {open && open.press !== "read" && editing && typeof document !== "undefined" ? createPortal(
        open.press === "editor" ? (
          // Its picker or field over the value, 1px left of it and 1px over it.
          <SelectedRowsPropertyEditor own at={{ x: open.box.left, y: open.box.top - 1 }}
            size={{ width: open.box.width, height: open.box.height }} environment={editing} page={page}
            property={graphPropertyOf(property)} onValue={typed(page, editing)} onClose={close} />
        ) : open.press === "formula" ? (
          <CardFormulaEditor property={property} page={page} environment={editing} box={open.box} onClose={close} />
        ) : <CardRollupForm property={property} environment={editing} box={open.box} onClose={close} />,
        document.body) : null}
    </span>
  );
}

/**
 * Whether the last key while a value's picker or box is open is the Enter or
 * Escape that closes it, not a press: a list, gallery and board leave
 * the row or card chosen once Enter or Escape closes a text box, a number's
 * box or a choice's picker opened from its value, ↓ then choosing the next.
 * A Chrome tab worked through the extension, its window not the one in
 * front, chose nothing and ↓ chose that row: the same page in Edge in front
 * chose it, so the window in front decides there. Heard before the picker's
 * or box's own keys (the window's capture), a press letting it go.
 */
function useValueBoxKeyClosing(active: boolean) {
  const closing = useRef(false);
  useEffect(() => {
    closing.current = false;
    if (!active) return;
    const key = (event: KeyboardEvent) => { closing.current = fieldEnter(event) || fieldEscape(event); };
    const press = () => { closing.current = false; };
    window.addEventListener("keydown", key, true);
    window.addEventListener("pointerdown", press, true);
    return () => {
      window.removeEventListener("keydown", key, true);
      window.removeEventListener("pointerdown", press, true);
    };
  }, [active]);
  return closing;
}

// The formula's editor hangs from the value's foot, as from its cell.
function CardFormulaEditor({ property, page, environment, box, onClose }: {
  property: DbProperty; page: Page; environment: PropertyCellEnvironment; box: Box; onClose(): void;
}) {
  const { snapshot, operations, context } = environment;
  const anchor = useMemo<PopoverRect>(() => ({ top: box.top + box.height - 1, bottom: box.top + box.height - 1,
    left: startOf(box) - inlineSign(), right: startOf(box) - inlineSign() }), [box]);
  return (
    <FormulaEditorDialog prop={property} props={snapshot.propertiesByDataSourceId[property.databaseId] ?? []}
      pagesById={snapshot.pagesById[page.id] ? snapshot.pagesById : { ...snapshot.pagesById, [page.id]: page }}
      propsByDb={snapshot.propertiesByDataSourceId} bounds={snapshot.formulaBounds} rowId={page.id} anchor={anchor}
      onSave={(formula, result) => void operations.updateProperty(property.id, { config: { ...property.config, formula, ...result } }, context)}
      onClose={onClose} />
  );
}

// A rollup's small form, its corner on the value's and 2px over it.
function CardRollupForm({ property, environment, box, onClose }: {
  property: DbProperty; environment: PropertyCellEnvironment; box: Box; onClose(): void;
}) {
  const { t } = useTranslation("tableView");
  const menuRef = useRef<HTMLDivElement>(null);
  const { snapshot, operations, context } = environment;
  const place = usePopoverPlacement(menuRef, (size, viewport) => placeAtPoint({ x: startOf(box), y: box.top - 2 }, size, viewport),
    [box.left, box.top], undefined, { kind: "picker", restoreFocus: false, onEscape: onClose });
  const databases = useMemo(() => [...databasePagesIn(snapshot.pagesById)], [snapshot.pagesById]);
  // It takes the keys at once, ringing none of its choices, as from a cell; Escape closes it.
  const placed = Boolean(place);
  useEffect(() => {
    if (!placed) return;
    const frame = window.requestAnimationFrame(() => menuRef.current?.focus({ preventScroll: true }));
    return () => window.cancelAnimationFrame(frame);
  }, [placed]);
  return (
    <>
      <Backdrop under="menu" className={styles.propertyMenuBackdrop} style={popoverBackdropStyle(place)} onClick={onClose} />
      <div ref={menuRef} className={menuStyles.menu} role="dialog" tabIndex={-1} aria-label={t("editProperty")} data-card-rollup-form={property.id}
        style={popoverPlacementStyle(place)} onKeyDown={(event) => {
          if (!fieldEscape(event)) return;
          event.preventDefault();
          event.stopPropagation();
          onClose();
        }}>
        <PropertyTypeConfig cellForm prop={property} onClose={onClose}
          snapshot={{ databases, formulaBounds: snapshot.formulaBounds, propertiesByDatabase: snapshot.propertiesByDataSourceId,
            snapshotIdentity: context.sessionIdentity, pagesById: snapshot.pagesById }}
          context={{ contextIdentity: context.sessionIdentity, ops: {
            loadDatabase: () => {},
            setRelationDatabase: () => {},
            setRelationTwoWay: () => {},
            updateProperty: (_operation, propertyId, patch) => void operations.updateProperty(propertyId, patch, context),
          } }} />
      </div>
    </>
  );
}

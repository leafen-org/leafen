"use client";

import { useContext, useRef, useState, use, type MouseEvent, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { DbProperty, Page } from "@/lib/types";
import { copyText } from "@/lib/copyText";
import { useOptionalProductToast } from "@/lib/productToast";
import { CardValueEditorContext, type CardValueBox } from "./cardValueEditing";
import { graphPropertyOf } from "./CardPropertySlots";
import { PersonValueLookArea } from "./PersonBadge";
import { DatabaseButtonCell } from "./PropertyComputedCells";
import { selectionEditableProperties } from "./TableSelectionProperties";
import { useDatabaseStructureLocked } from "./databaseStructureLock";
import type { PropertyCellEnvironment } from "./propertyCellTypes";
import { cardLine, useChooseCard } from "./cardSelection";
import { CellReadOnlyContext } from "./cellReadOnly";
import { opensReadOnlyBox, ReadOnlyValueBoxAt, shownValueBoxes } from "./ReadOnlyValueBox";
import { CellCommentsContext } from "./cellCommentsContext";
import { DatabaseOwnValueContext } from "./databaseNewRowControl";
import { rowValuesReadOnly } from "./rowValuesLocked";
import { rowValueWritten } from "@/lib/propertyAccess";
import { ReadButtonCells } from "./readButtonCells";

/*
 * A card's or a list row's value, pressed, does there what its cell does,
 * gallery and list: a value one picks or types opens its picker or field over
 * it, a checkbox checks or clears at once, a formula opens its editor, a
 * rollup its small form ("관계형", "속성", "계산") and an ID is copied ("속성 복사 완료");
 * a button shows as its button, which runs it. The rest — a time or person
 * Leafen fills in — opens the row as the card does, as does the room beside a
 * card's value; a link in a value opens the link. Where the values can't
 * change, a press opens the row, but on a related page that page
 * (cellReadOnly.ts).
 */

type Box = CardValueBox;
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
  // The day a page is verified until opens the row, as what Leafen fills in does; its cell and the chosen rows' menu set it.
  if (property.type === "title" || property.type === "verification") return null;
  return selectionEditableProperties([graphPropertyOf(property)]).length ? "editor" : null;
}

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
  // Its box to read; its editor stands over the view, which may lose the row to what is picked in it (CardValueEditorHost).
  const [read, setRead] = useState<Box | null>(null);
  const openEditor = useContext(CardValueEditorContext);
  // A row whose values are locked for the reader (rowValuesLocked, its page's isLocked) only shows them, as its table cells do;
  // so does one in a view they only read, but for an item shared with them to edit on its own; and so does a value the
  // property's rules let them read alone (rowValueWritten).
  const viewOnly = rowValuesReadOnly(readOnly, page, property.type) || !rowValueWritten(page, property.id);
  const valuesShown = shown || viewOnly || Boolean(page.isLocked);
  // A value its page draws its own way ("내 작업"'s source) is no value of the row's: it opens no box, a press on it being its own
  // and one beside it the card's or row's (DatabaseOwnValueContext).
  const own = useContext(DatabaseOwnValueContext)?.(page.id, property.id) != null;
  const editing = viewOnly || own ? undefined : environment;
  const press = editing && !page.isLocked ? pressOf(property, !structureLocked && !editing.operations.addOptionsOnly) : null;
  // A button shows as its ringed button on a card or a row, faded where it is only read.
  // What runs it there is read by a button alone: it changes with every row (readButtonCells.ts).
  const button = property.type === "button" && !own && rowValueWritten(page, property.id) && (environment ?? use(ReadButtonCells));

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
      setRead(box);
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
    } else openEditor?.({ press, box, property, page, environment: editing, closed: (byKey) => { if (byKey) chooseOwn(); } });
  }

  const ownRef = useRef<HTMLSpanElement>(null);
  const choose = useChooseCard();
  // Closed by Enter or Escape, its value's picker or box leaves its row or card chosen, the keys going on from it:
  // ↑ ↓ to the next, Enter opening it, Escape letting it go (cardSelection.tsx).
  const chooseOwn = () => {
    const line = cardLine(ownRef.current);
    if (line) choose?.(line);
  };
  return (
    <span {...marks} ref={ownRef} className={className} data-card-value-press={press ? property.id : undefined}
      data-card-button={button ? "" : undefined} data-value-type={property.type}
      role={press && !line ? "button" : undefined} tabIndex={press && !line ? -1 : undefined} onClick={onClick}>
      {button ? <CellReadOnlyContext.Provider value={viewOnly}><DatabaseButtonCell row={page} prop={property} {...button} /></CellReadOnlyContext.Provider>
        // People show as a card's or, in a list's row, as faces alone.
        : <CellReadOnlyContext.Provider value={valuesShown && !own}>
          <PersonValueLookArea look={line ? "card" : "faces"}>{children}</PersonValueLookArea></CellReadOnlyContext.Provider>}
      {read && typeof document !== "undefined" ? createPortal(
        <ReadOnlyValueBoxAt at={read} page={page} property={property} onClose={() => setRead(null)} />, document.body) : null}
    </span>
  );
}

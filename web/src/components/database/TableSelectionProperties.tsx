"use client";

import { type RefObject, useContext, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useOptionalProductToast } from "@/lib/productToast";
import type { GraphProperty, GraphRow } from "@/contentGraph";
import type { TitleValue } from "@/lib/titleMerge";
import type { DbProperty, Page, TextSpan } from "@/lib/types";
import { PropertyCell } from "./PropertyCell";
import { CARD_TEXT_EDITOR_TYPES, CardTextValueEditor } from "./CardTextValueEditor";
import { CellMenuPortal, CellPickerHostContext, type CellPickerHost } from "./PropertyCellMenu";
import { DatabasePagelessRowsContext } from "./databasePagelessRows";
import type { PropertyCellEnvironment } from "./propertyCellTypes";
import { PropertyIcon } from "./PropertyIcon";
import { graphFilePropertyValue } from "./files";
import { changeNumberDraft, openNumberDraft, putInField } from "./numberDraft";
import { numberInputText, parseNumberInput } from "./numberFormat";
import { propertiesWrittenOn } from "@/lib/propertyAccess";
import styles from "./databaseSheet";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { ownWords } from "@/lib/textDirection";
import { SelectionBarRoomContext } from "./selectionBarRoom";

// The selection bar has a button for each of the first shown properties
// it can set, opening that property's picker over the button for every
// selected row. The picker shows the top selected row's value. A value typed
// in is typed in a small field there; a checkbox's button checks them all, or
// clears them all when all are checked. The bar holds buttons for six places,
// a place property's taking two; how many show is selectionBarLayout's.
const PLACES = 6;
const PICKED = new Set(["select", "multi_select", "status", "person", "relation", "date", "place", "files", "verification"]);
const TYPED = new Set(["title", "rich_text", "number", "url", "email", "phone"]);
// A text property has its button among the rest, in the view's column
// order; the title has none, "⋯ › 속성 편집" still listing it.
const BAR_LEFT_OUT = new Set(["title"]);

// A lone property has no button: the bar has them only for two or more.
export function selectionBarProperties(properties: readonly GraphProperty[]) {
  let taken = 0;
  const offered = properties.filter((property) => !BAR_LEFT_OUT.has(property.type) && (property.type === "checkbox" || PICKED.has(property.type) || TYPED.has(property.type)));
  return offered.length < 2 ? [] : offered
    .filter((property) => {
      if (taken >= PLACES) return false;
      taken += property.type === "place" ? 2 : 1;
      return true;
    });
}

/**
 * The bar's buttons in a view: for the values the reader writes on every row
 * chosen (propertiesWrittenOn), and in a source without pages for those it
 * says, its own properties none (databasePagelessRows.ts).
 */
export function useSelectionBarProperties(properties: readonly GraphProperty[], rows: readonly GraphRow[]) {
  const pageless = useContext(DatabasePagelessRowsContext);
  if (!pageless) return selectionBarProperties(propertiesWrittenOn(properties, rows));
  const writable = (rows.length ? rows : [{ id: "" }]).map(({ id }) => pageless.writable(id));
  return selectionBarProperties(properties.filter(({ id }) => writable.every((ids) => ids.has(id))));
}

// How the buttons show goes by the room the bar has before the view's tools
// it floats beside (selectionBarRoom.ts): as many buttons from the first as
// fit with their names, if that is two or more — the rest left out — or
// else icons alone, 34px and a line each, as many as fit. A name is cut
// with "…" past 250px.
const ICON_WIDTH = 35;

export function selectionBarLayout(widths: readonly number[], room: number | null): { iconsAlone: boolean; shown: number } {
  if (room === null) return { iconsAlone: false, shown: widths.length };
  let used = 0, named = 0;
  for (const width of widths) {
    if (used + width > room) break;
    used += width;
    named += 1;
  }
  if (named === widths.length || named >= 2) return { iconsAlone: false, shown: named };
  return { iconsAlone: true, shown: Math.min(widths.length, Math.max(0, Math.floor(room / ICON_WIDTH))) };
}

/** `typed`: written as it is typed, saved once the typing ends (lib/typedWrites.ts). */
export type SelectionValue = (property: GraphProperty, value: unknown, spans?: TextSpan[], typed?: boolean, typedOn?: TitleValue | null) => void;

export function TableSelectionProperties({
  environment,
  page,
  properties,
  rows,
  onValue,
}: {
  environment?: PropertyCellEnvironment;
  /** The first selected row, as its cells read it: the row the pickers show; none in a bar drawn ahead (TableSelectionToolbar). */
  page?: Page;
  properties: readonly GraphProperty[];
  rows: readonly GraphRow[];
  onValue: SelectionValue;
}) {
  const [active, setActive] = useState<string | null>(null);
  // The buttons are measured with their names, then laid out by those widths,
  // each with its 1px line, in the bar's room.
  const named = properties.map((property) => `${property.id}\u0000${property.type}\u0000${property.name}`).join("\u0001");
  const [measured, setMeasured] = useState<{ named: string; widths: number[] } | null>(null);
  const room = useContext(SelectionBarRoomContext);
  const listRef = useRef<HTMLSpanElement>(null);
  const measuring = measured?.named !== named;
  const layout = measured && !measuring ? selectionBarLayout(measured.widths, room) : null;
  useLayoutEffect(() => {
    if (!measuring || !listRef.current) return;
    const widths = [...listRef.current.querySelectorAll<HTMLElement>("[data-selection-property]")]
      .map((button) => button.getBoundingClientRect().width + 1);
    setMeasured({ named, widths });
  }, [measuring, named]);
  return (
    <span ref={listRef} className={styles.selectionProperties}>
      {properties.map((property, index) => (
        <SelectionPropertyButton key={property.id} active={active === property.id} environment={environment}
          page={page} property={property}
          iconAlone={!measuring && Boolean(layout?.iconsAlone)} left={!measuring && index >= (layout?.shown ?? properties.length)}
          onToggle={() => {
            if (property.type === "checkbox") {
              onValue(property, !rows.every((row) => Boolean(row.values[property.id]?.value)));
              return;
            }
            setActive((current) => current === property.id ? null : property.id);
          }}
          onClosed={() => setActive((current) => current === property.id ? null : current)}
          onValue={onValue} />
      ))}
    </span>
  );
}

function SelectionPropertyButton({
  active,
  environment,
  iconAlone,
  left,
  page,
  property,
  onClosed,
  onToggle,
  onValue,
}: {
  active: boolean;
  environment?: PropertyCellEnvironment;
  /** Its icon alone, the name its label. */
  iconAlone: boolean;
  /** Left out of the bar, unseen. */
  left: boolean;
  page?: Page;
  property: GraphProperty;
  onClosed(): void;
  onToggle(): void;
  onValue: SelectionValue;
}) {
  const buttonRef = useRef<HTMLButtonElement>(null);
  const openPickers = useRef(0);
  const closed = useRef(onClosed);
  closed.current = onClosed;
  const host = useMemo<CellPickerHost>(() => ({
    buttonRef,
    opened() {
      openPickers.current += 1;
      return () => {
        openPickers.current -= 1;
        // A picker may give way to one of its own (an option's editor); the
        // editing ends once none is open.
        window.requestAnimationFrame(() => { if (openPickers.current === 0) closed.current(); });
      };
    },
  }), []);
  // A picker that did not open leaves the button as it was.
  useLayoutEffect(() => {
    if (!active) return;
    let frame = window.requestAnimationFrame(() => {
      frame = window.requestAnimationFrame(() => { if (openPickers.current === 0) closed.current(); });
    });
    return () => window.cancelAnimationFrame(frame);
  }, [active]);
  return (
    <span className={styles.selectionProperty} data-cell-picker-host data-selection-property={property.id} hidden={left}>
      <button ref={buttonRef} type="button" className={styles.selectionPropertyButton}
        aria-haspopup={property.type === "checkbox" ? undefined : "dialog"}
        aria-expanded={property.type === "checkbox" ? undefined : active}
        aria-label={iconAlone ? property.name : undefined} title={iconAlone ? property.name : undefined}
        onClick={onToggle}>
        <PropertyIcon property={property} />
        {!iconAlone && <span {...ownWords()}>{property.name}</span>}
      </button>
      {active && page && <SelectionEditor host={host} buttonRef={buttonRef} environment={environment} page={page} property={property}
        onValue={onValue} onClosed={onClosed} />}
    </span>
  );
}

function SelectionEditor({ host, buttonRef, environment, page, property, onValue, onClosed, own = false }: {
  host: CellPickerHost; buttonRef: RefObject<HTMLButtonElement | null>; environment?: PropertyCellEnvironment;
  page: Page; property: GraphProperty; onValue: SelectionValue; onClosed(): void; own?: boolean;
}) {
  const picked = PICKED.has(property.type);
  return (
    <CellPickerHostContext.Provider value={host}>
      {picked && environment
        ? <PickedEditor environment={environment} page={page} property={property} onValue={onValue} own={own} />
        // One row's own text keeps its formatting and its threads' marks (CardTextValueEditor).
        : own && environment && CARD_TEXT_EDITOR_TYPES.has(property.type)
          ? <CardTextValueEditor buttonRef={buttonRef} environment={environment} page={page} property={property} onClose={onClosed} />
        : !picked && <TypedEditor buttonRef={buttonRef} page={page} property={property} onValue={onValue} onClose={onClosed} plain={own} />}
    </CellPickerHostContext.Provider>
  );
}

/** The properties the selected rows' "⋯ › 속성 편집" lists: every one a value can be set for, the title too. */
export function selectionEditableProperties(properties: readonly GraphProperty[]) {
  return properties.filter((property) => property.type === "title" || property.type === "checkbox"
    || PICKED.has(property.type) || TYPED.has(property.type));
}

/**
 * One property's editor for every selected row, opened from their "⋯ ›
 * 속성 편집" where the menu was.
 */
export function SelectedRowsPropertyEditor({ at, size, own = false, environment, page, property, onValue, onClose }: {
  at: { x: number; y: number }; environment?: PropertyCellEnvironment; page: Page; property: GraphProperty;
  /** What its picker covers, a card's property slot; a 240×32 point by default. */
  size?: { width: number; height: number };
  /** One row's own value: a picker writes it as its cell does, a typed value through onValue. */
  own?: boolean;
  onValue: SelectionValue; onClose(): void;
}) {
  const buttonRef = useRef<HTMLButtonElement>(null);
  const openPickers = useRef(0);
  const closed = useRef(onClose);
  closed.current = onClose;
  const host = useMemo<CellPickerHost>(() => ({
    buttonRef,
    opened() {
      openPickers.current += 1;
      return () => {
        openPickers.current -= 1;
        window.requestAnimationFrame(() => { if (openPickers.current === 0) closed.current(); });
      };
    },
  }), []);
  // The point is where the menu's rows start: in a right-to-left app the
  // field runs from it to the left; a slot's box is where it is.
  const rtl = !size && typeof document !== "undefined" && getComputedStyle(document.documentElement).direction === "rtl";
  const place = rtl ? { insetInlineStart: document.documentElement.clientWidth - at.x } : { left: at.x };
  return (
    <span className={styles.selectionPointHost} style={{ ...place, top: at.y, ...size }} data-cell-picker-host data-selection-property={property.id}>
      <button ref={buttonRef} type="button" tabIndex={-1} aria-hidden="true" className={styles.selectionPointButton} />
      <SelectionEditor host={host} buttonRef={buttonRef} environment={environment} page={page} property={property}
        onValue={onValue} onClosed={onClose} own={own} />
    </span>
  );
}

// The property's own cell, unseen under the button, opens its picker there;
// what is picked goes to every selected row.
function PickedEditor({
  environment,
  page,
  property,
  onValue,
  own = false,
}: {
  environment: PropertyCellEnvironment;
  page: Page;
  property: GraphProperty;
  onValue: SelectionValue;
  own?: boolean;
}) {
  const cellRef = useRef<HTMLSpanElement>(null);
  // Files are written as a cell writes them: references, not what the picker shows.
  const written = (value: unknown) => property.type === "files" && value != null ? graphFilePropertyValue(value) : value;
  const shared = useMemo<PropertyCellEnvironment>(() => own ? environment : ({
    ...environment,
    operations: {
      ...environment.operations,
      setValue: (_rowId, _property, value) => onValue(property, written(value)),
      setTextValue: (_rowId, _property, value, _context, spans, typedOn) => onValue(property, value, spans, true, typedOn),
      setRelation: (_rowId, _property, relatedRowIds) => onValue(property, relatedRowIds),
    },
    // written follows property.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }), [environment, onValue, own, property]);
  const prop = useMemo<DbProperty>(() => ({
    id: property.id, databaseId: property.dataSourceId, name: property.name,
    type: property.type, config: property.config, position: 0,
  }) as DbProperty, [property]);
  useLayoutEffect(() => {
    cellRef.current?.querySelector<HTMLElement>('[role="group"], [aria-haspopup]')?.click();
  }, []);
  return (
    <span ref={cellRef} className={styles.selectionPropertyCell}>
      <PropertyCell {...shared} row={page} prop={prop} />
    </span>
  );
}

function TypedEditor({
  buttonRef,
  page,
  property,
  onClose,
  onValue,
  plain = false,
}: {
  buttonRef: RefObject<HTMLButtonElement | null>;
  page: Page;
  property: GraphProperty;
  onClose(): void;
  onValue: SelectionValue;
  /** A card's slot's: the field bare in its box, as wide as the slot. */
  plain?: boolean;
}) {
  const { t } = useTranslation("propertyCell");
  const toast = useOptionalProductToast();
  const stored = page.properties?.[property.id];
  const initial = property.type === "number" ? numberInputText(stored, property) : stored == null ? "" : String(stored);
  const [draft, setDraft] = useState(initial);
  const numberDraft = useRef(openNumberDraft(initial));
  const finished = useRef(false);
  // As in a cell, what was typed is kept when the field closes.
  function finish() {
    if (finished.current) return;
    finished.current = true;
    if (draft !== initial) {
      if (property.type !== "number") onValue(property, draft, undefined, undefined, { title: initial, spans: page.propertySpans?.[property.id] });
      else {
        // Words with no number in them empty it and say so, as a cell does (PropertyNumberCell).
        const number = parseNumberInput(draft, property, numberDraft.current.grouped);
        if (number === undefined) toast?.notify(t("notANumber"));
        onValue(property, number ?? null);
      }
    }
    onClose();
  }
  return (
    <CellMenuPortal triggerRef={buttonRef} cover restoreFocus={!plain} onClose={finish} ariaLabel={t("edit", { name: property.name })}
      className={plain ? styles.slotTypedMenu : styles.selectionTypedMenu} width={240}>
      <input className={plain ? styles.slotTypedField : styles.selectionTypedField} value={draft} aria-label={property.name}
        inputMode={property.type === "number" ? "decimal" : undefined}
        onChange={(event) => {
          numberDraft.current = changeNumberDraft(numberDraft.current, event.target.value, putInField(event));
          setDraft(event.target.value);
        }}
        onKeyDown={(event) => {
          if (!fieldEnter(event)) return;
          event.preventDefault();
          finish();
        }} />
    </CellMenuPortal>
  );
}

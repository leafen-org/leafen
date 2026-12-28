"use client";

import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { DbProperty, Page } from "@/lib/types";
import { fieldEnter, fieldEscape } from "@/lib/fieldKeyBoundary";
import { databasePagesIn } from "@/lib/dataSourcePage";
import { Backdrop } from "@/lib/overlayLayer";
import { placeAtPoint, popoverBackdropStyle, popoverPlacementStyle, usePopoverPlacement, type PopoverRect } from "@/lib/popoverPlacement";
import { inlineSign, inlineStartX } from "@/lib/readingDirection";
import { CardValueEditorContext, type CardValueBox, type CardValueOpening } from "./cardValueEditing";
import { graphPropertyOf, typed } from "./CardPropertySlots";
import { FormulaEditorDialog } from "./FormulaEditorDialog";
import { PropertyTypeConfig } from "./PropertyTypeConfig";
import { SelectedRowsPropertyEditor } from "./TableSelectionProperties";
import type { PropertyCellEnvironment } from "./propertyCellTypes";
import styles from "./databaseSheet";
import menuStyles from "./TablePropertyMenu.module.css";

/**
 * Holds the editor open on a card's or a list row's value for the view, not
 * in the card: it stays where it opened till the person closes it, taking
 * every pick, though the first — or someone else's edit — takes the row out
 * of the view, to another group or down its order, as a table's cell does
 * (useHeldCellEditor). It reads its row as the view's database holds it now;
 * one gone from there — trashed, deleted — closes what is picked from, while
 * what is being typed stays till the person ends it, its saving then said to
 * have failed (valueNotSaved.ts).
 */
export function CardValueEditorHost({ viewId, environment, children }: { viewId: string; environment?: PropertyCellEnvironment; children: ReactNode }) {
  const [opening, setOpening] = useState<CardValueOpening | null>(null);
  // Another view shown in its place, the editor goes with its own.
  useEffect(() => setOpening(null), [viewId]);
  const open = useCallback((next: CardValueOpening) => setOpening(next), []);
  return <CardValueEditorContext.Provider value={open}>
    {children}
    {opening && typeof document !== "undefined" ? createPortal(
      <CardValueEditor key={`${opening.page.id}/${opening.property.id}`} opening={opening} environment={environment ?? opening.environment}
        onClose={() => setOpening((current) => current === opening ? null : current)} />, document.body) : null}
  </CardValueEditorContext.Provider>;
}

// The values picked in a window: each pick is saved as it is made.
const PICKED = new Set(["select", "status", "multi_select", "person", "relation", "files", "date", "place", "verification"]);

function CardValueEditor({ opening, environment, onClose }: { opening: CardValueOpening; environment: PropertyCellEnvironment; onClose(): void }) {
  const { box, closed, press } = opening, { snapshot } = environment;
  // Its row and property as they are now: what was picked since, an option just made.
  const now = snapshot.pagesById[opening.page.id];
  const page = useMemo(() => now ? { ...opening.page, ...now } : opening.page, [now, opening.page]);
  const property = snapshot.propertiesByDataSourceId[opening.property.databaseId]?.find(({ id }) => id === opening.property.id) ?? opening.property;
  const keyClosing = useValueBoxKeyClosing(press === "editor");
  const done = useRef(false);
  const close = () => {
    if (done.current) return;
    done.current = true;
    onClose();
    closed(keyClosing.current);
  };
  const gone = !now && (press !== "editor" || PICKED.has(property.type));
  const closeNow = useRef(close);
  closeNow.current = close;
  useEffect(() => { if (gone) closeNow.current(); }, [gone]);
  if (gone) return null;
  if (press === "formula") return <CardFormulaEditor property={property} page={page} environment={environment} box={box} onClose={close} />;
  if (press === "rollup") return <CardRollupForm property={property} environment={environment} box={box} onClose={close} />;
  // Its picker or field over the value, 1px left of it and 1px over it.
  return <SelectedRowsPropertyEditor own at={{ x: box.left, y: box.top - 1 }} size={{ width: box.width, height: box.height }} environment={environment}
    page={page} property={graphPropertyOf(property)} onValue={typed(page, environment)} onClose={close} />;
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

/** Where a value's box starts, which its window's corner stands on. */
const startOf = (box: CardValueBox) => inlineStartX({ left: box.left, right: box.left + box.width });

// The formula's editor hangs from the value's foot, as from its cell.
function CardFormulaEditor({ property, page, environment, box, onClose }: {
  property: DbProperty; page: Page; environment: PropertyCellEnvironment; box: CardValueBox; onClose(): void;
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
  property: DbProperty; environment: PropertyCellEnvironment; box: CardValueBox; onClose(): void;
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

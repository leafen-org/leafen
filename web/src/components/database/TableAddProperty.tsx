import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { placeAtPoint, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import { giveFocusBack } from "@/lib/focusGiveBack";
import type { PropertyType } from "@/lib/types";
import type { NewPropertySource } from "./tableAddPropertyModel";
import { DotsHorizontal, Plus } from "../icons";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { TableNewPropertySheet } from "./TableNewPropertySheet";
import { TablePropertyTypeList, useTablePropertyTypeChoice } from "./TablePropertyTypeChoices";
import styles from "./TableAddProperty.module.css";
import { PropertyIcon } from "./PropertyIcon";
import { inlineSign, inlineStartX, readsRightToLeft, scrollToInlineEnd } from "@/lib/readingDirection";
import type { IconPickerAnchor } from "../page/AnchoredEmojiPicker";
import { menuIconButtonProps } from "./menuIconButton";
import { PropertyIconPicker, propertyIconPickerAnchor } from "./PropertyIconPicker";
import { focusOpenedField } from "@/components/editor/openedFieldCaret";

// The "+" at the end of a table's header: it opens a new header cell with a
// box over it, 4px into the header line — the icon button and the name
// field, which takes focus — and the types to choose right under the box.
// Choosing one adds the property with the name typed, or the type's, and the
// icon chosen; Enter chooses the one marked, which the arrow keys move; the
// search finds a type by name. Escape or a click elsewhere adds nothing.
// However it closes — Escape, a type chosen, a press elsewhere — the focus
// goes back to "+", with the keyboard's ring only when keys closed it: a
// press leaves none, and the next key draws one with no tip. "+ 속성 추가" in
// words gives way to "+ ⋯" as the property is made, and the focus stays on
// the page then, with no ring on "+". On a touch screen wider than a phone it
// opens a sheet instead (TableNewPropertySheet), "+" and "⋯" staying as they are.

// The new cell scrolls into sight within the table's own sideways scroll,
// leaving the page where it is: its end 20px in from the table's, its left
// 20px in where the table reads from the right.
function revealInTable(cell: HTMLElement | null) {
  const scroller = cell?.closest<HTMLElement>("[data-table-scroll]");
  if (!cell || !scroller) return;
  const shown = scroller.getBoundingClientRect();
  const rect = cell.getBoundingClientRect();
  const past = readsRightToLeft(scroller) ? shown.left + 20 - rect.left : rect.right - (shown.right - 20);
  if (past > 0) scroller.scrollLeft += past * inlineSign(scroller);
  else if (rect.left < shown.left) scroller.scrollLeft -= shown.left - rect.left;
  else if (rect.right > shown.right) scroller.scrollLeft += rect.right - shown.right;
}

export function TableAddProperty({ onAdd, omit, idSource, onMore, labeled = false }: {
  onAdd(type: PropertyType, typedName: string, icon?: string): void;
  omit?: readonly PropertyType[];
  idSource?: NewPropertySource;
  /** With the title its only column, "+ 속성 추가" in words and no "⋯". */
  labeled?: boolean;
  /** Beside "+", "⋯" shows or hides the view's properties. */
  onMore?: (trigger: HTMLElement) => void;
}) {
  const { t } = useTranslation("tableView");
  const [open, setOpen] = useState(false);
  const sheet = useNewColumnSheet(), boxed = open && !sheet;
  const cellRef = useRef<HTMLDivElement>(null);
  const buttonRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!boxed) return;
    revealInTable(cellRef.current);
  }, [boxed]);

  // Once the property made shows as a column, the table rolls on to its end,
  // showing it and "+" after it. "+" takes the focus back where it has come
  // to rest, so a tip the keys bring stays up there, not taken by the roll
  // or by "+" moving out from under the pointer.
  const revealAfterAdd = useRef<number | null>(null);
  const focusAfterAdd = useRef(0), revealWait = useRef(0);
  const takeFocusBack = () => {
    window.clearTimeout(focusAfterAdd.current);
    focusAfterAdd.current = 0;
    // Not from wherever a press has put it meanwhile, or a window opened.
    const active = document.activeElement;
    if (!active || active === document.body) buttonRef.current?.focus();
  };
  // Whether "+" has moved, its column come, is read in the frame that shows
  // it and not as it is drawn: a relation's settings open in the same task,
  // and laying the page out for both took 25 ms twice over (CPU ×2).
  const revealMade = () => {
    revealWait.current = 0;
    const cell = cellRef.current;
    if (revealAfterAdd.current === null || !cell || cell.offsetLeft === revealAfterAdd.current) return;
    revealAfterAdd.current = null;
    const scroller = cell.closest<HTMLElement>("[data-table-scroll]");
    // Again once the new column's width has settled, and the focus a frame
    // after that, once the roll's own scroll has been heard.
    const toEnd = () => { if (scroller) scrollToInlineEnd(scroller); };
    toEnd();
    window.requestAnimationFrame(() => {
      toEnd();
      if (focusAfterAdd.current) window.requestAnimationFrame(takeFocusBack);
    });
  };
  useLayoutEffect(() => {
    if (revealAfterAdd.current !== null) revealWait.current ||= window.requestAnimationFrame(revealMade);
  });
  useEffect(() => () => { window.clearTimeout(focusAfterAdd.current); window.cancelAnimationFrame(revealWait.current); }, []);

  function finish(chosen: TableNewPropertyFinish) {
    setOpen(false);
    if (!chosen) {
      giveFocusBack({ to: buttonRef.current });
      return;
    }
    revealAfterAdd.current = cellRef.current?.offsetLeft ?? null;
    if (chosen !== "made") onAdd(chosen.type, chosen.name, chosen.icon);
    if (labeled) return;
    // Where no column comes (a relation's database still to choose, the
    // change refused), "+" takes it back all the same.
    window.clearTimeout(focusAfterAdd.current);
    focusAfterAdd.current = window.setTimeout(takeFocusBack, 400);
  }

  // "+ ⋯" draw their small marks, 16 across in their 28 boxes, as the head's
  // other small tools do. The head cell takes no name of its own: "속성 추가" names its "+" alone,
  // as the head names nothing but its buttons. Named so too, the cell
  // was a second "속성 추가" whose middle is its "⋯", so pressing it by that
  // name opened "속성 표시 또는 숨기기".
  return (
    <div ref={cellRef} className={styles.cell} role="columnheader" data-table-add-property data-open={boxed || undefined} data-labeled={labeled || undefined}>
      {boxed ? null : (
        <>
          {/* Their tips go above them. */}
          <button ref={buttonRef} type="button" className={styles.add} aria-label={t("addProperty")} title={labeled ? undefined : t("addProperty")}
            aria-haspopup="dialog" aria-expanded={open} data-labeled={labeled || undefined} data-tip-side="top" onClick={() => setOpen(true)}>
            <Plus size="small" aria-hidden="true" />{labeled ? <span>{t("addProperty")}</span> : null}
          </button>
          {onMore && !labeled ? (
            <button type="button" className={styles.add} aria-label={t("showOrHideProperties")} title={t("showOrHideProperties")}
              aria-haspopup="dialog" data-table-properties data-tip-side="top" onClick={(event) => onMore(event.currentTarget)}>
              <DotsHorizontal size="small" aria-hidden="true" />
            </button>
          ) : null}
        </>
      )}
      {open ? (
        <TableNewPropertyBox omit={omit} idSource={idSource} marker="data-table-add-property-menu"
          at={() => { const cell = popoverRectOf(cellRef.current); return cell ? { left: cell.left, right: cell.right, top: cell.top } : null; }}
          element={() => cellRef.current} onFinish={finish} />
      ) : null}
    </div>
  );
}

// The name's box and the 4 under it, over the types' list.
const NAME_BOX_HEIGHT = 32;

export type TableNewPropertyChoice = { type: PropertyType; name: string; icon?: string };

/** How a new column's box or sheet closes: with a type chosen, with a relation its sheet made ("made"), or with nothing. */
export type TableNewPropertyFinish = TableNewPropertyChoice | "made" | null;

/** Whether a new column is asked for in a sheet: on a touch screen wider than a phone (TableNewPropertySheet). */
function useNewColumnSheet() {
  const { phone, touch } = useSidebarLayout(true);
  return touch && !phone;
}

/**
 * A new column's box (at 1280px): over the new column's head from its
 * start, 4px into the header line, the icon button and the name field,
 * which takes focus, and the types 4px under it from 11px before it, at
 * most half the window high, whatever its height; held
 * 12px in from the window's end, which moves both back over the column
 * before it (a box at 1024 for a column at 1043), and moved up where the
 * window ends. The header's "+" opens it over its cell, a column's "왼쪽에
 * 삽입" and "오른쪽에 삽입" over the empty column made at that edge of the
 * column (tableNewColumn.ts). Choosing a type finishes it
 * with the name typed and the icon chosen; Enter chooses the one marked,
 * which the arrow keys move; the search finds a type by name. Escape or a
 * press elsewhere finishes it with nothing. On a touch screen wider than a
 * phone the sheet takes its place (TableNewPropertySheet).
 */
export function TableNewPropertyBox({ at, element, ...props }: TableNewPropertyBoxProps) {
  return useNewColumnSheet() ? <TableNewPropertySheet {...props} /> : <TableNewPropertyWindow at={at} element={element} {...props} />;
}

type TableNewPropertyBoxProps = {
  /** The new column's start, its far side and the header's top, where it opens. */
  at(): { left: number; right: number; top: number } | null;
  /** What it opens from, which a press on stays inside and whose reading direction it follows. */
  element(): HTMLElement | null;
  omit?: readonly PropertyType[];
  idSource?: NewPropertySource;
  marker: "data-table-add-property-menu" | "data-table-insert-property";
  onFinish(chosen: TableNewPropertyFinish): void;
};

function TableNewPropertyWindow({ at, element, omit, idSource, marker, onFinish }: TableNewPropertyBoxProps) {
  const { t } = useTranslation(["tableView", "emojiPicker"]);
  const [name, setName] = useState("");
  const [icon, setIcon] = useState<string | null>(null);
  const [iconAnchor, setIconAnchor] = useState<IconPickerAnchor | null>(null);
  const choice = useTablePropertyTypeChoice(omit, idSource);
  const menuRef = useRef<HTMLDivElement>(null);
  const nameRef = useRef<HTMLInputElement>(null);
  const place = usePopoverPlacement(menuRef, (size, viewport) => {
    const edge = at() ?? { left: 0, right: 0, top: 0 };
    return placeAtPoint({ x: inlineStartX(edge, -11, element()), y: edge.top + 4 }, size, viewport, { cap: viewport.height / 2 + NAME_BOX_HEIGHT });
  }, [], undefined, { kind: "picker", restoreFocus: false, onEscape: () => finish(null), onOutsidePress: () => finish(null),
    inside: () => [element(), document.querySelector<HTMLElement>("[data-new-property-icon-picker]")] });

  function finish(type: PropertyType | null) {
    setIconAnchor(null);
    onFinish(type ? { type, name, ...(icon ? { icon } : {}) } : null);
  }

  function closeIconPicker() {
    setIconAnchor(null);
    focusOpenedField(() => nameRef.current);
  }

  if (typeof document === "undefined") return null;
  return <>
    {createPortal(
      <div ref={menuRef} className={styles.panel} role="dialog" aria-label={t("newPropertyType")} {...{ [marker]: "" }}
        style={popoverPlacementStyle(place)}>
        <div className={styles.nameBox} data-new-property-name-box>
          <button type="button" className={styles.iconButton}
            {...menuIconButtonProps(t("emojiPicker:dialog.label"), iconAnchor !== null)} data-new-property-icon-button
            onClick={(event) => {
              setIconAnchor(propertyIconPickerAnchor(event.currentTarget));
            }}>
            {/* The new property's icon, the icon palette's smiley until one is
                picked, drawn as a property's in a 20px place: a 16px box at
                1.2, 19.2 in the 24px button, a gray one in the button's
                secondary icon colour, the smiley and a picked icon alike. */}
            <PropertyIcon property={{ type: "rich_text", config: { icon: icon ?? "emoji:gray" } }} size="regular" />
          </button>
          {/* The name field takes focus as it opens, before anything more is typed. */}
          <input ref={nameRef} autoFocus className={styles.name} value={name} placeholder={t("propertyNamePlaceholder")}
            aria-label={t("propertyNamePlaceholder")} onChange={(event) => { setName(event.target.value); choice.markNamed(event.target.value); }}
            onKeyDown={(event) => choice.onFieldKeyDown(event, finish, "name", name)} />
        </div>
        <div className={styles.typeMenu}>
          <TablePropertyTypeList choice={choice} onFinish={finish} />
        </div>
      </div>,
      document.body,
    )}
    {iconAnchor ? (
      <PropertyIconPicker anchor={iconAnchor} marker="new-property-icon-picker" onClose={closeIconPicker}
        picker={{
          label: t("emojiPicker:dialog.label"),
          onPickBuiltInIcon: (picked) => {
            setIcon(picked);
            closeIconPicker();
          },
          onRemove: () => {
            setIcon(null);
            closeIconPicker();
          },
        }} />
    ) : null}
  </>;
}

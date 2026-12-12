import { createContext, type FocusEvent, type KeyboardEvent, type ReactNode, type RefObject, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { OutwardArrowIcon } from "@/icons/leafen/automationPropertyGlyphs";
import { EnvelopeIcon, PhoneIcon } from "@/icons/leafen";
import { imeComposing } from "@/lib/fieldKeyBoundary";
import { layerOpenOver } from "@/lib/overlayLayer";
import { placeInWindow, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import { touchScreen } from "@/lib/screenKind";
import type { DbProperty, Page } from "@/lib/types";
import sheet from "./databaseSheet";
import { propertyLink } from "./propertyLinks";
import { PropertyValueTools } from "./PropertyValueTools";
import { isEmptyRowProperty } from "./rowPropertiesModel";
import { valueAsRead } from "./valueAsRead";

/**
 * The values written in a box of their own over where they stand, on
 * a page's pinned line, a wiki's bar and its "⋯" list: a text, a URL, an email,
 * a phone number and a number.
 */
export const VALUE_BOX_TYPES: ReadonlySet<string> = new Set(["rich_text", "url", "email", "phone", "number"]);

/**
 * A value on a line whose text-like values are written in a box over them
 * (useValueEditorBox): a URL's, an email's or a phone number's words there
 * are no link but the value's, a press on them opening its box as a press
 * beside them does, its link opened from its tools (ValueBoxTools), on the
 * pinned line and the wiki bar. A table's cell and a page's property
 * line keep the words a link.
 */
export const ValueBoxLine = createContext(false);

// The tools a value of the line takes under the pointer, and the mark of the link each opens.
const OPENS: Readonly<Record<string, typeof EnvelopeIcon>> = { url: OutwardArrowIcon, email: EnvelopeIcon, phone: PhoneIcon };
const TOOLED: ReadonlySet<string> = new Set(["rich_text", ...Object.keys(OPENS)]);

/**
 * A value's tools on a pinned line or a wiki bar under the pointer: a
 * text's "클립보드에 복사"; a URL's, an email's or a phone number's that and
 * after it its link — ↗ the address in a new tab, the envelope a mail to
 * it, the phone a call — in the tray a table cell's tools take, at the
 * value's end. None on an empty value, or where no pointer brings them (a
 * touch screen writes the value in place, its words its link).
 */
export function ValueBoxTools({ row, property }: { row: Page; property: DbProperty }) {
  const { t } = useTranslation("propertyCell");
  if (!TOOLED.has(property.type) || touchScreen() || isEmptyRowProperty(row, property)) return null;
  const value = String(valueAsRead(row, property) ?? "");
  const href = property.type === "rich_text" ? null : propertyLink(property.type, value)?.href;
  const Mark = OPENS[property.type];
  return (
    <PropertyValueTools place="box"
      // A text copies as it shows; a link as it is kept, a URL not as its short form shows.
      copyValue={(button) => property.type === "rich_text"
        ? button.closest<HTMLElement>("[data-property-value-box]")?.innerText.replace(/\s+/gu, " ") ?? "" : value}
      open={href && Mark ? { href, newTab: property.type === "url", label: t("open", { name: property.name }), mark: Mark } : undefined} />
  );
}

// A value's own field, which taking the focus opens its box.
const FIELD = 'input:not([type="checkbox"]), textarea, [role="textbox"]';
const FOCUSABLE = 'a[href], button, input, [tabindex]:not([tabindex="-1"])';

/**
 * Where the box stands in from its value's box: `start` from the start it
 * reads from, `top` from its top; outward where negative. A pinned value's
 * and a wiki bar's stands 1 out of the value at both (OUT).
 */
export type ValueBoxAt = { start: number; top: number };
const OUT: ValueBoxAt = { start: -1, top: -1 };

type OpenValue = { propertyId: string; name: string; anchor: HTMLElement; at: ValueBoxAt; rect: DOMRect; field: HTMLElement };

/**
 * A line of values whose text-like ones are written in a box over the value,
 * not in place, wiki bar and "⋯" list: the box stands 1 out of the value's
 * box (a "⋯" line's level with its top: ValueBoxAt), as wide as it and 1
 * more but at least 240, 8 9 in, the menus' ground and shadow, 6 round, its
 * words wrapping as they grow it down, the caret at their end. Enter, Escape
 * or a press beside it close it, what was typed kept and the focus left on
 * the page. A press beside it goes on to what it pressed, so another value
 * opens its own box at once, one press as before the box came. The value's
 * own field taking the focus — pressed, or reached by Tab — opens the box,
 * whose own editor takes the caret; Tab in the box goes on from the value it
 * is over. The line stays one line, cut short, under it.
 * A touch screen writes the value where it stands, as before.
 */
export function useValueEditorBox(onWriting?: (propertyId: string | null) => void) {
  const [open, setOpen] = useState<OpenValue | null>(null);
  const boxRef = useRef<HTMLDivElement>(null);
  // The value's field the box gave the focus back to with Tab: it opens no box again.
  const back = useRef<HTMLElement | null>(null);
  const close = () => {
    setOpen(null);
    onWriting?.(null);
  };
  return {
    /** The focus coming into a value of `property` whose box is `anchor`: its field opens the box over it, `at` from it. */
    focused(event: FocusEvent<HTMLElement>, property: { id: string; type: string; name: string }, anchor: HTMLElement | null, at = OUT) {
      const target = event.target;
      if (!anchor || !VALUE_BOX_TYPES.has(property.type) || !(target instanceof HTMLElement) || touchScreen()) return;
      if (!anchor.contains(target) || !target.matches(FIELD)) return;
      if (back.current === target) {
        back.current = null;
        return;
      }
      setOpen({ propertyId: property.id, name: property.name, anchor, at, rect: anchor.getBoundingClientRect(), field: target });
      onWriting?.(property.id);
    },
    /** Whether `element` is in the open box. */
    holds: (element: EventTarget | null) => element instanceof Node && Boolean(boxRef.current?.contains(element)),
    /** The property whose box is open. */
    openId: open?.propertyId ?? null,
    /** The open box, its value's editor drawn by `editor`. */
    box: (editor: (propertyId: string) => ReactNode) => open ? (
      <ValueEditorBox key={open.propertyId} open={open} boxRef={boxRef} onClose={close} onTab={(backward) => {
        const all = open.field.isConnected ? [open.field] : [...open.anchor.querySelectorAll<HTMLElement>(FOCUSABLE)];
        const field = backward ? all[0] : all.at(-1);
        if (!field?.isConnected) return;
        back.current = field;
        window.setTimeout(() => { if (back.current === field) back.current = null; });
        field.focus({ preventScroll: true });
      }}>{editor(open.propertyId)}</ValueEditorBox>
    ) : null,
  };
}

function ValueEditorBox({ open, boxRef, onClose, onTab, children }: {
  open: OpenValue;
  boxRef: RefObject<HTMLDivElement | null>;
  onClose(): void;
  /** Tab or ⇧Tab pressed in it: the focus goes back to its value, the key going on from there. */
  onTab(backward: boolean): void;
  children: ReactNode;
}) {
  // Where its value stands now, or stood last where it is gone (a "⋯" line its first letter took to the bar).
  const last = useRef(open.rect);
  const [rtl] = useState(() => getComputedStyle(open.anchor).direction === "rtl");
  const width = Math.max(open.rect.width - open.at.start, 240);
  const place = usePopoverPlacement(boxRef, (size, viewport) => {
    if (open.anchor.isConnected) last.current = open.anchor.getBoundingClientRect();
    const at = last.current;
    return placeInWindow({ left: rtl ? at.right - open.at.start - width : at.left + open.at.start, top: at.top + open.at.top }, size, viewport,
      { appear: "none" });
  }, [open], undefined, { kind: "card", onEscape: onClose, onOutsidePress: onClose });
  const left = (event: FocusEvent<HTMLDivElement>) => {
    const box = event.currentTarget;
    if (box.contains(event.relatedTarget as Node | null)) return;
    // Its field gone to a window of its own (⌘K's link box), or the window left
    // with the focus kept in it, it stays; Enter, Escape or a press beside it close it.
    queueMicrotask(() => {
      if (!box.isConnected || box.contains(document.activeElement) || box.querySelector("[data-field-held]") || layerOpenOver(box)) return;
      onClose();
    });
  };
  const keys = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key !== "Tab" || event.defaultPrevented || imeComposing(event)) return;
    onTab(event.shiftKey);
    onClose();
  };
  if (typeof document === "undefined") return null;
  return createPortal(
    <div ref={boxRef} className={sheet.valueBox} role="dialog" aria-label={open.name}
      data-value-editor-box={open.propertyId} style={{ ...popoverPlacementStyle(place), width }} onBlur={left} onKeyDown={keys}>
      {children}
    </div>,
    document.body,
  );
}

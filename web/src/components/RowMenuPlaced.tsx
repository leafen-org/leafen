import { type CSSProperties, type MouseEvent, type PointerEventHandler, type ReactNode, type RefObject } from "react";
import { placeAround, placeAtPoint, popoverBackdropStyle, popoverPlacementStyle, popoverRectAt, popoverRectOf, usePopoverPlacement,
  type PopoverViewport } from "@/lib/popoverPlacement";
import { Backdrop, keepLayerKeys, useOverlayLayer } from "@/lib/overlayLayer";
import { PopoverLayer } from "@/lib/popoverLayer";
import { accessHeldStyle, usePageAccessHold } from "@/lib/pageActionAccessContext";
import type { GuidePlace } from "@/lib/guideSections";
import type { Page } from "@/types";
import { MenuGuideRow } from "./GuideHelp";
import styles from "./RowMenu.module.css";

/**
 * How high a page's "…" menu may be: 80% of the window, its search scrolling
 * with its rows — from the page's bar and from a database page's or
 * its peek's alike.
 */
export function pageMenuCap(viewport: PopoverViewport) {
  return viewport.height * 0.8;
}

/**
 * How high a sidebar row's "…" menu may be: 70% of the window, the whole
 * menu scrolling — the menus' own cap where one names none, as the
 * sidebar's is (seen 506.1 on the menu's box in a 723
 * high window).
 */
export function sidebarMenuCap(viewport: PopoverViewport) {
  return viewport.height * 0.7;
}

/**
 * Whether a page's "…" menu ends with the database help row: a database
 * page's, a wiki's (a database of pages) and an inline database's opened
 * alone, unless a search lists its rows alone; a sidebar row's for a
 * database.
 */
export function databaseMenuGuide(variant: "page" | "sidebar", page: Page, databasePage: boolean | "linked" | undefined, query: string): GuidePlace | undefined {
  const database = variant === "sidebar" ? page.kind === "database"
    : (Boolean(databasePage) || (page.isWiki === true && page.wikiRootId === page.id)) && !query.trim();
  return database ? "databases" : undefined;
}

/**
 * A page's "…" menu's box and the backdrop under it (RowMenu), placed and
 * layered by their own state: opened at the pointer, it stays on screen as
 * it grows; from a bar's "…" it opens 8px under the button, its end on the
 * button's and 12px in from the window's at most, and stays
 * under it, ending above the window's foot and scrolling inside: raised, it
 * went over the bar and lost its search. A page's is at most
 * 80% of the window high (pageMenuCap), a sidebar row's 70% (sidebarMenuCap). Placing it, lifting it
 * into its layer and its settling draw this box alone, not the rows it holds,
 * which each drew again with React Aria's list of them (some 115 parts two or
 * three times after the menu was drawn, NAS condition, CPU ×2, 2026-11-13),
 * as a database row's menu keeps its box (DatabaseRowMenu). One drawn ahead
 * (TopBarPageMenu) takes no layer and no focus until it shows. Drawn on the
 * page's body, over whatever holds it (PopoverLayer): from a bar's "…" too,
 * over a panel docked under the bar. A database's ends with its help row
 * under its foot (`guide`), as each of a database's menus does.
 */
export function PlacedPageMenu({ menuRef, anchor, hangsFrom, ahead, onClose, initialFocus, label, variant, accessOf, onPointerMove, after, guide, children }: {
  menuRef: RefObject<HTMLDivElement | null>;
  anchor?: { x: number; y: number } | null;
  /** The bar's "…" it hangs from where it opens at no point. */
  hangsFrom: () => HTMLElement | null;
  ahead: boolean;
  onClose: () => void;
  initialFocus: RefObject<HTMLInputElement | null>;
  label: string;
  variant: "page" | "sidebar";
  /** The page whose access its rows follow, while that access is unknown: it shows once they are known (usePageAccessHold). */
  accessOf?: string;
  onPointerMove?: PointerEventHandler<HTMLDivElement>;
  /** What opens beside the menu, outside its box. */
  after?: ReactNode;
  /** The guide's section its last row opens, under its foot: a database's menu's (MenuGuideRow). */
  guide?: GuidePlace;
  children: ReactNode;
}) {
  const cap = (viewport: PopoverViewport) => (variant === "page" ? pageMenuCap(viewport) : sidebarMenuCap(viewport));
  // Waiting for its rows' access, it is open and placed as it stands, unseen (usePageAccessHold).
  const held = usePageAccessHold(accessOf);
  const place = usePopoverPlacement(menuRef, anchor ? (size, viewport) => placeAtPoint(anchor, size, viewport, { cap: cap(viewport) })
    : (size, viewport) => placeAround(popoverRectOf(hangsFrom()) ?? popoverRectAt({ top: 0, bottom: 0, left: viewport.width }), size, viewport,
      { align: "end", gap: 8, keepSide: true, cap: cap(viewport) }), [anchor], undefined, false);
  const { zIndex } = useOverlayLayer(!ahead, { kind: "menu", floats: false, searchKeys: variant === "sidebar" ? "none" : "over", ref: menuRef,
    onEscape: onClose, onOutsidePress: onClose, initialFocus });
  const style = { ...(anchor ? { "--menu-x": `${anchor.x}px`, "--menu-y": `${anchor.y}px` } : {}), ...popoverPlacementStyle(place),
    ...(held ? accessHeldStyle : {}), zIndex } as CSSProperties;
  const close = (event: MouseEvent) => { event.stopPropagation(); onClose(); };
  return (
    <PopoverLayer>
      <Backdrop under="menu" className={styles.backdrop} style={zIndex === undefined ? popoverBackdropStyle(place) : { zIndex: zIndex - 1 }} onClick={close} />
      <div ref={menuRef} className={`${styles.menu} ${anchor ? styles.contextMenu : styles.hangingMenu}`} style={style} tabIndex={-1} aria-label={label}
        data-row-menu-variant={variant} onClick={(event) => event.stopPropagation()} onKeyDown={keepLayerKeys} onPointerMove={onPointerMove}>
        {children}
        {guide ? <MenuGuideRow place={guide} /> : null}
      </div>
      {after}
    </PopoverLayer>
  );
}

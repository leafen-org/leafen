import { useRef, useState, type CSSProperties, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { menuRowsInOrder } from "../menuRowsInOrder";
import type { MenuLine } from "@/lib/menuOrder";
import styles from "@/components/RowMenu.module.css";
import { RowMenuEditedFoot } from "@/components/RowMenuEditedFoot";
import { MenuGuideRow } from "@/components/GuideHelp";
import { RowMenuBesideSubmenu, RowMenuSubmenuRow } from "@/components/RowMenuSubmenus";
import { useSubmenuHover } from "@/components/PageMenu";
import { type MovePopoverAnchor, movePopoverAnchorOf } from "@/components/movePopoverPlacement";
import { ArchiveIcon, ComposeIcon, Copy, EyeSlashIcon, LinkIcon, MoveIcon, OpenInNew, SidePeekIcon, Star, StarFilled, Trash } from "@/icons/leafen";
import { Backdrop, keepLayerKeys } from "@/lib/overlayLayer";
import { NativeActionMenu, NativeActionMenuItem } from "@/lib/nativeActionMenu";
import { accessHeldStyle } from "@/lib/pageActionAccessContext";
import { placeAtPoint, popoverBackdropStyle, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import { menuKeyHint } from "@/lib/menuKeyHint";
import { pageMenuForPointer } from "@/lib/pageReaderChrome";
import { touchScreen } from "@/lib/screenKind";

/**
 * A sidebar database row's "⋯" or right-press menu, headed "데이터베이스", in
 * the menus' order (menuOrder's "row"): copying its link; "즐겨찾기 해제"
 * (adding it to favorites, under its page), opening it in a new tab or the
 * side peek; renaming; moving; archiving it — over
 * "최종 편집 일시", who edited it last and when, and last "데이터베이스
 * 사용법", the guide's chapter on databases. Under its page
 * in the tree it also has "복제 ›" — "콘텐츠 포함 복제 ⌘D" and "콘텐츠 제외
 * 복제 ⌘⇧D" beside it, with no icons — and "휴지통으로
 * 이동"; among favorites neither. Among the recent pages, one opened alone has
 * both, and "최근 항목에서 제거" over "보관". A view block's — a
 * linked view's, a dashboard's, a link's still waiting for its source — has
 * "복제 ⌘D" alone, no rows beside it, and no "보관", as its block's own menu
 * keeps none. Its rename, opens and keys are a pointer's screen's alone
 * (pageMenuForPointer).
 */
export function FavoriteDatabaseMenu({ anchor, held = false, title, editable, archived, favorite, viewBlock = false, edited, onClose, onUnfavorite, onRemoveRecent, onCopyLink,
  onDuplicate, onRename, onMove, onArchive, onTrash, onOpenInNewTab, onOpenInSidePeek }: {
  anchor: { x: number; y: number }; title: string; editable: boolean; archived: boolean;
  /** Waiting for the read its rows follow, unseen (useAccessHold). */
  held?: boolean;
  /** A view block, which only shows views (databaseViewBlock): its copy is one press, with no archive. */
  viewBlock?: boolean;
  /** Under its page it may not be a favorite yet: the first line adds it. */
  favorite: boolean;
  /** Who edited it last — with editorId their face and name on a line of their own, as a page's row (RowMenuEditedFoot). */
  edited: { name: string; at?: string; editorId?: string | null } | null;
  onClose(): void; onUnfavorite(): void; onCopyLink(): void;
  /** Taking it off the recent pages; among them only. */
  onRemoveRecent?: () => void; onRename(): void; onMove(anchor: MovePopoverAnchor | null): void;
  /** Its copy, with its rows or without them; under its page only. */
  onDuplicate?: (withoutContent: boolean) => void;
  onArchive?(): void;
  /** Sending it to the trash, which asks first; under its page only. */
  onTrash?: () => void;
  onOpenInNewTab(): void; onOpenInSidePeek(): void;
}) {
  const { t } = useTranslation(["rowMenu", "blockHandle", "pageArchive", "library"]);
  const menuRef = useRef<HTMLDivElement>(null);
  const place = usePopoverPlacement(menuRef, (size, viewport) => placeAtPoint(anchor, size, viewport), [anchor], undefined,
    { kind: "menu", searchKeys: "none", onEscape: onClose, onOutsidePress: onClose });
  // "복제 ›", its two rows open beside it; a view block's "복제" copies at the press.
  const [beside, setBeside] = useState<HTMLElement | null>(null);
  const besideHover = useSubmenuHover(beside ? "duplicate" : null, (_kind, row) => setBeside(row), () => setBeside(null));
  const duplicatesBeside = Boolean(onDuplicate) && !viewBlock;
  const pointer = pageMenuForPointer(touchScreen());
  const keys = (mac: string) => (pointer ? menuKeyHint(mac) : undefined);
  const item = (key: MenuLine, icon: ReactNode, label: string, onClick: () => void, hint?: string) => (
    <NativeActionMenuItem key={key} textValue={label} className={styles.item} data-menu-item data-favorite-database-action={key} role="menuitem" onClick={onClick}>
      {icon}<span>{label}</span>{hint ? <span className={styles.itemHint}>{hint}</span> : null}
    </NativeActionMenuItem>
  );
  return createPortal(
    <>
      <Backdrop under="menu" className={styles.backdrop} style={popoverBackdropStyle(place)} onClick={onClose} />
      <div ref={menuRef} className={`${styles.menu} ${styles.contextMenu}`} data-row-menu-variant="sidebar" data-favorite-database-menu
        style={{ "--menu-x": `${anchor.x}px`, "--menu-y": `${anchor.y}px`, ...(place ? popoverPlacementStyle(place) : {}), ...(held ? accessHeldStyle : {}) } as CSSProperties}
        onClick={(event) => event.stopPropagation()}>
        <div className={styles.sectionLabel}>{t("blockHandle:database.title")}</div>
        <span className={styles.submenuHost} onPointerMove={duplicatesBeside ? besideHover.onPointerMove : undefined}>
        <NativeActionMenu aria-label={t("rowMenu:aria.pageActionsFor", { title })} autoFocus>
          {menuRowsInOrder("row", [
            favorite ? item("favorite", <StarFilled size="regular" aria-hidden="true" />, t("rowMenu:actions.unfavorite"), onUnfavorite)
              : item("favorite", <Star size="regular" aria-hidden="true" />, t("rowMenu:actions.addToFavorites"), onUnfavorite),
            onRemoveRecent ? item("remove-recent", <EyeSlashIcon size="regular" weight="regular" aria-hidden="true" />,
              t("library:selection.removeRecent"), onRemoveRecent) : null,
            item("copy-link", <LinkIcon size="regular" aria-hidden="true" />, t("rowMenu:actions.copyLink"), onCopyLink),
            editable && duplicatesBeside ? <RowMenuSubmenuRow key="duplicate-menu" kind="duplicate" icon={<Copy size="regular" aria-hidden="true" />}
              label={t("rowMenu:actions.duplicate")} value="" open={beside !== null} disabled={false} onOpen={setBeside}
              data={{ "data-favorite-database-action": "duplicate-menu" }} /> : null,
            editable && onDuplicate && viewBlock ? item("duplicate", <Copy size="regular" aria-hidden="true" />, t("rowMenu:actions.duplicate"),
              () => onDuplicate(false), keys("⌘D")) : null,
            editable && pointer ? item("rename", <ComposeIcon size="regular" aria-hidden="true" />, t("rowMenu:actions.rename"), onRename, keys("⌘⇧R")) : null,
            // "옮기기" opens where the menu was, as a page row's does.
            editable ? item("move", <MoveIcon size="regular" aria-hidden="true" />, t("rowMenu:actions.moveTo"), () => {
              const rect = movePopoverAnchorOf(menuRef.current);
              onMove(rect ? { ...rect, top: rect.top - 4, bottom: rect.top - 4 } : null);
            }, keys("⌘⇧P")) : null,
            editable && onArchive && !viewBlock ? item("archive", <ArchiveIcon size="regular" aria-hidden="true" />,
              archived ? t("pageArchive:unarchive") : t("rowMenu:actions.archive"), onArchive) : null,
            editable && onTrash ? item("trash", <Trash size="regular" aria-hidden="true" />, t("rowMenu:actions.moveToTrash"), onTrash) : null,
            pointer ? item("new-tab", <OpenInNew size="regular" aria-hidden="true" />, t("rowMenu:actions.openInNewTab"), onOpenInNewTab, keys("⌘⇧↵")) : null,
            pointer ? item("side-peek", <SidePeekIcon size="regular" aria-hidden="true" />, t("rowMenu:actions.openInSidePeek"), onOpenInSidePeek, keys("⌥Click")) : null,
          ])}
        </NativeActionMenu>
        </span>
        {beside && onDuplicate && duplicatesBeside ? (
          <span className={styles.submenuHost} onKeyDown={keepLayerKeys} onPointerMove={besideHover.hold}>
            <RowMenuBesideSubmenu row={beside} width={275} label={t("rowMenu:actions.duplicate")} onClose={() => setBeside(null)} ownMenu>
              <NativeActionMenu aria-label={t("rowMenu:actions.duplicate")}>
                {/* Its two rows have no icon, each with its key on a pointer's screen, as the page menu's. */}
                {item("duplicate", null, t("rowMenu:actions.duplicateWithContent"), () => onDuplicate(false), keys("⌘D"))}
                {item("duplicate-empty", null, t("rowMenu:actions.duplicateWithoutContent"), () => onDuplicate(true), keys("⌘⇧D"))}
              </NativeActionMenu>
            </RowMenuBesideSubmenu>
          </span>
        ) : null}
        {edited ? <RowMenuEditedFoot name={edited.name} editorId={edited.editorId} at={edited.at} marker="favorite-database-edited" /> : null}
        <MenuGuideRow place="databases" />
      </div>
    </>,
    document.body,
  );
}

import { type CSSProperties, type ReactNode, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { menuRowsInOrder } from "../menuRowsInOrder";
import type { MenuLine } from "@/lib/menuOrder";
import type { DatabaseRowMoveTarget } from "@/components/database/DatabaseRowMenu";
import { DatabaseRowMoveSubmenu } from "@/components/database/DatabaseRowMoveSubmenu";
import { DatabaseRowMovePopover, databaseRowMoveAnchor, type DatabaseRowMoveSubject } from "@/components/database/DatabaseRowMovePopover";
import type { MovePopoverAnchor } from "@/components/movePopoverPlacement";
import type { DatabaseRowMoveTargetSearch } from "@/components/database/useDatabaseRowMoveTargets";
import styles from "@/components/RowMenu.module.css";
import { RowMenuEditedFoot } from "@/components/RowMenuEditedFoot";
import type { PageLastEditVia, EditedFootActivity } from "@/lib/pageEditedActivity";
import { ComposeIcon, Copy, LinkIcon, OpenInNew, SidePeekIcon, Star, StarFilled, Trash } from "@/icons/leafen";
import { placeAtPoint, popoverBackdropStyle, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import { NativeActionMenu, NativeActionMenuItem } from "@/lib/nativeActionMenu";
import { accessHeldStyle } from "@/lib/pageActionAccessContext";
import { menuKeyHint } from "@/lib/menuKeyHint";
import { pageMenuForPointer } from "@/lib/pageReaderChrome";
import { touchScreen } from "@/lib/screenKind";
import type { DimmedRowTip } from "@/lib/dimmedRowTips";
import { Backdrop } from "@/lib/overlayLayer";

/**
 * A view section's row's "삭제, 복제 등…":
 * where its button is, a sidebar page's 265px menu headed "페이지", in its
 * order — copy link; favorite, open in a new tab or the side peek; rename;
 * duplicate, move; trash — over who edited the row last and when. It has no "다음에서
 * 열기", which the database's own row menu has. Its rename, opens and keys
 * are a pointer's screen's alone (pageMenuForPointer).
 */
export function SidebarViewRowMenu({
  anchor,
  busy,
  held = false,
  edited,
  favorite,
  moveTargets,
  readOnly,
  searchMoveTargets,
  title,
  onClose,
  onCopyLink,
  onDuplicate,
  onFavorite,
  onMove,
  onOpenInNewTab,
  onOpenInSidePeek,
 
  moveSubject,
  onMoved,
  onRename,
  onTrash,
  moveTip,
}: {
  anchor: { x: number; y: number };
  busy: boolean;
  /** Waiting for what its rows follow: open and placed as it stands, unseen and out of the pointer's way (useAccessHold). */
  held?: boolean;
  /** Who edited the row last, by name, and when, and its activity; unknown until its page is read. */
  edited: { name: string; at: string; editorId?: string | null; via?: PageLastEditVia; activity?: EditedFootActivity } | null;
  favorite: boolean;
  moveTargets: DatabaseRowMoveTarget[];
  readOnly: boolean;
  searchMoveTargets?: DatabaseRowMoveTargetSearch;
  title: string;
  onClose: () => void;
  onCopyLink: () => void;
  onDuplicate: () => void;
  onFavorite: (favorite: boolean) => void;
  onMove: (target: DatabaseRowMoveTarget) => Promise<void>;
  onOpenInNewTab: () => void;
  onOpenInSidePeek: () => void;
  /** The row's page and data source, which "옮기기" moves through the pages' move popover. */
  moveSubject?: DatabaseRowMoveSubject;
  /** The section reads its rows again once the row moved or came back. */
  onMoved?: () => void;
  onRename: () => void;
  onTrash: () => void;
  /** "옮기기" dimmed without the row page's full access, its reason beside it (usePageMoveTip). */
  moveTip?: DimmedRowTip;
}) {
  const { t } = useTranslation("rowMenu");
  const menuRef = useRef<HTMLDivElement>(null);
  const [moveAt, setMoveAt] = useState<MovePopoverAnchor | null | undefined>(undefined);
  const place = usePopoverPlacement(menuRef, moveAt !== undefined ? null : (size, viewport) => placeAtPoint(anchor, size, viewport), [anchor], undefined,
    { kind: "menu", searchKeys: "none", onEscape: onClose, onOutsidePress: onClose });
  const pointer = pageMenuForPointer(touchScreen());
  const keys = (mac: string) => (pointer ? menuKeyHint(mac) : undefined);
  const menuStyle = {
    "--menu-x": `${anchor.x}px`,
    "--menu-y": `${anchor.y}px`,
    ...(place ? popoverPlacementStyle(place) : {}),
    ...(held ? accessHeldStyle : {}),
  } as CSSProperties;

  const item = (key: MenuLine, icon: ReactNode, label: string, onClick: () => void, hint?: string) => (
    <NativeActionMenuItem key={key} textValue={label} className={styles.item} data-menu-item
      data-sidebar-view-row-action={key} role="menuitem" disabled={busy} onClick={onClick}>
      {icon}
      <span>{label}</span>
      {hint ? <span className={styles.itemHint}>{hint}</span> : null}
    </NativeActionMenuItem>
  );
  if (moveAt !== undefined && moveSubject) {
    return <DatabaseRowMovePopover subject={moveSubject} anchor={moveAt} onClose={onClose} onListChanged={onMoved} />;
  }
  const surface = (
    <>
      <Backdrop under="menu" className={styles.backdrop} style={popoverBackdropStyle(place)} onClick={onClose} />
      <div ref={menuRef} className={`${styles.menu} ${styles.contextMenu}`} style={menuStyle}
        data-row-menu-variant="sidebar" data-sidebar-view-row-menu onClick={(event) => event.stopPropagation()}>
        <div className={styles.sectionLabel}>{t("sections.page")}</div>
        <NativeActionMenu aria-label={t("aria.pageActionsFor", { title })} autoFocus>
        {menuRowsInOrder("row", [
          item("favorite", favorite ? <StarFilled size="regular" aria-hidden="true" /> : <Star size="regular" aria-hidden="true" />,
            favorite ? t("actions.removeFromFavorites") : t("actions.addToFavorites"), () => onFavorite(!favorite)),
          item("copy-link", <LinkIcon size="regular" aria-hidden="true" />, t("actions.copyLink"), onCopyLink),
          readOnly ? null : item("duplicate", <Copy size="regular" aria-hidden="true" />, t("actions.duplicate"), onDuplicate, keys("⌘D")),
          !readOnly && pointer ? item("rename", <ComposeIcon size="regular" aria-hidden="true" />, t("actions.rename"), onRename, keys("⌘⇧R")) : null,
          readOnly ? null : <DatabaseRowMoveSubmenu key="move" busy={busy} disabled={Boolean(moveTip)} tip={moveTip} hint={keys("⌘⇧P")} moveTargets={moveTargets}
            searchMoveTargets={searchMoveTargets} onMove={onMove}
            onOpen={moveSubject ? () => setMoveAt(databaseRowMoveAnchor(menuRef.current)) : undefined} />,
          readOnly ? null : item("trash", <Trash size="regular" aria-hidden="true" />, t("actions.moveToTrash"), onTrash),
          pointer ? item("new-tab", <OpenInNew size="regular" aria-hidden="true" />, t("actions.openInNewTab"), onOpenInNewTab, keys("⌘⇧↵")) : null,
          pointer ? item("side-peek", <SidePeekIcon size="regular" aria-hidden="true" />, t("actions.openInSidePeek"), onOpenInSidePeek, keys("⌥Click")) : null,
        ])}
        </NativeActionMenu>
        {edited ? <RowMenuEditedFoot name={edited.name} editorId={edited.editorId} via={edited.via} at={edited.at} activity={edited.activity}
          marker="sidebar-view-row-edited" /> : null}
      </div>
    </>
  );
  return createPortal(surface, document.body);
}

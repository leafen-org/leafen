import { NativeActionMenu, NativeActionMenuItem, NativeMenuSeparator } from "@/lib/nativeActionMenu";
import { useSubmenuHover } from "./PageMenu";
import { RowMenuBesideSubmenu, RowMenuSubmenuRow } from "./RowMenuSubmenus";
import { type ReactNode, useState } from "react";
import type { MenuLine } from "@/lib/menuOrder";
import { menuRowsInOrder } from "./menuRowsInOrder";
import { useTranslation } from "react-i18next";
import { ArchiveIcon, ComposeIcon, Copy, EyeSlashIcon, LinkIcon, LogOutIcon, MoveIcon, OpenInNew, RepeatIcon, SidePeekIcon, Star, StarFilled, Trash } from "@/icons/leafen";
import type { Page } from "@/types";
import type { GuestSidebarRows } from "./useGuestRowMenu";
import { RowMenuEditedFoot } from "./RowMenuEditedFoot";
import { RowMenuConvertSubmenu } from "./RowMenuConvertSubmenu";
import type { PageLastEditVia, EditedFootActivity } from "@/lib/pageEditedActivity";
import styles from "./RowMenu.module.css";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { titleWithClosedMentions } from "@/lib/closedMentions";
import { menuKeyHint } from "@/lib/menuKeyHint";
import { keepLayerKeys } from "@/lib/overlayLayer";
import { archivesPages, duplicatesToPrivate, pageMenuForPointer } from "@/lib/pageReaderChrome";
import { touchScreen } from "@/lib/screenKind";
import { type DimmedRowTip, type PageMoveRow, usePageMenuDimmedTips } from "@/lib/dimmedRowTips";
import { useRecentPageRemoval } from "./sidebar/useRecentsRemoval";

/**
 * A sidebar page's own short menu, headed "페이지", its rows in the menus'
 * order (menuOrder's "row") — copy link | favorite, open in a new tab and in
 * side peek (⌥Click) | rename, wiki | duplicate, move | archive, trash — over
 * who edited the page last and when, with the keys
 * Leafen has: ⌘⇧R renames from a page's title and ⌘⇧↵ opens a focused row in
 * a new tab. Its rename, opens and keys are a pointer's screen's alone
 * (pageMenuForPointer). A favorite's row in the
 * favorites lists leaves out duplicate and trash but keeps archive. A row
 * among the recent pages has "최근 항목에서 제거" over archive. Someone who can't edit the
 * page sees only favorite, copy link and the two opens, over a line saying so.
 * A locked page's
 * keeps favorite, copy link, a dimmed trash and the opens; Leafen's archive dims with the trash. A database's is headed
 * "데이터베이스", its "복제 ›" opening "콘텐츠 포함 복제 ⌘D" and "콘텐츠 제외
 * 복제 ⌘⇧D" beside it, with no wiki. A guest's
 * follows the page above as their page menu (useGuestEditsPageAbove): "복제"
 * and a lit trash only under a page above they edit, "옮기기" always dimmed,
 * no archive nor wiki. The
 * page topping what is shared with a guest, and a page heading a member's
 * Shared section, has "나가기" there (useGuestRowMenu). A guest's other
 * rows follow their access (GuestSidebarRows): over none they edit "복제
 * 대상 ›" beside its row, their own workspaces, 220 wide. Anyone's "옮기기" —
 * a member's given edit too — is the page's "⋯"'s, lit or dimmed with the
 * same tip (usePageMoveRow), and "위키로 전환" is anyone's with full access
 * alone (useGuestRowMenu's turnsWiki, which leaves `onWiki` out without it).
 * For an owner of the teamspace the page is in, the row is "전환 ›" instead,
 * its "팀스페이스" and "위키" beside it (RowMenuConvertSubmenu: the teamspace's members and private pages keep
 * "위키로 전환"), with the same keys and pointer as "복제 ›".
 */
export function RowMenuSidebarActions({
  archiveState = "active",
  busy,
  canEdit,
  edited,
  favorite,
  favoritesList = false,
  guest = false,
  guestRows,
  aboveClosed = false,
  sharedHead = false,
  move,
  heldBy = "",
  lockedForMe,
  page,
  onCopyLink,
  onDuplicate,
  onDuplicateWithoutContent,
  onFavorite,
  onLeave,
  onArchive,
  onMove,
  onOpenInNewTab,
  onOpenInSidePeek,
  onRename,
  onTrash,
  onWiki,
  onTeamspace,
  restricted = false,
}: {
  /** "inherited" when the page is archived with an archived parent page, which has no archive item. */
  archiveState?: "active" | "archived" | "inherited";
  busy: boolean;
  canEdit: boolean;
  /** The person's access is known and doesn't let them edit the page. */
  restricted?: boolean;
  /** Who edited the page last, and when, for the menu's foot. */
  edited?: { name: string; at?: string | null; editorId?: string | null; via?: PageLastEditVia; activity?: EditedFootActivity };
  favorite: boolean;
  /** The row is in the favorites, whose menu has no duplicate or trash. */
  favoritesList?: boolean;
  /** The reader is a guest here: no archive of theirs. */
  guest?: boolean;
  /** A guest's rows by their access (useGuestRowMenu). */
  guestRows?: GuestSidebarRows;
  /** The page above isn't theirs to edit, so the page doesn't go to the trash (usePageLeavesAbove). */
  aboveClosed?: boolean;
  /** A member's row heading their Shared section, whose copy goes to their private pages (duplicatesToPrivate). */
  sharedHead?: boolean;
  /** "옮기기" by the rule of every menu of the page (usePageMoveRow); lit when left out. */
  move?: PageMoveRow;
  /** Why the page takes no changes for now, which is why this menu is short. */
  heldBy?: string;
  lockedForMe: boolean;
  page: Page;
  onCopyLink(): void;
  onDuplicate(): void;
  /** A database's copy without its rows. */
  onDuplicateWithoutContent?: () => void;
  onFavorite(): void;
  /** Leaving the page topping what is shared with them, a guest's or a member's (useGuestRowMenu). */
  onLeave?: () => void;
  onArchive?: () => void;
  /** Moving it; a favorite database page's row, which moves in its database, has none here. */
  onMove?: () => void;
  onOpenInNewTab(): void;
  onOpenInSidePeek?: () => void;
  onRename?: () => void;
  /** None at the top of a teamspace a member may not edit in (offersPageTrash). */
  onTrash?: () => void;
  onWiki?: () => void;
  /** Turning it into a teamspace of its own, for an owner of its teamspace (usePageTeamspaceConversion). */
  onTeamspace?: () => void;
}) {
  const { t } = useTranslation(["rowMenu", "topBar", "common", "blockHandle", "library"]);
  // Its copy among the recent pages leaves them (useRecentsRemoval).
  const removeRecent = useRecentPageRemoval(page.id);
  const wikiRoot = page.isWiki && page.wikiRootId === page.id;
  const database = page.kind === "database";
  // A database's "복제 ›" row, its two rows open beside it.
  const [beside, setBeside] = useState<{ kind: string; row: HTMLElement } | null>(null);
  const duplicateRow = beside?.kind === "duplicate" ? beside.row : null;
  const convertRow = beside?.kind === "convert" ? beside.row : null;
  const besideHover = useSubmenuHover(beside?.kind ?? null, (kind, row) => setBeside({ kind, row }), () => setBeside(null));
  // A guest's rows dimmed by their access say why beside them, as the page's "⋯" (usePageMenuDimmedTips).
  const dimmedTips = usePageMenuDimmedTips();
  // A touch screen's menu has no rename, opens nor keys (pageMenuForPointer).
  const pointer = pageMenuForPointer(touchScreen());
  const keys = (mac: string) => (pointer ? menuKeyHint(mac) : undefined);
  const item = (key: MenuLine, icon: ReactNode, label: string, onClick: () => void, hint?: string, disabled = false, tip?: DimmedRowTip) => (
    <NativeActionMenuItem key={key} type="button" className={styles.item} data-menu-item
      data-sidebar-page-action={key} role="menuitem" disabled={busy || disabled} onClick={onClick} {...(disabled ? tip : undefined)}>
      {icon}
      <span>{label}</span>
      {hint ? <span className={styles.itemHint}>{hint}</span> : null}
    </NativeActionMenuItem>
  );
  const divider = <NativeMenuSeparator className={styles.divider} />;
  const rows: ReactNode[] = [
    item("favorite", favorite ? <StarFilled size="regular" aria-hidden="true" /> : <Star size="regular" aria-hidden="true" />,
      favorite ? t("rowMenu:actions.unfavorite") : t("rowMenu:actions.addToFavorites"), onFavorite),
    removeRecent ? item("remove-recent", <EyeSlashIcon size="regular" weight="regular" aria-hidden="true" />, t("library:selection.removeRecent"), removeRecent) : null,
    onLeave ? item("leave", <LogOutIcon size="regular" aria-hidden="true" />, t("rowMenu:actions.leave"), onLeave) : null,
    item("copy-link", <LinkIcon size="regular" aria-hidden="true" />, t("rowMenu:actions.copyLink"), onCopyLink),
    canEdit && !favoritesList && !lockedForMe && (guestRows?.duplicate ?? true)
      ? duplicatesToPrivate(guest, aboveClosed, sharedHead) ? item("duplicate-private", <Copy size="regular" aria-hidden="true" />, t("rowMenu:actions.duplicateToPrivate"), onDuplicate)
        : database && onDuplicateWithoutContent
          ? <RowMenuSubmenuRow key="duplicate-menu" kind="duplicate" icon={<Copy size="regular" aria-hidden="true" />} label={t("rowMenu:actions.duplicate")}
            value="" open={duplicateRow !== null} disabled={busy} onOpen={(row) => setBeside({ kind: "duplicate", row })} data={{ "data-sidebar-page-action": "duplicate-menu" }} />
          : item("duplicate", <Copy size="regular" aria-hidden="true" />, t("rowMenu:actions.duplicate"), onDuplicate, keys("⌘D"))
      : null,
    pointer && onRename && canEdit && !lockedForMe
      ? item("rename", <ComposeIcon size="regular" aria-hidden="true" />, t("rowMenu:actions.rename"), onRename, keys("⌘⇧R"))
      : null,
    canEdit && onMove && !lockedForMe ? item("move", <MoveIcon size="regular" aria-hidden="true" />, t("rowMenu:actions.moveTo"), onMove, keys("⌘⇧P"),
      move ? !move.moves : false, move?.tip) : null,
    canEdit && onArchive && archiveState !== "inherited" && archivesPages(guest)
      ? item("archive", <ArchiveIcon size="regular" aria-hidden="true" />,
        t(archiveState === "archived" ? "rowMenu:actions.unarchive" : "rowMenu:actions.archive"), onArchive, undefined, lockedForMe)
      : null,
    canEdit && !favoritesList && onTrash
      ? item("trash", <Trash size="regular" aria-hidden="true" />, t("rowMenu:actions.moveToTrash"), onTrash, undefined, lockedForMe || aboveClosed || (guestRows ? !guestRows.trash : false),
        lockedForMe ? undefined : dimmedTips.trash)
      : null,
    // Undoing a wiki asks over the closed menu (confirmWikiUndo).
    onWiki && canEdit && !lockedForMe && !database ? onTeamspace
      ? <RowMenuSubmenuRow key="convert-menu" kind="convert" icon={<RepeatIcon size="regular" aria-hidden="true" />} label={t("blockHandle:menu.turnInto")}
        value="" open={convertRow !== null} disabled={busy} onOpen={(row) => setBeside({ kind: "convert", row })} data={{ "data-sidebar-page-action": "convert-menu" }} />
      : item("wiki", <RepeatIcon size="regular" aria-hidden="true" />, wikiRoot ? t("topBar:undoWiki") : t("topBar:turnIntoWiki"), onWiki) : null,
    pointer ? item("new-tab", <OpenInNew size="regular" aria-hidden="true" />, t("rowMenu:actions.openInNewTab"), onOpenInNewTab, keys("⌘⇧↵")) : null,
    pointer && onOpenInSidePeek
      ? item("side-peek", <SidePeekIcon size="regular" aria-hidden="true" />, t("rowMenu:actions.openInSidePeek"), onOpenInSidePeek, keys("⌥Click"))
      : null,
  ];
  return (
    <>
      <div className={styles.sectionLabel}>{database ? t("blockHandle:database.title") : t("rowMenu:sections.page")}</div>
      {heldBy ? <div className={styles.submenuNote} data-row-menu-held>{heldBy}</div> : null}
      <span className={styles.submenuHost} onPointerMove={database || onTeamspace ? besideHover.onPointerMove : undefined}>
      <NativeActionMenu aria-label={t("rowMenu:aria.pageActionsFor", { title: titleWithClosedMentions(page.title, page.titleSpans) || untitledPageDisplayTitle(page) })} autoFocus>
      {menuRowsInOrder("row", rows)}
      </NativeActionMenu>
      </span>
      {duplicateRow && onDuplicateWithoutContent ? (
        <span className={styles.submenuHost} onKeyDown={keepLayerKeys} onPointerMove={besideHover.hold}>
          <RowMenuBesideSubmenu row={duplicateRow} width={275} label={t("rowMenu:actions.duplicate")} onClose={() => setBeside(null)} ownMenu>
            <NativeActionMenu aria-label={t("rowMenu:actions.duplicate")}>
              {/* Its two rows have no icon, each with its key on a pointer's screen, as the page menu's. */}
              {item("duplicate", null, t("rowMenu:actions.duplicateWithContent"), onDuplicate, keys("⌘D"))}
              {item("duplicate-empty", null, t("rowMenu:actions.duplicateWithoutContent"), onDuplicateWithoutContent, keys("⌘⇧D"))}
            </NativeActionMenu>
          </RowMenuBesideSubmenu>
        </span>
      ) : null}
      {convertRow && onTeamspace && onWiki ? <RowMenuConvertSubmenu row={convertRow} busy={busy} hold={besideHover.hold}
        wikiLabel={wikiRoot ? t("topBar:undoWiki") : t("rowMenu:convert.wiki")} onTeamspace={onTeamspace} onWiki={onWiki} onClose={() => setBeside(null)} /> : null}
      {restricted && (guestRows?.restrictedFoot ?? true) ? (
        <>
          {divider}
          <div className={styles.menuFoot} data-sidebar-page-restricted="">{t("rowMenu:meta.cannotEdit")}</div>
        </>
      ) : canEdit && edited ? <RowMenuEditedFoot name={edited.name} editorId={edited.editorId} via={edited.via} at={edited.at} activity={edited.activity}
        marker="sidebar-page-edited" /> : null}
    </>
  );
}

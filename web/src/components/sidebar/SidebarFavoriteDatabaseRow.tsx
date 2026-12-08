import { useEffect, useId, useMemo, useRef, useState, type MouseEvent } from "react";
import { useTranslation } from "react-i18next";
import { PageIconGlyph } from "@/components/page/PageIcon";
import { PageRenamePopover, renamePopoverAt, renamePopoverAtPoint } from "@/components/page/PageRenamePopover";
import type { MovePopoverAnchor } from "@/components/movePopoverPlacement";
import { inlineDatabaseViews } from "@/components/editor/InlineDatabaseBlock";
import { DotsHorizontal, Plus, SidebarChevronRight } from "@/icons/leafen";
import { copyText } from "@/lib/copyText";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { ownWords } from "@/lib/textDirection";
import { addressToCopy } from "@/lib/databasePageLink";
import { chosenDatabaseView, readDatabaseViewChoice } from "@/lib/databaseViewChoice";
import { addInlineDatabaseRow } from "@/lib/fullPageDatabase";
import { holdTypingWhile, requestPageTitleFocus } from "@/lib/pageTitleFocus";
import { inlineDatabaseFullPageHref } from "@/lib/inlineDatabaseFullPage";
import { TitleWithCustomEmoji } from "@/components/page/TitleWithCustomEmoji";
import { ArchivedRowMark } from "@/components/page/ArchivedRowMark";
import { readPageBlockLastEdit } from "@/lib/pageHistoryService";
import { pageHref } from "@/lib/navigation";
import { useAccessHold, usePageActionAccess } from "@/lib/pageActionAccessContext";
import { inlineDatabasePeekHref, newPagePeekHref } from "@/lib/pagePeek";
import { markFreshPage } from "@/components/page/freshPages";
import { useOptionalProductToast } from "@/lib/productToast";
import { pushRoute } from "@/lib/router";
import type { Session } from "@/types";
import { useProductPages } from "@/components/product/productPagesContext";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import type { DatabaseFavoriteProjection } from "@/workspaceMembershipWire.generated";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { treeMenuPoint } from "./pageTreeModel";
import { focusRowAfterRename, onRowContextMenu } from "./sidebarRowPress";
import { onTreeRowKeyDown } from "./pageTreeDom";
import { usePageTreeRowContext } from "./pageTreeContext";
import { usePageTreeSelection } from "./pageTreeRowStore";
import { styles as treeStyles } from "./sidebarStyles";
import { treeRowIndent } from "./pageTreeIndent";
import { SidebarViewRows } from "./SidebarViewRows";
import { addFailedNotice } from "./addFailedNotice";
import { FavoriteDatabaseMenu } from "./SidebarDatabaseMenu";
import { chooseDatabaseBlock } from "./sidebarDatabaseBlock";
import { InlineDatabaseMoveDialog, useInlineDatabaseChanges, type InlineDatabaseRowData } from "./useInlineDatabaseChanges";
import { archivesPages, useWorkspaceGuest } from "@/lib/pageReaderChrome";

/**
 * An inline database among favorites, under its page and among the recent
 * pages once opened alone (SidebarRecentsSection), as Notion's (seen 2026-10-11): its
 * table glyph turns into ">" under the pointer, which lists its views, and
 * "⋯" opens its menu headed "데이터베이스" (FavoriteDatabaseMenu) — under its
 * page, duplicating it and sending it to the trash too — which chooses its
 * block on the page open beside. Its page is read,
 * without its databases' rows, only once it is opened or its menu is (a page
 * of 5,000 rows took its 51 windows, some 7 seconds on a NAS-class server,
 * to list two views). It shows its database's icon, which
 * the rename popover's icon button changes, as Notion's (seen 2026-10-21).
 * Its name and icon, and what its menu changes, go as a list's row of it
 * takes them (useInlineDatabaseChanges), the library's too. Opened
 * alone, each of its rows is lit as the open page's row is, its page's not
 * (sidebarOpenRowId).
 */
export function SidebarFavoriteDatabaseRow({ database, session, depth = 0, onRemoveRecent, archivedShown = false }: {
  database: InlineDatabaseRowData;
  session: Session;
  /**
   * Under a page's copy among the recent pages, where it stays once archived,
   * faded with the archive box, as Notion's (seen 2026-12-08 in Chrome, two
   * tabs at different times), though its page's tree leaves it out.
   */
  archivedShown?: boolean;
  /** Its copy among the recent pages, one the reader opened alone, which "최근 항목에서 제거" takes off (SidebarRecentsSection). */
  onRemoveRecent?: () => void;
  /**
   * Under its page in the tree, a level further in than the page (seen
   * 2026-11-02, Notion's 30px row with the table glyph); among favorites,
   * at the top level.
   */
  depth?: number;
}) {
  const productPages = useProductPages();
  const setFavorite = productPages?.setDatabaseFavorite;
  const { t } = useTranslation(["rowMenu", "blockHandle", "pageTreeItem", "databaseView"]);
  const toast = useOptionalProductToast();
  const { phone } = useSidebarLayout(true);
  const recent = Boolean(onRemoveRecent);
  const { store: treeStore } = usePageTreeRowContext();
  const active = usePageTreeSelection(treeStore, (state) => state.selectedPageId === database.containerId, Object.is);
  // Who may edit the page holding it may add a row to it.
  const access = usePageActionAccess(database.pageId);
  const [expanded, setExpanded] = useState(false);
  const titleId = useId();
  const [menu, setMenu] = useState<{ x: number; y: number; rightPress?: boolean } | null>(null);
  const moreRef = useRef<HTMLButtonElement>(null), rowRef = useRef<HTMLDivElement>(null);
  // A rename a right press's menu opened gives the row the focus back as it closes (focusRowAfterRename).
  const renamePressed = useRef(false);
  const [moving, setMoving] = useState<{ anchor: MovePopoverAnchor | null } | null>(null);
  const [edited, setEdited] = useState<{ name: string; at?: string; editorId?: string } | null>(null);
  // Its views, name and menu need no row of its page's databases (useInlineDatabaseChanges).
  const changes = useInlineDatabaseChanges(session, database, expanded || menu !== null);
  const { holder, graph, block, editable, title, titleSpans, iconPage, tableIcon, shown, renaming, archived, viewBlock } = changes;
  const views = graph && block ? inlineDatabaseViews(graph, block).views : [];
  // A guest archives no database (archivesPages): its menu offers no "보관".
  const archives = archivesPages(useWorkspaceGuest(database.workspaceId));
  // Its menu's rows follow that read, made as it opens, and its foot the last edit read after it: it shows once they are in (useAccessHold).
  const menuHeld = useAccessHold(menu ? database.pageId : null, holder.status === "loading" || (editable && edited === null));
  const rowIndent = treeRowIndent(depth);
  const href = inlineDatabaseFullPageHref(database.pageId, database.containerId);
  // Its foot says who edited the database's block last, as the block's own
  // menu does: "최종 편집 일시" over their face and name, then when, as
  // Notion's (seen 2026-11-30 in two tabs).
  useEffect(() => {
    if (!menu || !editable) return undefined;
    const controller = new AbortController();
    readPageBlockLastEdit(session, database.pageId, [database.containerId], controller.signal).then((edit) => setEdited({
      name: edit.editorName ?? "", editorId: edit.editorId, at: edit.editedAt ? new Date(edit.editedAt).toISOString() : undefined,
    }), () => setEdited(null));
    return () => controller.abort();
  }, [menu, editable, session, database.pageId, database.containerId]);
  // Its menu, open, chooses its block on the page open beside, still chosen once it closes (chooseDatabaseBlock).
  const menuOpen = menu !== null;
  useEffect(() => { if (menuOpen) chooseDatabaseBlock(database.pageId, database.containerId); }, [menuOpen, database.pageId, database.containerId]);
  // "+" adds a row at its end and opens it over the page open, as Notion's
  // (seen 2026-11-02); a phone opens it as the page, as a page row's "+" does.
  function addRow(event: MouseEvent) {
    event.stopPropagation();
    void holdTypingWhile(() => addInlineDatabaseRow(session, database.pageId, database.containerId, database.workspaceId).then(
      // Its center peek offers where it goes, and closed untouched it goes (RowPeekAddTo).
      (rowId) => {
        requestPageTitleFocus(rowId);
        if (!phone) markFreshPage(rowId);
        pushRoute(phone ? pageHref(rowId) : newPagePeekHref(rowId));
      },
      (error: unknown) => toast?.notify(...addFailedNotice(error, t("databaseView:toast.couldntSaveChanges"))),
    ));
  }
  function endRename() {
    if (renamePressed.current) focusRowAfterRename(rowRef.current);
    changes.endRename();
  }
  // The view it opens at for this person, which its link and its peek's address name.
  const openingViewId = () => (block && chosenDatabaseView(views, session.user.id, block.id, block.content.viewId)?.id)
    ?? readDatabaseViewChoice(session.user.id, database.containerId) ?? undefined;
  // Archived, it leaves its page's tree and the favorites from the press, its
  // copy among the recent pages faded with the archive box (ArchivedRowMark).
  if (archived && !recent && !archivedShown) return null;
  return (
    <>
      <div ref={rowRef} className={`${treeStyles.treeRow} ${active ? treeStyles.treeRowActive : ""}`} role="treeitem" aria-level={depth + 1}
        aria-expanded={expanded} aria-current={active ? "page" : undefined} aria-selected={active}
        data-favorite-database={depth === 0 && !recent ? database.containerId : undefined} data-recent-database={recent ? database.containerId : undefined}
        data-tree-database={database.containerId} data-hover-leading="chevron"
        style={{ paddingInlineStart: rowIndent }} tabIndex={0} onMouseEnter={access.approach} onFocus={access.approach}
        onContextMenu={(event) => onRowContextMenu(event, setMenu)}
        onClick={(event) => {
          if (renaming === null) {
            if (event.metaKey ||
              event.ctrlKey) window.open(href, "_blank",
                "noopener"); else pushRoute(event.altKey ?
                  inlineDatabasePeekHref(database.pageId, database.containerId, "side", openingViewId()) : href);
          }
        }}
        onKeyDown={(event) => onTreeRowKeyDown(event, {
          open: (newTab) => (newTab ? window.open(href, "_blank", "noopener") : pushRoute(href)),
          expanded, setExpanded, menu: () => moreRef.current?.click(),
        })}>
        <span className={treeStyles.treeLeading} data-tree-leading="true">
          <button type="button" className={`${treeStyles.disclosure} ${expanded ? treeStyles.disclosureOpen : ""}`}
            aria-label={t(expanded ? "pageTreeItem:hideInside" : "pageTreeItem:showInside")} aria-describedby={titleId}
            aria-expanded={expanded} data-tree-disclosure="true"
            onClick={(event) => { event.stopPropagation(); setExpanded(!expanded); }}>
            <SidebarChevronRight size="micro" />
          </button>
          <span className={treeStyles.treeIcon} data-tree-icon="true"
            data-tree-emoji={iconPage.iconType === "emoji" && iconPage.icon ? "true" : undefined}><PageIconGlyph page={iconPage} size={18} fallback={tableIcon} /></span>
        </span>
        <span id={titleId} className={treeStyles.treeTitle} data-tree-title="true" data-archived={archived ? "" : undefined} {...ownWords("words", shown)}>
          <TitleWithCustomEmoji text={shown} named={{ title, titleSpans }} workspaceId={database.workspaceId} /></span>
        {archived ? <ArchivedRowMark className={treeStyles.treeArchive} place="tree" /> : null}
        <span className={treeStyles.treeActions}>
          {access.canEdit ? (
            <button type="button" className={treeStyles.iconBtn} title={t("pageTreeItem:addInsideTitle")}
              aria-label={t("pageTreeItem:addInside", { title: shown })} data-tree-database-add onClick={addRow}><Plus size="small" /></button>
          ) : null}
          <button ref={moreRef} type="button" className={treeStyles.iconBtn} aria-label={t("pageTreeItem:openActions", { title: shown })}
            onClick={(event) => { event.stopPropagation(); setMenu(treeMenuPoint(event)); }}>
            <DotsHorizontal size="small" />
          </button>
        </span>
      </div>
      {expanded ? <SidebarViewRows views={views} depth={depth} marker="data-favorite-database-view"
        database={block && { blockId: block.id, userId: session.user.id, savedViewId: block.content.viewId }}
        href={(viewId) => inlineDatabaseFullPageHref(database.pageId, database.containerId, viewId)} /> : null}
      {renaming ? <PageRenamePopover {...changes.renamePopover()} at={renaming} onClose={endRename} /> : null}
      {menu ? (
        <FavoriteDatabaseMenu anchor={menu} held={menuHeld} title={shown} editable={editable} archived={block?.content.archived === true} favorite={database.favorite}
          viewBlock={viewBlock} edited={editable ? edited : null}
          onClose={() => setMenu(null)}
          onUnfavorite={() => {
            setMenu(null);
            void setFavorite?.(database, !database.favorite).catch((error: unknown) => toast?.notify(heldRefusalReason(error) || t("rowMenu:toast.couldntUpdateFavorites"), "error"));
          }}
          onCopyLink={() => {
            setMenu(null);
            // It names the view the address names, else the one it opens at for this person (addressToCopy).
            void copyText(addressToCopy(database.containerId, openingViewId() ?? null)).then((ok) => toast?.notify(ok ? t("blockHandle:database.copiedLink") : t("blockHandle:notifications.couldNotCopyLink"), ok ? "success" : "error"));
          }}
          onRename={() => {
            setMenu(null);
            renamePressed.current = menu.rightPress === true;
            changes.startRename(menu.rightPress ? renamePopoverAtPoint(menu) : renamePopoverAt(moreRef.current) ?? { top: 16, left: 12 });
          }}
          onRemoveRecent={onRemoveRecent ? () => { setMenu(null); onRemoveRecent(); } : undefined}
          onDuplicate={depth > 0 || recent ? (withoutContent) => { setMenu(null); changes.duplicate(withoutContent); } : undefined}
          onMove={(anchor) => { setMenu(null); setMoving({ anchor }); }}
          onArchive={archives ? () => { setMenu(null); changes.archive(block?.content.archived !== true); } : undefined}
          onTrash={depth > 0 || recent ? () => { setMenu(null); void changes.trash(); } : undefined}
          onOpenInNewTab={() => { setMenu(null); window.open(href, "_blank", "noopener,noreferrer"); }}
          onOpenInSidePeek={() => { setMenu(null); pushRoute(inlineDatabasePeekHref(database.pageId, database.containerId, "side", openingViewId())); }} />
      ) : null}
      {moving ? <InlineDatabaseMoveDialog database={database} session={session} anchor={moving.anchor} onClose={() => setMoving(null)} /> : null}
    </>
  );
}

/**
 * The databases a page's body holds that the reader keeps among favorites in
 * the workspace, as the sidebar's favorites list them: an archived one
 * leaves them, as Notion's (seen 2026-12-08 in Chrome, two tabs at different
 * times: a favorite archived from the library left the section, which went
 * with its last row). Its row hides from the press (SidebarFavoriteDatabaseRow).
 */
export function useFavoriteDatabasesShown(favorites: readonly DatabaseFavoriteProjection[], workspaceId: string | null) {
  const listed = useProductPagesSelect((pages) => pages?.inlineDatabases);
  return useMemo(() => {
    const archived = new Set((listed ?? []).flatMap((database) => (database.archived ? [database.containerId] : [])));
    return favorites.filter((database) => database.favorite && database.workspaceId === workspaceId && !archived.has(database.containerId));
  }, [favorites, listed, workspaceId]);
}

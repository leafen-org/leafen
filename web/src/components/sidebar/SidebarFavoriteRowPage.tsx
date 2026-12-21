import { Suspense, useEffect, useId, useMemo, useRef, useState, type CSSProperties } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import styles from "@/components/RowMenu.module.css";
import { RowMenuSidebarActions } from "@/components/RowMenuSidebarActions";
import type { GuestSidebarRows } from "@/components/useGuestRowMenu";
import { movePopoverAnchorOf, type MovePopoverAnchor } from "@/components/movePopoverPlacement";
import { PageIconGlyph } from "@/components/page/PageIcon";
import { PageRenamePopover, renamePopoverAt, renamePopoverAtPoint } from "@/components/page/PageRenamePopover";
import { movePageIntoDatabase, readDatabaseRowPage, setDatabaseRowPageFavorite } from "@/databaseRowPageApi";
import type { DatabaseRowPageSnapshot, DatabaseRowPageValue } from "@/databaseRowPageWire.generated";
import { DotsHorizontal, Plus, SidebarChevronRight } from "@/icons/leafen";
import { copyText } from "@/lib/copyText";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { createDatabaseRowPageService } from "@/lib/databaseRowPageService";
import { lazyScreen } from "@/lib/lazyScreen";
import { useOpenPageGraphStore } from "@/lib/pageGraphStore";
import { holdRowsGone, holdRowsShown, rowsDrawn, rowsHolderPage, withRowsArchived, withRowsAsDrawn, writeRowPage } from "@/lib/rowsShownAtPress";
import { keepPageBlockHaloUntilPress, showPageBlockHalo } from "@/lib/pageBlockHalo";
import { archivesPages } from "@/lib/pageReaderChrome";
import { type PageMoveRow, usePageMoveRow } from "@/lib/dimmedRowTips";
import { sendRowValues } from "@/lib/rowValuesKept";
import { rowTitleKept } from "@/lib/typedDraftSender";
import { renameShowing, rowNameShown } from "@/lib/renameShownAtPress";
import { dropTypedPageTitle, knownPageName, showTypedPageTitle, usePageName, usePageNames } from "@/lib/pageNames";
import { newId } from "@/lib/ids";
import { holdPageThroughMove } from "@/lib/pageBecomingRow";
import { holdTypingWhile, requestPageTitleFocus } from "@/lib/pageTitleFocus";
import { noteChangeStep, renameStep, takeNoticedBack } from "@/components/editor/pageChangeSteps";
import { openPagePeek } from "@/lib/pagePeek";
import { personName } from "@/lib/peopleDirectory";
import { placeAtPoint, popoverBackdropStyle, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import { useOptionalProductToast } from "@/lib/productToast";
import { pushRoute } from "@/lib/router";
import { serverUrl } from "@/lib/serverOrigin";
import type { Page, Session } from "@/types";
import type { TextSpan } from "@/lib/types";
import { sameTitle } from "@/lib/titleMerge";
import { libraryRowHref, libraryRowLink, libraryRowPage } from "@/components/library/libraryModel";
import { useLibraryPages } from "@/components/library/useLibraryData";
import { PageTreeItem } from "./PageTreeItem";
import { TitleWithCustomEmoji } from "@/components/page/TitleWithCustomEmoji";
import { usePageTreeContext } from "./pageTreeContext";
import { childTreePages, treeMenuPoint } from "./pageTreeModel";
import { focusRowAfterRename, onRowContextMenu } from "./sidebarRowPress";
import { onTreeRowKeyDown } from "./pageTreeDom";
import { treeEmptyChildrenIndent, treeRowIndent } from "./pageTreeIndent";
import { styles as treeStyles } from "./sidebarStyles";
import { pageMapOf } from "@/lib/pageIndex";
import { isPeopleDatabasePage, rememberPeopleDatabasePage } from "@/lib/peopleDatabasePage";
import { ownWords } from "@/lib/textDirection";
import { SidebarFavoritePeopleRow } from "./SidebarFavoritePeopleRow";
import { addFailedNotice } from "./addFailedNotice";
import { Backdrop } from "@/lib/overlayLayer";

const MoveToDialog = lazyScreen(() => (
  import("@/components/MoveToDialog").then(({ MoveToDialog: Dialog }) => ({ default: Dialog }))
), { typedOnOpen: true });

/**
 * The pages among favorites, or shared with the reader, that the sidebar's
 * page list doesn't hold — a database's rows and templates — with what the
 * library reads of them, in the order given.
 */
export function useRowPagesOutsideList(session: Session, workspaceId: string | null, pageIds: readonly string[], pages: readonly Page[]) {
  const unlisted = useMemo(() => {
    const known = pageMapOf(pages);
    return pageIds.filter((id) => !known.has(id));
  }, [pageIds, pages]);
  const details = useLibraryPages(session, workspaceId ?? "", workspaceId ? unlisted : []);
  const rows = workspaceId ? unlisted.flatMap((id) => {
    const detail = details.pages.get(id);
    const page = detail ? libraryRowPage(detail, workspaceId) : null;
    return page && detail ? [{ page, template: Boolean(detail.row?.template), href: libraryRowHref(detail), link: libraryRowLink(detail), person: detail.row?.person }] : [];
  }) : [];
  // People among them opens beside a page by its page's address (peoplePeekHref), reloaded too.
  const people = rows.find(({ page }) => isPeopleDatabasePage(page))?.page.id ?? "";
  useEffect(() => { rememberPeopleDatabasePage(people); }, [people]);
  return rows;
}

/**
 * A database's row or template among favorites: a page's row — its icon, turning "›"
 * under the pointer to show the pages inside it ("하위 페이지 없음" with
 * none), "+" to add one there and "⋯"; pressing it opens the row full in
 * its database, or the template in its window. Its "⋯" is a favorite page's
 * menu: 즐겨찾기 해제, copy link, rename, move — the pages' "옮기기" popover
 * where the menu was, moving the row as its database's menu does — archive,
 * open in a new tab or a side peek,
 * and who edited it last. It opens where the
 * library's would (libraryRowHref) — a People row as its person's profile,
 * in a peek too — and its link is copied as the library's (libraryRowLink).
 * A database's page shared with the reader on its own heads their shared
 * pages so (bootstrap_shared_database_pages.go), its menu's star saying
 * whether it is among their favorites. A guest's has no "+" and a dimmed
 * "옮기기", as their other rows (PageTreeItem, useGuestRowMenu).
 */
export function SidebarFavoriteRowPage(props: {
  page: Page; template: boolean; href: string; link: string; person?: string; session: Session;
  /** Listed among the shared pages, whether it is a favorite too; among favorites when unset. */
  sharedFavorite?: boolean;
}) {
  // People's own database lists as People (isPeopleDatabasePage).
  return isPeopleDatabasePage(props.page) ? <SidebarFavoritePeopleRow page={props.page} link={props.link} session={props.session} />
    : <FavoriteRowPage {...props} />;
}

function FavoriteRowPage({ page, template, href, link, person, session, sharedFavorite }: {
  page: Page; template: boolean; href: string; link: string; person?: string; session: Session; sharedFavorite?: boolean;
}) {
  const pageNames = usePageNames();
  const { t } = useTranslation(["rowMenu", "pageTreeItem", "sidebar", "databaseView", "pageArchive"]);
  const toast = useOptionalProductToast();
  const { pages, expandedPageIds, setPageExpanded, onCreateSubpage, onOpenPage, onPageChange, onStatus, canCreateRoot } = usePageTreeContext();
  // Among the shared pages it may not be a favorite; a guest makes no page there (canCreateRoot).
  const shared = sharedFavorite !== undefined, favorite = shared ? sharedFavorite : true, guest = !canCreateRoot;
  const [menu, setMenu] = useState<{ x: number; y: number; rightPress?: boolean } | null>(null);
  const [renameAt, setRenameAt] = useState<{ top: number; left: number } | null>(null);
  const [moveAt, setMoveAt] = useState<MovePopoverAnchor | null | undefined>(undefined);
  const rowService = useMemo(() => createDatabaseRowPageService(session, () => {}), [session]);
  // Moved, the row leaves the open page's databases at the press (DatabaseRowMovePopover's way).
  const store = useOpenPageGraphStore();
  const [snapshot, setSnapshot] = useState<DatabaseRowPageSnapshot | null>(null);
  // The page whose changes its archive is kept among (sendRowArchive): its database's, the same one for the ⌘Z after it.
  const holder = useRef<string | null>(null);
  // Which opening of the menu the snapshot was read for: an earlier one's edit and time are not shown again.
  const openings = useRef(0), [readFor, setReadFor] = useState(0);
  const moreRef = useRef<HTMLButtonElement>(null), rowRef = useRef<HTMLDivElement>(null);
  // A rename a right press's menu opened gives the row the focus back as it closes (focusRowAfterRename).
  const renamePressed = useRef(false);
  // The rename open now, one step of the history once closed.
  const renameSteps = useRef<ReturnType<typeof renameStep<RowName>> | null>(null);
  // A name being typed in its rename popover shows here as it is typed (lib/renameShownAtPress.ts).
  const title = usePageName(page);
  const expansionKey = `${shared ? "shared" : "favorite"}:${page.id}`;
  const expanded = expandedPageIds.has(expansionKey);
  const titleId = useId();
  const children = childTreePages(pages, page.id);
  const canEdit = snapshot ? snapshot.accessRole === "edit" || snapshot.accessRole === "full_access" : false;
  // Open, the menu washes the row where a table on the page open beside
  // shows it, the wash left on as it closes (keepPageBlockHaloUntilPress).
  const menuOpen = menu !== null;
  useEffect(() => {
    if (!menuOpen) return undefined;
    showPageBlockHalo(page.id);
    return () => keepPageBlockHaloUntilPress(page.id);
  }, [menuOpen, page.id]);
  // The menu reads the row as it opens: whether the person may change it, and who edited it last — the foot
  // waiting for this opening's read, as on the first, not showing the last opening's edit and time meanwhile.
  async function openMenu(at: { x: number; y: number; rightPress?: boolean }) {
    const opening = ++openings.current;
    setMenu(at);
    try { setSnapshot(await readDatabaseRowPage(session, page.id, { limit: 1 })); } catch { setSnapshot(null); }
    if (openings.current === opening) setReadFor(opening);
  }
  // "보관" shows the row archived at the press on the page open beside, as
  // the row's own menu does, says so at once — its "보관 취소" waiting for the
  // write — and goes back, the notice with it, if the server refuses.
  function setArchived(archived: boolean) {
    setMenu(null);
    noteChangeStep(page.id, writeArchived(archived), (forward) => writeArchived(forward ? archived : !archived, false), { shown: true, ...(archived ? { notice: "archive" } : {}) });
  }
  function writeArchived(archived: boolean, saying = true): Promise<boolean> {
    const drawn = rowsDrawn(store, [page.id]), release = holdRowsShown(store, withRowsArchived(new Set([page.id]), archived, session.user.id), withRowsAsDrawn(drawn));
    holder.current ??= snapshot?.row.containerPageId || rowsHolderPage(store, drawn) || page.id;
    const writing = writeRowPage(session, page.id, archived ? "archive" : "unarchive", { pageId: holder.current }), said = t("rowMenu:toast.archivedPage");
    if (archived && saying) toast?.notify(said, "default", { label: t("pageArchive:unarchive"),
      onClick: () => { void writing.then(() => takeNoticedBack("archive", page.id, () => writeArchived(false)), () => undefined); } });
    return writing.then((sent) => {
      release(sent === "kept" ? "kept" : false);
      setSnapshot(null);
      return true;
    }, (error: unknown) => {
      release(true);
      if (archived) toast?.dismissMessage(said);
      toast?.notify(heldRefusalReason(error) || t(archived ? "rowMenu:toast.couldntArchivePage" : "rowMenu:toast.couldntUnarchivePage"), "error");
      return false;
    });
  }
  async function toggleFavorite() {
    setMenu(null);
    try {
      const current = snapshot ?? await readDatabaseRowPage(session, page.id, { limit: 1 });
      await setDatabaseRowPageFavorite(session, page.id, { favorite: !favorite, expectedAuthorityRevision: current.row.authorityRevision });
    } catch (error) {
      toast?.notify(heldRefusalReason(error) || t("rowMenu:toast.couldntUpdateFavorites"), "error");
    }
  }
  // A rename keeps the mentions its box still holds, written with the title,
  // kept in the outbox behind the row's other changes (rowValuesKept.ts).
  async function writeName(next: string, spans?: readonly TextSpan[]) {
    const titleProperty = snapshot?.properties.find((property) => property.type === "title");
    if (!titleProperty) return false;
    try {
      await sendRowValues(session, page.id, { values: { [titleProperty.id]: { type: "title", value: next, ...(spans ? { spans: spans as DatabaseRowPageValue["spans"] } : {}) } } },
        snapshot?.row.containerPageId);
      return true;
    } catch (error) {
      toast?.notify(heldRefusalReason(error) || t("databaseView:toast.couldntSaveChanges"), "error");
      return false;
    }
  }
  // Kept on the device at each key, as the row's title field keeps it, while the row's page is read (lib/typedDraftSender.ts).
  const titleProperty = snapshot?.properties.find((property) => property.type === "title"), titleHost = snapshot?.row.containerPageId;
  const titleKept = titleProperty && titleHost ? rowTitleKept(page.id, titleProperty.id, titleHost) : undefined;
  // Each key's name shows at once — here, wherever the row page is named,
  // and the row on the open page — saved once the typing stops; refused, it
  // goes back (lib/renameShownAtPress.ts).
  const rowShowing = useRef<ReturnType<typeof renameShowing> | null>(null);
  function showName(next: string, spans?: TextSpan[]) {
    showTypedPageTitle(page.id, next, page.title);
    const shown = rowNameShown(store, page.id, next, spans);
    rowShowing.current ??= renameShowing(store, () => shown.settled);
    rowShowing.current.show(shown.changes);
  }
  function rename(next: string, spans?: TextSpan[]) {
    if (next === page.title && !spans) return;
    const saving = writeName(next, spans);
    rowShowing.current?.saving(rowNameShown(store, page.id, next, spans).changes,
      saving.then((written) => { if (!written) throw new Error("refused"); }));
    void saving.then((written) => { if (!written) dropTypedPageTitle(page.id); });
    renameSteps.current?.saved({ title: next, titleSpans: spans ?? [] }, saving);
  }
  // A step of ⌘Z shows the name it gives at once too, through a showing of its own.
  function renameAgain({ title: next, titleSpans: spans }: RowName) {
    showTypedPageTitle(page.id, next, knownPageName(page.id)?.title ?? page.title);
    const shown = rowNameShown(store, page.id, next, spans), by = renameShowing(store, () => shown.settled), saving = writeName(next, spans);
    by.show(shown.changes);
    by.saving(shown.changes, saving.then((written) => { if (!written) throw new Error("refused"); }));
    void saving.then((written) => { if (!written) dropTypedPageTitle(page.id); });
    return saving;
  }
  // "+" puts a page inside the row's page, as a page's row does, and opens it
  // at its title, taking what is typed meanwhile.
  async function addInside() {
    await holdTypingWhile(async () => {
      try {
        const created = await onCreateSubpage(page.id, page.workspaceId);
        if (!created) return;
        onPageChange(created);
        setPageExpanded(expansionKey, true);
        requestPageTitleFocus(created.id);
        onOpenPage(created, false);
      } catch (error) {
        toast?.notify(...addFailedNotice(error, t("sidebar:couldntCreatePage")));
      }
    });
  }
  return (
    <>
      <div ref={rowRef} className={treeStyles.treeRow} role="treeitem" aria-level={1} aria-expanded={expanded} data-favorite-row-page={page.id}
        data-hover-leading="chevron" data-has-children={children.length > 0} style={{ paddingInlineStart: treeRowIndent(0) }} tabIndex={0}
        onContextMenu={(event) => onRowContextMenu(event, (at) => void openMenu(at))}
        onClick={(event) => {
          if (event.altKey) openPagePeek(person || page.id);
          else if (event.metaKey || event.ctrlKey) window.open(href, "_blank", "noopener");
          else pushRoute(href);
        }}
        onKeyDown={(event) => onTreeRowKeyDown(event, {
          open: (newTab) => (newTab ? window.open(href, "_blank", "noopener") : pushRoute(href)),
          expanded, setExpanded: (next) => setPageExpanded(expansionKey, next), menu: () => moreRef.current?.click(),
        })}>
        <span className={treeStyles.treeLeading} data-tree-leading="true">
          <button type="button" className={`${treeStyles.disclosure} ${expanded ? treeStyles.disclosureOpen : ""}`}
            aria-label={t(expanded ? "pageTreeItem:hideInside" : "pageTreeItem:showInside")} aria-describedby={titleId}
            aria-expanded={expanded} data-tree-disclosure="true"
            onClick={(event) => { event.stopPropagation(); setPageExpanded(expansionKey, !expanded); }}>
            <SidebarChevronRight size="micro" />
          </button>
          <span className={treeStyles.treeIcon} data-tree-icon="true"
            data-tree-emoji={page.iconType === "emoji" && page.icon ? "true" : undefined}><PageIconGlyph page={page} size={18} fallback="file" /></span>
        </span>
        <span id={titleId} className={treeStyles.treeTitle} data-tree-title="true" {...ownWords("words", title)}><TitleWithCustomEmoji text={title} named={page} workspaceId={page.workspaceId} /></span>
        <span className={treeStyles.treeActions}>
          {template || guest ? null : (
            <button type="button" className={treeStyles.iconBtn} title={t("pageTreeItem:addInsideTitle")}
              aria-label={t("pageTreeItem:addInside", { title })} onClick={(event) => { event.stopPropagation(); void addInside(); }}>
              <Plus size="small" />
            </button>
          )}
          <button ref={moreRef} type="button" className={treeStyles.iconBtn} aria-label={t("pageTreeItem:openActions", { title })}
            onClick={(event) => { event.stopPropagation(); void openMenu(treeMenuPoint(event)); }}>
            <DotsHorizontal size="small" />
          </button>
        </span>
      </div>
      {menu ? (
        <FavoriteRowPageMenu anchor={menu} page={page} canEdit={canEdit} snapshot={snapshot} favorite={favorite} guest={guest}
          editedShown={readFor === openings.current}
          onClose={() => setMenu(null)} onFavorite={() => void toggleFavorite()}
          onCopyLink={() => {
            setMenu(null);
            void copyText(serverUrl(link)).then((ok) => toast?.notify(ok ? t("rowMenu:toast.copiedLink") : t("rowMenu:toast.couldntCopyLink"), ok ? "success" : "error"));
          }}
          onRename={() => {
            setMenu(null);
            renameSteps.current = renameStep(page.id, { title: page.title, titleSpans: page.titleSpans ?? [] }, sameRowName, renameAgain);
            renamePressed.current = menu.rightPress === true;
            setRenameAt(menu.rightPress ? renamePopoverAtPoint(menu) : renamePopoverAt(moreRef.current) ?? { top: 16, left: 12 });
          }}
          onMove={(at) => { setMenu(null); setMoveAt(at ? { ...at, top: at.top - 4, bottom: at.top - 4 } : null); }}
          onArchive={template || !archivesPages(guest) ? undefined : () => setArchived(!snapshot?.row.archivedAt)}
          onOpenInNewTab={() => { setMenu(null); window.open(href, "_blank", "noopener,noreferrer"); }}
          onOpenInSidePeek={() => { setMenu(null); openPagePeek(person || page.id); }} />
      ) : null}
      {moveAt !== undefined ? (
        <Suspense fallback={null}>
          <MoveToDialog pageId={page.id} pages={pages} session={session} anchor={moveAt} onClose={() => setMoveAt(undefined)}
            onPageChange={onPageChange} onStatus={onStatus}
            row={{ page, leave: () => holdRowsGone(store, rowsDrawn(store, [page.id])),
              preview: (target) => rowService.previewMove(page.id, target), move: (target, accepted) => rowService.move(page.id, target, accepted),
              undo: snapshot?.row.dataSourceId ? async (target) => {
                if (target.kind === "page") {
                  // Open, it is drawn till it is the row's page again (pageBecomingRow.ts).
                  const turned = holdPageThroughMove(session, [page.id]);
                  await movePageIntoDatabase(session, page.id, { requestId: newId(), dataSourceId: snapshot.row.dataSourceId }, new AbortController().signal)
                    .then(() => turned(), (error: unknown) => { turned(true); throw error; });
                } else {
                  await rowService.refresh(page.id);
                  await rowService.move(page.id, { kind: "database", id: snapshot.row.dataSourceId }, []);
                }
              } : undefined }} />
        </Suspense>
      ) : null}
      {renameAt ? (
        <PageRenamePopover page={page} title={page.title} titleSpans={page.titleSpans} untitled={pageNames.title({ ...page, title: "" })} at={renameAt}
          kept={titleKept} onTitleChange={rename} onTitleShown={showName}
          onClose={() => {
            if (renamePressed.current) focusRowAfterRename(rowRef.current);
            setRenameAt(null);
            renameSteps.current?.close();
            renameSteps.current = null;
            rowShowing.current?.end();
            rowShowing.current = null;
          }} />
      ) : null}
      {expanded ? (
        <div role="group" aria-label={t("pageTreeItem:subpages", { title })}>
          {children.length > 0 ? children.map((child, index) => (
            <PageTreeItem key={child.id} pageId={child.id} depth={1} index={index} setSize={children.length} />
          )) : (
            <div className={treeStyles.treeEmptyChildren} style={{ paddingInlineStart: treeEmptyChildrenIndent(0) }} data-tree-empty-children="true" aria-hidden="true">
              {t("pageTreeItem:noPagesInside")}
            </div>
          )}
        </div>
      ) : null}
    </>
  );
}

type RowName = { title: string; titleSpans: readonly TextSpan[] };

const GUEST_ROW_PAGE_ROWS: GuestSidebarRows = { duplicate: false, trash: false, restrictedFoot: false };
// A guest's database page moves in no list of theirs: its "옮기기" dimmed, with no tip.
const GUEST_ROW_PAGE_MOVE: PageMoveRow = { moves: false };

function sameRowName(left: RowName, right: RowName) {
  return sameTitle({ title: left.title, spans: left.titleSpans }, { title: right.title, spans: right.titleSpans });
}

function FavoriteRowPageMenu({ anchor, page, canEdit, snapshot, editedShown, favorite, guest, onClose, onFavorite, onCopyLink, onRename, onMove, onArchive, onOpenInNewTab, onOpenInSidePeek }: {
  anchor: { x: number; y: number }; page: Page; canEdit: boolean; snapshot: DatabaseRowPageSnapshot | null; editedShown: boolean; favorite: boolean; guest: boolean;
  onClose(): void; onFavorite(): void; onCopyLink(): void; onRename(): void; onMove(at: MovePopoverAnchor | null): void; onArchive?: () => void;
  onOpenInNewTab(): void; onOpenInSidePeek(): void;
}) {
  const menuRef = useRef<HTMLDivElement>(null);
  const place = usePopoverPlacement(menuRef, (size, viewport) => placeAtPoint(anchor, size, viewport), [anchor], undefined,
    { kind: "menu", onEscape: onClose, onOutsidePress: onClose });
  const editorId = snapshot?.row.lastEditedBy || snapshot?.row.createdBy || null;
  // Anyone else's "옮기기" is the one of every menu of a page (usePageMoveRow): a row page's moves with its full access, as its "⋯".
  const move = usePageMoveRow(page, false, snapshot?.accessRole === "full_access");
  return createPortal(
    <>
      <Backdrop under="menu" className={styles.backdrop} style={popoverBackdropStyle(place)} onClick={onClose} />
      <div ref={menuRef} className={`${styles.menu} ${styles.contextMenu}`} data-row-menu-variant="sidebar" data-favorite-row-page-menu
        style={{ "--menu-x": `${anchor.x}px`, "--menu-y": `${anchor.y}px`, ...(place ? popoverPlacementStyle(place) : {}) } as CSSProperties}
        onClick={(event) => event.stopPropagation()}>
        <RowMenuSidebarActions busy={false} canEdit={canEdit} favorite={favorite} favoritesList lockedForMe={false} page={page} guest={guest}
          guestRows={guest ? GUEST_ROW_PAGE_ROWS : undefined} move={guest ? GUEST_ROW_PAGE_MOVE : move}
          edited={editorId && editedShown ? { name: personName(editorId) || "", editorId, at: snapshot?.row.updatedAt } : undefined}
          archiveState={snapshot?.row.archivedAt ? "archived" : "active"} onArchive={onArchive}
          onCopyLink={onCopyLink} onDuplicate={() => {}} onFavorite={onFavorite} onMove={() => onMove(movePopoverAnchorOf(menuRef.current))}
          onOpenInNewTab={onOpenInNewTab}
          onOpenInSidePeek={onOpenInSidePeek} onRename={onRename} onTrash={() => {}} />
      </div>
    </>,
    document.body,
  );
}

"use client";

import { useSidebarLayout } from "@/components/shell/AppShell";
import { memo, useEffect, useId, useLayoutEffect, useRef, useState, type CSSProperties, type KeyboardEvent, type MouseEvent } from "react";
import { useTranslation } from "react-i18next";
import { PageIconGlyph } from "@/components/page/PageIcon";
import { PageRenamePopover, renamePopoverAt, renamePopoverAtPoint } from "@/components/page/PageRenamePopover";
import { presentationBefore, type PagePresentationChange } from "@/components/page/pagePresentation";
import { notePageChangeStep, renameStep } from "@/components/editor/pageUndo";
import { RowMenu } from "@/components/RowMenu";
import { newPagePeekHref, openPagePeek } from "@/lib/pagePeek";
import { pushRoute } from "@/lib/router";
import { markFreshPage } from "@/components/page/freshPages";
import { editorBlockDragPayload } from "@/components/editor/editorDragModel";
import { ArchivedMarkIcon, DotsHorizontal, DragHandleIcon, Plus, SidebarChevronRight } from "@/icons/leafen";
import { showTypedPageTitle, usePageNames } from "@/lib/pageNames";
import { TitleWithCustomEmoji, usePageDisplayTitle } from "@/components/page/TitleWithCustomEmoji";
import { holdTypingWhile, requestPageTitleFocus } from "@/lib/pageTitleFocus";
import { useProductToast } from "@/lib/productToast";
import type { TextSpan } from "@/lib/types";
import { sameTitle } from "@/lib/titleMerge";
import { usePageTreeRowContext } from "./pageTreeContext";
import { usePageTreeRow } from "./pageTreeRowStore";
import { bodyOrderedChildren, treeMenuPoint, treePageDragId, type PageTreeDropIntent } from "./pageTreeModel";
import { SidebarPageLinkRow } from "./SidebarPageLinkRow";
import { withPageLinks } from "./sidebarPageLinks";
import { editsOrUnread, pageTreeRowDrops } from "./pageTreeDrops";
import { isFavoriteRowDrag, usePageTreeRowDrag, type PageTreeRowDrag } from "./usePageTreeRowDrag";
import { onTreeRowKeyDown } from "./pageTreeDom";
import { styles } from "./sidebarStyles";
import { pageActionHintKey, usePageActionAccess } from "@/lib/pageActionAccessContext";
import { useSectionOrder } from "./sidebarSectionOrder";
import { scrollIntoViewNearest } from "@/lib/scrollIntoViewNearest";
import { untitledPageDisplayTitle } from "../../lib/pageTitle";
import { SidebarFavoriteDatabaseRow } from "./SidebarFavoriteDatabaseRow";
import { inlineStartX } from "@/lib/readingDirection";
import { pressedHere } from "@/lib/ownPresses";
import { hidePageBlockHalo, showPageBlockHalo } from "@/lib/pageBlockHalo";
import { openPastPaint } from "@/lib/openPastPaint";
import { pageTitleKept } from "@/lib/typedDraftSender";
import { ownWords } from "@/lib/textDirection";
import { useSettledPage } from "./settledPage";
import { lockedForMeHere } from "@/lib/pageUnlockSession";
import { onRowContextMenu } from "./sidebarRowPress";
import { treeRowIndent } from "./pageTreeIndent";
import { addFailedNotice } from "./addFailedNotice";
import { SidebarRowContents } from "./SidebarViewRows";

export const PageTreeItem = memo(
  PageTreeItemComponent,
);

function PageTreeItemComponent({
  pageId,
  depth,
  index,
  setSize,
  sharedRoot = false,
  listCopy,
  onFavoriteDrop,
  inArchivedTeamspace = false,
}: {
  pageId: string;
  depth: number;
  /** A page in an archived teamspace the reader still opens, which the recent pages mark as archived, as Notion's (seen 2026-11-14). */
  inArchivedTeamspace?: boolean;
  /** A page heading the Shared section. */
  sharedRoot?: boolean;
  /**
   * A copy of the page's row elsewhere — among the favorites or recent pages,
   * or under a link row whose "+" made it: its opening is its own, and a
   * favorite's menu is the favorites'.
   */
  listCopy?: "favorite" | "recent" | "link";
  /** A favorite dragged before or after this one, in the favorites' own order. */
  onFavoriteDrop?: (draggedId: string, edge: "before" | "after") => void;
  index?: number;
  setSize?: number;
}) {
  const pageNames = usePageNames();
  const { t } = useTranslation(["pageTreeItem", "common"]);
  const { notify } = useProductToast();
  const sectionOrder = useSectionOrder();
  const {
    store,
    session,
    pageAccess,
    canCreateRoot, privateRootClosed,
    onCreateSubpage,
    onDuplicatePage,
    onFavoriteChange,
    onOpenPage,
    onPageChange,
    onPageMetadataChange,
    onStatus,
    onTransferBlock,
    setPageExpanded,
  } = usePageTreeRowContext();
  const rowRef = useRef<HTMLDivElement>(null);
  const actionsButtonRef = useRef<HTMLButtonElement>(null);
  const expandTimerRef = useRef<number | null>(null);
  const operationRef = useRef<AbortController | null>(null);
  const [menuOpen, setMenuOpen] = useState(false);
  const [menuAnchor, setMenuAnchor] = useState<{ x: number; y: number; pressed?: boolean } | null>(null);
  // Where a right click opened the row's menu, for "이름 바꾸기" from it.
  const contextPoint = useRef<{ x: number; y: number } | null>(null);
  const [dragging, setDragging] = useState(false);
  const [drop, setDrop] = useState<PageTreeDropIntent | null>(null);
  const [dropCopy, setDropCopy] = useState(false);
  // Where the rename popover opens, while it is open.
  const [renameAt, setRenameAt] = useState<{ top: number; left: number } | null>(null);
  const renaming = renameAt !== null;
  const renameByKey = useRef(false);
  // The rename open now, one step of the history once closed.
  const renameSteps = useRef<ReturnType<typeof renameStep<PageName>> | null>(null);
  const expansionKey = listCopy ? `${listCopy}:${pageId}` : pageId;
  // The row's own part of the tree's state: it draws again only when that changes.
  const { page: rowPage, childIds, databases, links, active, expanded, favorite, menuPages } = usePageTreeRow(store, {
    pageId, expansionKey, menuOpen,
  });
  // A touch screen's shown sidebar — a phone's open drawer, a tablet's
  // sidebar — reads its rows' access once the page has come up, so a row it
  // may add to shows "+ ⋯" as Notion's does with no pointer to approach it
  // (seen 2026-11-13 in iPad Safari: every row the person may add to).
  const { phone, touch, sidebarOpen, sidebarCollapsed } = useSidebarLayout(true);
  const touchReads = useSettledPage(phone ? sidebarOpen : touch && !sidebarCollapsed);
  const access = usePageActionAccess(pageId, active || menuOpen || renaming || touchReads);
  // Under the row are its sub-pages, the databases the page holds in its body
  // and its links to pages, as Notion's sidebar lists them under it.
  const hasChildren = childIds.length > 0 || databases.length > 0 || links.length > 0;
  // The page as it is named now, a title being typed in its field as it is typed (lib/pageNames.ts).
  const pageTitle = usePageDisplayTitle(rowPage);
  const titleId = useId();
  // Each level further in (pageTreeIndent.ts).
  const rowIndent = treeRowIndent(depth);
  const rowStyle = {
    paddingInlineStart: rowIndent,
    "--tree-drag-handle-left": rowIndent,
  } as CSSProperties;

  function clearExpandTimer() {
    if (expandTimerRef.current === null) return;
    window.clearTimeout(expandTimerRef.current);
    expandTimerRef.current = null;
  }

  function startOperation() {
    operationRef.current?.abort();
    const controller = new AbortController();
    operationRef.current = controller;
    return controller;
  }

  // The sidebar stays where the reader left it as a page opens, from its
  // own rows, a link or search, as Notion's (seen 2026-11-11 and
  // 2026-11-13: a row pressed stays under the pointer, its favorite's row
  // lit too out of sight); a phone's drawer opens at the open page's row.
  useEffect(() => {
    if (active && phone) scrollIntoViewNearest(rowRef.current);
  }, [active, phone]);

  const shown = Boolean(rowPage);

  // While its menu is open, the page's block in the page open beside washes
  // blue, so the menu's page shows there too, as Notion's (seen 2026-11-13).
  useLayoutEffect(() => {
    if (!menuOpen) return undefined;
    showPageBlockHalo(pageId);
    return () => hidePageBlockHalo(pageId);
  }, [menuOpen, pageId]);

  useEffect(() => () => {
    clearExpandTimer();
    operationRef.current?.abort();
  }, []);

  // A row being renamed stays put; a locked page's row lifts, to be dropped among the favorites.
  const treeDrag = usePageTreeRowDrag(rowRef, pageId, shown, shown && !renaming, Boolean(onFavoriteDrop));

  if (!rowPage) return null;
  const page = rowPage;

  function setExpanded(next: boolean) {
    setPageExpanded(expansionKey, next);
  }

  // A locked page takes sub-pages too, as Notion's row "+" adds them (seen 2026-10-31).
  // The new page opens over the one open, with the place it went to change
  // in its bar, as Notion's (seen 2026-11-01); a phone opens it as the page.
  async function createSubpage(inPeek: boolean) {
    if (!access.canEdit) return;
    await holdTypingWhile(async () => {
      try {
        const created = await onCreateSubpage(page.id);
        // A full-page database took a row, which opened in it.
        if (!created) return;
        setExpanded(true);
        onPageChange(created);
        requestPageTitleFocus(created.id);
        if (!inPeek) {
          onOpenPage(created, false);
          return;
        }
        markFreshPage(created.id);
        pushRoute(newPagePeekHref(created.id));
      } catch (error) {
        notify(...addFailedNotice(error, t("pageTreeItem:pageAccessRequired")));
      }
    });
  }

  function addSubpage(event: MouseEvent) {
    event.stopPropagation();
    void createSubpage(!event.currentTarget.closest('[data-phone="true"]'));
  }

  // "이름 바꾸기" opens Notion's rename popover at the row's "…" (seen
  // 2026-10-17), or at the pointer when a right click opened the menu (seen
  // 2026-10-27); F2 and a double click, which Notion lacks, open it too.
  function beginRename(point?: { x: number; y: number } | null, byKey = false) {
    if (!access.canEdit) return;
    if (lockedForMeHere(page)) {
      notify(t("pageTreeItem:pageLocked"));
      return;
    }
    renameByKey.current = byKey || Boolean(point);
    renameSteps.current = renameStep(pageId, { title: page.title, titleSpans: page.titleSpans ?? [] }, samePageName, saveChange);
    setRenameAt(point ? renamePopoverAtPoint(point) : renamePopoverAt(actionsButtonRef.current) ?? { top: 16, left: 12 });
  }

  function saveTitle(title: string, titleSpans?: TextSpan[]) {
    if (!pageAccess.canEdit(pageId)) return;
    const controller = startOperation();
    const saving = onPageMetadataChange(page, { title, ...(titleSpans ? { titleSpans } : {}) }, controller.signal).then((result) => {
      if (typeof result === "object" && !controller.signal.aborted) onPageChange(result);
      return result;
    });
    renameSteps.current?.saved({ title, titleSpans: titleSpans ?? [] }, saving); return saving;
  }

  // A change ⌘Z or ⌘⇧Z saves again, on the page as it is then.
  function saveChange(change: PageName | PagePresentationChange) {
    return onPageMetadataChange(store.get().pagesById[pageId] ?? page, change, new AbortController().signal).then((result) => {
      if (typeof result === "object") onPageChange(result);
      return result;
    });
  }

  // The icon picked is a step of its own.
  function savePresentation(change: PagePresentationChange) {
    if (!pageAccess.canEdit(pageId)) return;
    const before = presentationBefore(page, change);
    const controller = startOperation();
    void onPageMetadataChange(page, change, controller.signal).then((result) => {
      if (typeof result === "object" && !controller.signal.aborted) onPageChange(result);
      if (result !== false) notePageChangeStep(pageId, before, change, saveChange);
    });
  }

  // Closed, a "⋯" rename leaves focus to the page, as Notion's (seen 2026-11-07);
  // one F2 or a right press's menu began hands the keys back to the row (Notion,
  // seen 2026-11-30 in two tabs: Escape, the row ringed; focusRowAfterRename).
  function endRename() {
    setRenameAt(null);
    renameSteps.current?.close();
    renameSteps.current = null;
    if (renameByKey.current) window.requestAnimationFrame(() => rowRef.current?.focus());
  }

  function onRowKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    onTreeRowKeyDown(event, {
      open: (newTab) => onOpenPage(page, newTab),
      expanded,
      setExpanded,
      rename: () => beginRename(null, true),
      menu: () => {
        const rect = rowRef.current?.getBoundingClientRect();
        contextPoint.current = null;
        setMenuAnchor(rect ? { x: inlineStartX(rect, 24, rowRef.current), y: rect.bottom } : null);
        setMenuOpen(true);
      },
    });
  }

  const { canDropPage, canDropBlocks, dropPage, dropBlocks } = pageTreeRowDrops({
    context: { session, store, pageAccess, canCreateRoot, privateRootClosed, onDuplicatePage, onPageMetadataChange, onPageChange, onTransferBlock },
    page, depth, sharedRoot, sectionOrder, pageNames, notify, t, startOperation, setExpanded,
  });

  // Whether this page takes a drop is known once its access is read; a drag
  // passing over or leaving from it asks for it.
  function approach() {
    access.approach();
    if (page.parentId) void pageAccess.read(page.parentId).catch(() => undefined);
  }
  const treeRowDrag: PageTreeRowDrag = {
    // A locked page lifts to be copied with ⌥, as Notion's (seen 2026-11-30, two tabs), or for the favorites; unread, it lifts and its drop judges (pageTreeRowDrops).
    canDrag: (copy) => !renaming && (copy || page.isLocked || editsOrUnread(pageAccess, pageId)),
    dragging(active) {
      setDragging(active);
      if (active) approach();
    },
    accepts(data, intent, copy) {
      approach();
      const draggedId = treePageDragId(data);
      if (draggedId !== null) return Boolean(canDropPage(draggedId, intent, copy));
      const blocks = editorBlockDragPayload(data);
      return Boolean(blocks && canDropBlocks(blocks.pageId, copy));
    },
    over(data, intent, copy) {
      // Blocks always go into the page.
      const next = treePageDragId(data) === null ? "inside" : intent;
      setDrop(next);
      setDropCopy(copy);
      if (next === "inside" && hasChildren && !expanded && expandTimerRef.current === null) {
        expandTimerRef.current = window.setTimeout(() => {
          expandTimerRef.current = null;
          setExpanded(true);
        }, 600);
      } else if (next !== "inside") clearExpandTimer();
    },
    leave() {
      clearExpandTimer();
      setDrop(null);
      setDropCopy(false);
    },
    drop(data, intent, copy) {
      clearExpandTimer();
      setDrop(null);
      setDropCopy(false);
      const draggedId = treePageDragId(data);
      if (draggedId !== null) {
        void dropPage(draggedId, intent, copy);
        return;
      }
      const blocks = editorBlockDragPayload(data);
      if (blocks) void dropBlocks(blocks.blockIds, blocks.pageId, copy);
    },
  };
  treeDrag.current = treeRowDrag;
  // Among the favorites a favorite moves only in their order, another page put beside one joins them there, staying where it
  // is, as Notion's (seen 2026-11-06; 2026-11-27, two tabs at two times); inside a favorite it is the tree's drop, as before.
  if (onFavoriteDrop) {
    const tree = treeRowDrag;
    const edge = (intent: PageTreeDropIntent) => (intent === "before" ? "before" : "after");
    const among = (data: Parameters<PageTreeRowDrag["accepts"]>[0], intent: PageTreeDropIntent, copy: boolean) => !copy
      && (isFavoriteRowDrag(data) || (intent !== "inside" && treePageDragId(data) !== null));
    treeDrag.current = {
      ...tree,
      canDrag: (copy) => !renaming && !copy,
      accepts: (data, intent, copy) => (among(data, intent, copy) ? treePageDragId(data) !== pageId : tree.accepts(data, intent, copy)),
      over(data, intent, copy) {
        if (!among(data, intent, copy)) { tree.over(data, intent, copy); return; }
        setDrop(edge(intent));
        setDropCopy(false);
      },
      drop(data, intent, copy) {
        const draggedId = treePageDragId(data);
        if (!among(data, intent, copy) || draggedId === null) { tree.drop(data, intent, copy); return; }
        tree.leave();
        onFavoriteDrop(draggedId, edge(intent));
      },
    };
  }

  return (
    <>
      <div
        ref={rowRef}
        className={`${styles.treeRow} ${active ? styles.treeRowActive : ""}`}
        role="treeitem"
        tabIndex={0}
        aria-label={page.isLocked ? t("pageTreeItem:lockedName", { title: pageTitle }) : pageTitle}
        aria-level={depth + 1}
        aria-current={active ? "page" : undefined}
        aria-selected={active}
        aria-expanded={expanded}
        aria-posinset={index == null ? undefined : index + 1}
        aria-setsize={setSize}
        data-page-tree-item="true"
        data-tree-page-id={listCopy ? undefined : pageId}
        data-tree-copy-page-id={listCopy ? pageId : undefined}
        data-tree-copy={listCopy}
        data-tree-parent-id={page.parentId}
        data-dragging={dragging || undefined}
        data-drop={drop ?? undefined}
        data-drop-copy={dropCopy || undefined}
        data-has-children={hasChildren}
        data-hover-leading="chevron"
        style={rowStyle}
        // The row's own presses alone: a window its menu draws at the
        // document's root (move, the phone's sheets) is the row's in React's
        // tree, and a pick there opened the page it moved (2026-11-12).
        onClick={(event) => {
          if (renaming || !pressedHere(event)) return;
          // ⌥Click opens the page in a side peek, as Notion's.
          if (event.altKey) openPagePeek(page.id);
          else if (event.metaKey || event.ctrlKey) onOpenPage(page, true);
          // From a large page, the press shows before the page changes over (lib/openPastPaint.ts).
          else openPastPaint(event.currentTarget, () => onOpenPage(page, false));
        }}
        onFocus={access.approach}
        onMouseEnter={access.approach}
        onDoubleClick={(event) => { if (!pressedHere(event)) return; event.preventDefault(); event.stopPropagation(); beginRename(); }}
        onKeyDown={onRowKeyDown}
        onAuxClick={(event) => { if (event.button === 1 && pressedHere(event)) onOpenPage(page, true); }}
        onContextMenu={(event) => onRowContextMenu(event, (at) => {
          contextPoint.current = { x: at.x, y: at.y };
          setMenuAnchor(at);
          setMenuOpen(true);
        })}
      >
        <span
          className={styles.treeDragHandle}
          data-tree-drag-handle="true"
          title={t("pageTreeItem:dragToMove", { title: pageTitle })}
          aria-hidden="true"
          onClick={(event) => event.stopPropagation()}
          onDoubleClick={(event) => event.stopPropagation()}
        >
          <DragHandleIcon size="small" />
        </span>
        <span className={styles.treeLeading} data-tree-leading="true">
          <button
            type="button"
            className={`${styles.disclosure} ${expanded ? styles.disclosureOpen : ""}`}
            onClick={(event) => { event.stopPropagation(); setExpanded(!expanded); }}
            // As Notion's (seen 2026-11-11): "열기" while folded, "닫기" while
            // open, described by the row's title.
            aria-label={t(expanded ? "pageTreeItem:hideInside" : "pageTreeItem:showInside")}
            aria-describedby={titleId}
            aria-expanded={expanded}
            data-tree-disclosure="true"
          >
            <SidebarChevronRight size="micro" />
          </button>
          <span className={styles.treeIcon} data-tree-icon="true" data-tree-emoji={page.iconType === "emoji" && page.icon ? "true" : undefined}>
            <PageIconGlyph page={page} size={18} />
          </span>
        </span>
        <span id={titleId} className={styles.treeTitle} data-tree-title="true" {...ownWords("words", pageTitle)}>
          <TitleWithCustomEmoji text={pageTitle} named={rowPage} workspaceId={page.workspaceId} />
        </span>
        {/* A page in an archived teamspace is marked with no words or tip, as
            Notion's recents mark it (seen 2026-11-14); an archived page says so. */}
        {page.archivedAt || inArchivedTeamspace ? (
          <span className={styles.treeArchive} title={page.archivedAt ? t("pageTreeItem:archived") : undefined}
            aria-label={page.archivedAt ? t("pageTreeItem:archivedPage") : undefined} aria-hidden={page.archivedAt ? undefined : true} data-tree-archived>
            <ArchivedMarkIcon size="small" aria-hidden="true" />
          </span>
        ) : null}
        <span className={styles.treeActions}>
          {/* A locked page's row looks and acts as any other's here, as Notion's (seen 2026-10-31).
              A guest's rows have no "+", even where they may edit, as Notion's (seen 2026-10-08, 2026-11-12);
              the sidebar lets only a guest make no page of their own (canCreateRoot). */}
          {/* A page in the trash takes no page inside, its favorite's row "⋯" alone, as Notion's (seen 2026-11-13; 2026-11-16 in iPhone Safari's drawer). */}
          {access.canEdit && canCreateRoot && !rowPage?.inTrash ? (
            <button
              type="button"
              className={styles.iconBtn}
              title={t("pageTreeItem:addInsideTitle")}
              aria-label={t("pageTreeItem:addInside", { title: pageTitle })}
              onClick={addSubpage}
            ><Plus size="small" /></button>
          ) : null}
          <button
            ref={actionsButtonRef}
            data-tree-more="true"
            type="button"
            className={styles.iconBtn}
            title={t(`pageTreeItem:${pageActionHintKey(access.canEdit, listCopy === "favorite")}`, { title: pageTitle })}
            aria-label={t("pageTreeItem:openActions", { title: pageTitle })}
            onClick={(event) => {
              event.stopPropagation();
              contextPoint.current = null;
              setMenuAnchor(treeMenuPoint(event));
              setMenuOpen(true);
            }}
          ><DotsHorizontal size="small" /></button>
        </span>
        {menuOpen ? (
          <RowMenu
            variant="sidebar"
            canEdit={access.canEdit}
            accessKnown={access.known}
            favoritesList={listCopy === "favorite"}
            anchor={menuAnchor}
            page={page}
            pages={menuPages ?? store.get().pages}
            session={session}
            favorite={favorite}
            onFavoriteChange={(favorite) => onFavoriteChange(page.id, favorite)}
            onClose={() => { setMenuOpen(false); setMenuAnchor(null); }}
            onPageChange={onPageChange}
            onPageMetadataChange={onPageMetadataChange}
            onDuplicatePage={onDuplicatePage}
            onTrashChange={(subject, inTrash, signal) => onPageMetadataChange(subject, { inTrash }, signal)}
            onRename={() => beginRename(contextPoint.current)}
            onStatus={onStatus}
          />
        ) : null}
      </div>
      {/* Outside the row, so the row hears none of the popover's clicks and keys. */}
      {renameAt ? (
        <PageRenamePopover page={page} title={page.title} titleSpans={page.titleSpans} untitled={untitledPageDisplayTitle(page)} at={renameAt} kept={pageTitleKept(pageId, () => store.get().pagesById[pageId])}
          onTitleChange={saveTitle} onTitleShown={(title) => showTypedPageTitle(pageId, title, page.title)} onPresentationChange={savePresentation} onClose={endRename} />
      ) : null}
      {expanded ? (
        <div role="group" aria-label={t("pageTreeItem:subpages", { title: pageTitle })} data-drop-inside={drop === "inside" || undefined}>
          <SidebarRowContents session={session} page={page} depth={depth}>
          {hasChildren ? <>
          {withPageLinks(bodyOrderedChildren(childIds, session ? databases : []), links).map((child,
            childIndex) => child.kind === "page" ? (
            <PageTreeItem key={child.id} pageId={child.id} depth={depth + 1} index={childIndex} setSize={childIds.length + databases.length + links.length} />
          ) : child.kind === "link" ? <SidebarPageLinkRow key={child.link.blockId} link={child.link} depth={depth + 1} /> : session ? (
            <SidebarFavoriteDatabaseRow key={child.database.containerId} session={session} depth={depth + 1} database={child.database} />
          ) : null)}</> : null}</SidebarRowContents>
        </div>
      ) : null}
    </>
  );
}

type PageName = { title: string; titleSpans: TextSpan[] };

const samePageName = (left: PageName, right: PageName) => sameTitle({ title: left.title, spans: left.titleSpans }, { title: right.title, spans: right.titleSpans });

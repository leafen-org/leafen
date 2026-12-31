import {
  useEffect, useId, useRef, useState, type ComponentProps, type CSSProperties, type KeyboardEvent as ReactKeyboardEvent,
  type MouseEvent as ReactMouseEvent, type PointerEvent as ReactPointerEvent
} from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { DoubleChevronRight, OpenAsPage } from "@/icons/leafen";
import { RowPageBodyEditor, type OpenedRowPageDatabase } from "@/components/database/RowPageBodyEditor";
import { PeekedInlineDatabaseContext } from "@/components/database/openedAloneDatabaseLock";
import { databaseDisplayTitle } from "@/components/editor/databaseTitles";
import { RowPeekViewOptions } from "@/components/database/RowPageTopBarItems";
import type { DatabaseViewOpenMode } from "@/components/database/DatabaseView";
import sheet from "@/components/database/databaseSheet";
import {
  clampRowPeekWidth, rowPeekMaxWidth, rowPeekMinWidth, rowPeekWidthValues, storeRowPeekWidth, storedRowPeekWidth, useCenterPeekScrollbar,
} from "@/components/database/sidePeekWidth";
import { PeekBackdrop } from "@/components/database/PeekBackdrop";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { peekControlKeepsEscape, usePeekTitleEscape } from "@/lib/peekTitleEscape";
import { useSideRowPeekPlace } from "@/lib/sideRowPeekLayout";
import { useSidePeekMotion } from "@/lib/sidePeekMotion";
import { usePageNames } from "@/lib/pageNames";
import { type BodyFocus, holdingTyping } from "@/lib/pageTitleFocus";
import type { PageLockForMe } from "@/components/RowMenu";
import type { Page, Session } from "@/types";
import type { PageTitleBase } from "@/lib/pageTitleFollow";
import type { TextSpan } from "@/lib/types";
import { CommentsPanel } from "../CommentsPanel";
import { KeptNewComment } from "../comments/KeptNewComment";
import { commentsPanelAsks, commentsPanelKey, OPEN_COMMENTS_EVENT, type OpenCommentsDetail } from "../comments/commentPanelEvents";
import { type DatabaseDescriptionSource, useDatabaseDescription } from "./DatabaseDescription";
import { InlineDatabasePageTitle } from "./InlineDatabasePageTitle";
import { databasePageNameWrite, linkedDatabasePageHead } from "./linkedDatabasePageHead";
import { PageCover } from "./PageCover";
import { PageHeader } from "./PageHeader";
import type { PagePresentationChange } from "./pagePresentation";
import { PagePeekActions } from "./PagePeekActions";
import { PagePeekAddTo } from "./PagePeekAddTo";
import { PagePeekLock, PeekedDatabaseLock } from "./PagePeekLock";
import { followFreshPageEdits, isFreshPage } from "./freshPages";
import { PageVerifyControl } from "./PageVerification";
import { usePageCommentSummary } from "./usePageCommentSummary";
import { usePageDiscussionPlace } from "./usePageDiscussionPlace";
import { useAskedPageThread } from "./useAskedPageThread";
import { usePageColumn } from "./usePageColumn";
import { openWholeWith } from "./usePageSidePanel";
import { sidePeekPressBeside } from "../database/rowOpenPress";
import { useRowPageSuggesting } from "../database/useRowPageSuggesting";
import { caretAtPeekTitle, PEEK_TITLE, peekFieldFocused, peekFocusReturn, peekTitleTakesCaret } from "../database/peekFocusReturn";
import { useSidebarLayout } from "../shell/AppShell";
import { inlineSign, inlineStartKey } from "@/lib/readingDirection";
import { followPress } from "../../../../shared-web/src/followPress";
import { fadesWhileTyping } from "@/lib/typingFade";

/**
 * A full-page database's title in its peek, which opens
 * with the caret at its title's end. Its head is known once its body has
 * read which database it heads (`data-database-head-read`): a linked one's
 * swaps the page's plain title for its own (linkedDatabasePageHead), which a
 * caret placed sooner left.
 */
const DATABASE_PEEK_TITLE = `[data-database-head-read] :is(${PEEK_TITLE}, [data-inline-database-page-name])`;
// An inline database's name over its views, shown alone in the peek (InlineDatabasePeekTitle).
const INLINE_DATABASE_PEEK_TITLE = "[data-inline-database-peek-title] [contenteditable='true']";

/**
 * A page opened in a peek: beside the page that stays open,
 * or over its center, with "»" to close, "전체 페이지로 열기" and the view
 * options a database page's peek has, then the page's cover, title and body,
 * edited as the page is. It shares the database page peek's frame and width.
 */
export function PagePeek({
  page,
  mode,
  session,
  organizationId,
  readOnly,
  canEdit,
  canComment = false,
  onClose: closeGiven,
  onOpenMode,
  onTitleChange,
  onTitleTyped,
  onPresentationChange,
  onPageChange,
  actions,
  inlineDatabaseBlockId,
  addTo = false,
  lock,
}: {
  page: Page;
  mode: "side" | "center";
  session: Session;
  organizationId?: string;
  readOnly: boolean;
  canEdit: boolean;
  /** Whether the reader may comment on the page, which starts its discussion under the title. */
  canComment?: boolean;
  onClose: () => void;
  onOpenMode: (mode: DatabaseViewOpenMode) => void;
  /** Saves the title typed in the peek's head, with the title it was typed on (PageHeader). */
  onTitleChange: (title: string, base?: PageTitleBase, spans?: TextSpan[]) => unknown;
  /** A title as it is typed, shown before it is saved (PageHeader). */
  onTitleTyped?: (title: string) => void;
  onPresentationChange: (change: PagePresentationChange) => void;
  onPageChange: (page: Page) => void;
  /** The top bar's share, link, comments, favorite and "…", as the page's own bar has them. */
  actions: Omit<ComponentProps<typeof PagePeekActions>, "page" | "session" | "onPageChange" | "onPresentationChange" | "onOpenFullPage" | "canEdit" | "suggesting">;
  /**
   * An inline database of the page opened alone in the peek: the database — its
   * title, views and rows — without the page's cover, title and other blocks,
   * its bar's the one it has opened alone as a page (PagePeekActions).
   */
  inlineDatabaseBlockId?: string;
  /** A page the sidebar's "+" just made: "추가 대상 ⌄" in the bar, and what is done in it keeps it (freshPages.ts). */
  addTo?: boolean;
  /**
   * The page's lock as it holds the reader in this tab, the open page's own
   * (usePageLockState): unlocked for themselves, the peek edits it and its
   * bar says "다시 잠금". Without one, a locked page holds them.
   */
  lock?: PageLockForMe & { lockedForMe: boolean };
}) {
  const pageNames = usePageNames();
  const { t } = useTranslation(["pagePeek", "databaseView", "topBar"]);
  const panelRef = useRef<HTMLElement>(null);
  const { phone } = useSidebarLayout(true);
  const onClose = useSidePeekMotion(panelRef, mode === "side", inlineDatabaseBlockId ?? page.id, closeGiven);
  // Its blocks keep its column; the pointer beside one is on it (usePageColumn).
  const docRef = useRef<HTMLDivElement>(null);
  usePageColumn(docRef, false);
  // A layer over the page: Escape closes it while nothing opened over it
  // takes the key; a center peek holds the page still. Either gives the focus
  // back as a row's peek does (peekFocusReturn), not by the layer.
  // A side peek goes with a press on the room of the page beside it, which acts on the page too (sidePeekPressBeside).
  useOverlayLayer(true,
    { kind: mode === "side" ? "side-peek" : "dialog", ref: panelRef, modal: mode === "center", restoreFocus: false,
      waitsForHeldTyping: true, modalOwned: () => [panelRef.current?.previousElementSibling],
      onEscape: () => { if (!peekControlKeepsEscape(panelRef.current)) onClose(); },
    ...(mode === "side" ? sidePeekPressBeside(onClose) : {}) });
  usePeekTitleEscape(panelRef, true, onClose);
  useCenterPeekScrollbar(panelRef, mode === "center");
  // `sign` is 1 left to right: a side peek at the window's end widens toward its start.
  const resizeStart = useRef<{ startX: number; startWidth: number; sign: 1 | -1 } | null>(null);
  const [sideWidth, setSideWidth] = useState(storedRowPeekWidth);
  const [resizing, setResizing] = useState(false);
  const [entered, setEntered] = useState(false);
  // An inline database opened alone is named by the name it goes by, as its body reads it (inlineDatabaseShownName).
  const [openedDatabase, setOpenedDatabase] = useState<OpenedRowPageDatabase | null>(null);
  const title = inlineDatabaseBlockId ? databaseDisplayTitle(openedDatabase) : pageNames.title(page);
  // The page's own discussion under its title, as the full page shows it:
  // its open threads, or "댓글 추가" starting
  // one. A full-page database takes none, as on its own page.
  const pageComments = usePageCommentSummary({ pageId: inlineDatabaseBlockId ? undefined : page.id, session });
  const discussionPlace = usePageDiscussionPlace(page.id, pageComments.open, pageComments.reactions, actions.onStatus);
  const { composing: composingPageComment, setComposing: setComposingPageComment } = discussionPlace;
  const commentsHostId = `page-comments-inline-${page.id}-${useId()}`;
  const pageCommentsAllowed = !inlineDatabaseBlockId && page.kind !== "database" && page.pageCommentsDisplay !== "off";
  // A full-page database is drawn as on its own page, its views right under
  // its title rather than its block's own title line under the page's; a
  // wiki whose pages are its database's as its page shows it, its Home and
  // views' picker under its title rather than its database's block.
  const databasePeek = page.kind === "database" ? "database"
    : page.isWiki && page.wikiRootId === page.id && page.wikiDataSourceId ? "wiki" : undefined;
  // Its database's description, as on its own page: "설명 추가" over the
  // title, the field under it, read from its body; a linked database's or a view block's page
  // neither shows nor offers its source's, as on its own page (PageView).
  const [databaseSource, setDatabaseSource] = useState<DatabaseDescriptionSource>();
  const pageDiscussionShown = pageCommentsAllowed && discussionPlace.shown;
  // Its blocks' discussions and new comments, and the ones picked in its bar's list, open here as on the page: a
  // block's card by its block, the page's own under its title, all of them beside the page opened whole.
  const askedThread = useAskedPageThread(page, session), takePageThread = askedThread.take;
  const [blockComments, setBlockComments] = useState<OpenCommentsDetail | null>(null);
  const openWhole = useRef(() => {}); openWhole.current = () => onOpenMode("full");
  const listens = !inlineDatabaseBlockId;
  useEffect(() => {
    setBlockComments(null);
    if (!listens) return;
    const open = (event: Event) => {
      const detail = (event as CustomEvent<OpenCommentsDetail>).detail;
      if (detail?.pageId !== page.id || takePageThread(detail)) return;
      if (detail.all) openWholeWith(page.id, "discussions", () => openWhole.current());
      else setBlockComments(detail);
    };
    window.addEventListener(OPEN_COMMENTS_EVENT, open);
    return () => window.removeEventListener(OPEN_COMMENTS_EVENT, open);
  }, [listens, page.id, takePageThread]);
  // Suggesting edits, as on the page opened full: its "…" menu and a block's "편집 내용 제안" turn it on where
  // the reader may comment, not on a locked page; the head waits meanwhile.
  const lockedForMe = lock ? lock.lockedForMe : Boolean(page.isLocked);
  const suggesting = useRowPageSuggesting(page.id, "peek", canComment && !lockedForMe && !inlineDatabaseBlockId && page.kind !== "database");
  const headReadOnly = readOnly || suggesting.active;
  // Locked, its description still shows or hides, as on its own page (useDatabaseDescription).
  const lockedOnly = readOnly && canEdit && lockedForMe;
  const description = useDatabaseDescription({
    source: databasePeek && !databaseSource?.linked && !(page.kind === "database" && page.viewBlock === true) ? databaseSource?.source ?? null : null,
    readOnly: suggesting.active || readOnly && !lockedOnly, locked: lockedOnly, onChange: databaseSource?.onChange,
  });

  // A linked database's page heads itself as on its own page: no large name
  // till it has one of its own (linkedDatabasePageHead.ts).
  const linkedHead = page.kind === "database" ? linkedDatabasePageHead(page, databaseSource,
    databasePageNameWrite(page, databaseSource, onPageChange), { onTitleChange, onTitleTyped, onPresentationChange }) : undefined;
  // An unnamed one's name field waits, unseen, for the caret its opening gives the title (InlineDatabasePageTitle nameAsked).
  const [titleAsked] = useState(() => !phone && !inlineDatabaseBlockId && !holdingTyping() && peekTitleTakesCaret());
  // Locked, the page still offers its verification to one who may edit it, as a page opened whole (PageView).
  const verifyControl = suggesting.active || (readOnly && !(canEdit && lockedForMe)) ? undefined : (
    <PageVerifyControl page={page} session={session} unmarked onChange={(change) => onPageChange({ ...page, ...change })} />
  );

  // The page makes room for the peek beside it.
  useSideRowPeekPlace(panelRef, mode === "side", sideWidth, page.id);
  useEffect(() => {
    if (!addTo || !panelRef.current || !isFreshPage(page.id)) return;
    return followFreshPageEdits(panelRef.current, page.id);
  }, [addTo, page.id]);
  useEffect(() => {
    // Focus goes back where a key left it: a peek a press opened — a page
    // block's ⌥ press, the sidebar's "+" — closes to nothing chosen.
    const giveBack = peekFocusReturn(panelRef);
    // Its title takes the caret at its end, what is typed from
    // the opening on waiting for it (caretAtPeekTitle); else the panel takes
    // focus a frame on, unless its title already has it, or typing is held for
    // its new page's title or body — a center one's first button the layer
    // gave it too (peekFocusReturn.ts). A full-page database's title takes it
    // too, once its body has read which database heads it (DATABASE_PEEK_TITLE).
    // An inline database's name takes it too, as it opens editable or is unlocked there (PeekedDatabaseLock).
    const titled = !phone && !holdingTyping() && !peekFieldFocused(panelRef.current);
    const stopCaret = titled ? caretAtPeekTitle(panelRef.current, inlineDatabaseBlockId ? INLINE_DATABASE_PEEK_TITLE
      : page.kind === "database" ? DATABASE_PEEK_TITLE : PEEK_TITLE, true) : () => undefined;
    const frame = window.requestAnimationFrame(() => {
      setEntered(true);
      if (holdingTyping() || peekFieldFocused(panelRef.current)) return;
      panelRef.current?.focus();
    });
    return () => {
      window.cancelAnimationFrame(frame);
      stopCaret();
      giveBack();
    };
    // Its focus is placed once, as the page opens in it.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [page.id]);
  useEffect(() => {
    if (!resizing) return;
    let width = sideWidth;
    function move(event: PointerEvent) {
      if (!resizeStart.current) return;
      width = clampRowPeekWidth(resizeStart.current.startWidth + (resizeStart.current.startX - event.clientX) * resizeStart.current.sign);
      setSideWidth(width);
    }
    function stop() {
      setResizing(false);
      resizeStart.current = null;
    }
    return followPress({
      moved: move,
      released: () => { stop(); storeRowPeekWidth(width); },
      givenUp: () => { stop(); setSideWidth(sideWidth); },
    });
    // The width while dragging starts from the one shown when it began.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [resizing]);

  function commitWidth(next: number) {
    const width = clampRowPeekWidth(next);
    setSideWidth(width);
    storeRowPeekWidth(width);
  }

  function startResize(event: ReactPointerEvent<HTMLDivElement>) {
    if (event.button !== 0) return;
    event.preventDefault();
    resizeStart.current = { startX: event.clientX, startWidth: sideWidth, sign: inlineSign(event.currentTarget) };
    setResizing(true);
  }

  function onResizeKeyDown(event: ReactKeyboardEvent<HTMLDivElement>) {
    if (!["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;
    event.preventDefault();
    const step = event.shiftKey ? 80 : 24;
    if (event.key === inlineStartKey(event.currentTarget)) commitWidth(sideWidth + step);
    else if (event.key !== "Home" && event.key !== "End") commitWidth(sideWidth - step);
    else if (event.key === "Home") commitWidth(rowPeekMinWidth());
    else commitWidth(rowPeekMaxWidth());
  }


  // The body's first line, where the title's Enter or Down moves the caret.
  // The title's Enter takes the body's first line, made where the body is empty.
  const bodyFocus = useRef<((selection: BodyFocus) => void) | null>(null);
  function focusBody(selection: BodyFocus) {
    if (bodyFocus.current) bodyFocus.current(selection);
    else panelRef.current?.querySelector<HTMLElement>("[data-page-peek-body] [contenteditable='true']")?.focus();
  }
  // An empty body's room, under its starter, is the body's own: a press there
  // starts the writing on its first line, as a new page's
  // window from the sidebar's "+", and a row page's (DatabaseRowPage).
  const [bodyEmpty, setBodyEmpty] = useState(false);
  const writeFromRoom = !readOnly && !suggesting.active && bodyEmpty ? {
    "data-writes-from-room": "",
    onMouseDown: (event: ReactMouseEvent) => { if (event.target === event.currentTarget) event.preventDefault(); },
    onClick: (event: ReactMouseEvent) => { if (event.target === event.currentTarget) focusBody("room"); },
  } : undefined;

  const motionState = entered ? "open" : "opening";
  const style = mode === "side" ? ({ "--row-peek-width": `${sideWidth}px` } as CSSProperties) : undefined;
  const view = (
    <>
      {mode === "center" ? (
        <PeekBackdrop data-motion-state={motionState} onClick={onClose} />
      ) : null}
      <aside ref={panelRef} className={sheet.rowPeek} data-mode={mode} data-page-peek={page.id}
        data-motion-state={motionState} data-resizing={resizing ? "true" : undefined} style={style}
        role="dialog" aria-modal={mode === "center" ? true : undefined}
        aria-label={t("pagePeek:label", { title })} tabIndex={-1}>
        {mode === "side" ? (
          <div className={sheet.rowPeekResizeHandle} role="separator" tabIndex={0}
            aria-label={t("databaseView:resizeSidePreview")} aria-orientation="vertical"
            {...rowPeekWidthValues(sideWidth)}
            onPointerDown={startResize} onKeyDown={onResizeKeyDown} />
        ) : null}
        <div ref={fadesWhileTyping} className={sheet.rowPeekTop}>
          <div className={sheet.rowPeekChromeSide} aria-label={t("databaseView:peekOptions", { title })}>
            {mode === "side" ? (
              <button type="button" className={sheet.rowPeekIconAction} data-page-peek-close
                aria-label={t("pagePeek:close")} title={t("pagePeek:close")} onClick={onClose}>
                <DoubleChevronRight size="regular" />
              </button>
            ) : null}
            <button type="button" className={sheet.rowPeekIconAction} data-page-peek-open-page
              aria-label={t("databaseView:openAsFullPage")} title={t("databaseView:openAsFullPage")}
              onClick={() => onOpenMode("full")}
              onAuxClick={(event) => { if (event.button === 1) onOpenMode("new_tab"); }}>
              <OpenAsPage size="small" />
            </button>
            {addTo ? (
              <PagePeekAddTo page={page} pages={actions.pages} session={session} onPageChange={onPageChange} onStatus={actions.onStatus} />
            ) : null}
            {inlineDatabaseBlockId ? <PeekedDatabaseLock blockId={inlineDatabaseBlockId} place={sheet.rowPeekTextAction}
              onUnlocked={() => { if (!phone) caretAtPeekTitle(panelRef.current, INLINE_DATABASE_PEEK_TITLE, true); }} />
              : lock && page.isLocked ? (
              <PagePeekLock page={page} lock={lock} canEdit={canEdit} place={sheet.rowPeekTextAction}
                onUnlockForEveryone={actions.onPageMetadataChange
                  ? () => actions.onPageMetadataChange(page, { isLocked: false }, new AbortController().signal) : undefined} />
            ) : null}
            <RowPeekViewOptions mode={mode} onOpenMode={onOpenMode} />
          </div>
          <PagePeekActions {...actions} page={page} session={session} canEdit={canEdit} onPageChange={onPageChange}
            onPresentationChange={onPresentationChange} onOpenFullPage={() => onOpenMode("full")} suggesting={suggesting.control}
            inlineDatabase={inlineDatabaseBlockId ? { blockId: inlineDatabaseBlockId, title } : undefined} />
        </div>
        <div className={`${sheet.rowPeekScroll} nscroll`} data-page-scroll>
          {inlineDatabaseBlockId ? (
            <div className={sheet.rowPeekDoc} data-inline-database-peek={inlineDatabaseBlockId}>
              <section className={sheet.rowPeekEditor} data-page-peek-body aria-label={title}>
                {/* In the peek: its view press leaves the address and the window's title alone (useDatabaseViewController). */}
                <PeekedInlineDatabaseContext.Provider value={inlineDatabaseBlockId}>
                  <RowPageBodyEditor key={`${page.id}:${inlineDatabaseBlockId}`} session={session} rowId={page.id} workspaceId={page.workspaceId}
                    readOnly={readOnly} ownPage onlyBlockId={inlineDatabaseBlockId} peek={mode} onOpenedDatabase={setOpenedDatabase} />
                </PeekedInlineDatabaseContext.Provider>
              </section>
            </div>
          ) : <>
          <PageCover page={page} compact readOnly={headReadOnly} onChange={onPresentationChange} /><div data-page-outline-slot />
          <div ref={docRef} className={sheet.rowPeekDoc} data-peek-mode={mode} data-has-cover={page.cover ? "true" : "false"}
            data-database-peek={databasePeek} data-database-head-read={databasePeek !== "database" || databaseSource ? "" : undefined}
            data-font={page.font ?? "default"} data-small-text={Boolean(page.smallText)} data-full-width={Boolean(page.fullWidth)}>
            {linkedHead ? (
              <InlineDatabasePageTitle title={linkedHead.title} titleSpans={linkedHead.titleSpans as TextSpan[] | undefined} icon={linkedHead.icon}
                name="onceNamed" nameAsked={titleAsked} placeholder={linkedHead.placeholder} readOnly={headReadOnly}
                onTitleChange={linkedHead.onTitleChange} onTitleMade={linkedHead.onTitleMade} onTitleShown={linkedHead.onTitleShown} onIconChange={linkedHead.onIconChange}
                uploadTarget={{ workspaceId: page.workspaceId, pageId: page.id }} cover={{ current: page.cover ?? "", onChange: onPresentationChange }}
                description={description} verifyControl={verifyControl} />
            ) : <PageHeader page={page} readOnly={headReadOnly} lockHeld={lockedOnly && !suggesting.active} onTitleChange={onTitleChange} onTitleTyped={onTitleTyped} compact={mode === "side"}
              databaseDescription={databasePeek ? description : undefined}
              onPresentationChange={onPresentationChange} onFocusBody={focusBody} commentsHostId={commentsHostId}
              onOpenComments={pageCommentsAllowed && !databasePeek && canComment && discussionPlace.addInHead ? () => setComposingPageComment(true) : undefined}
              verifyControl={verifyControl} />}
            {/* eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions, jsx-a11y/click-events-have-key-events -- Enter in the title does the same. */}
            <section className={sheet.rowPeekEditor} data-page-peek-body aria-label={title} {...writeFromRoom}>
              {/* Its block menus suggest edits and present from a block, as the page opened full (presentAs). */}
              <RowPageBodyEditor key={page.id} session={session} rowId={page.id} workspaceId={page.workspaceId}
                readOnly={readOnly} lockKeeps={lockedOnly} ownPage tableOfContentsDisplay={page.tableOfContentsDisplay} focusRef={bodyFocus}
                fullPageDatabase={databasePeek === "database"} wiki={databasePeek === "wiki" ? page : undefined}
                onDatabaseSource={databasePeek ? setDatabaseSource : undefined}
                suggesting={suggesting.active} peek={mode} onSuggestingChange={suggesting.control?.onChange}
                onCanSuggestChange={suggesting.onBodyCanSuggest} presentAs={page} onDatabaseStarted={() => onOpenMode("full")}
                onContentChange={(hasContent) => {
                  setBodyEmpty(!hasContent);
                  // The page list's icons of it (an empty document or a lined one) follow, as the open page's do.
                  if (page.kind !== "database" && page.hasContent !== hasContent) onPageChange({ ...page, hasContent });
                }} />
            </section>
          </div>
          </>}
        </div>
      </aside>
      {pageDiscussionShown ? (
        <CommentsPanel key={`page-discussion:${page.id}`} inline sideOnly={discussionPlace.sideOnly} inlineHostId={commentsHostId} autoFocus={composingPageComment}
          pageId={page.id} workspaceId={page.workspaceId} blockId={null} organizationId={organizationId} session={session}
          activeCommentId={askedThread.commentId} activeQuiet={askedThread.quiet}
          canEditPage={canEdit} canComment={canComment} onClose={() => setComposingPageComment(false)} onStatus={actions.onStatus} />
      ) : null}
      {session && listens ? <KeptNewComment key={page.id} on={page.id} session={session} canComment={canComment} onStatus={actions.onStatus} /> : null}
      {blockComments ? (
        <CommentsPanel key={commentsPanelKey(blockComments)} {...commentsPanelAsks(blockComments)} pageId={page.id} workspaceId={page.workspaceId}
          organizationId={organizationId} session={session} canEditPage={canEdit} canComment={canComment}
          onClose={() => setBlockComments(null)} onStatus={actions.onStatus} />
      ) : null}
    </>
  );
  return typeof document === "undefined" ? view : createPortal(view, document.body);
}

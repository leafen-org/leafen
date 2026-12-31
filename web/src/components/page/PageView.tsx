import type { BodyFocus } from "@/lib/pageTitleFocus";
import type { ProductStatusSink } from "@/lib/productStatus";
import { useCallback, useEffect, useId, useMemo, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { commentServiceFor } from "@/lib/commentService";
import { setDocumentChrome } from "@/lib/documentChrome";
import { useNamedPage } from "@/lib/pageNames";
import { nameTypedForPage } from "@/lib/databaseNamesKept";
import { databasePageNameWrite, linkedDatabasePageHead } from "./linkedDatabasePageHead";
import { usePageFaviconHref } from "./pageFavicon";
import { pageGoesByMadeName, untitledPageDisplayTitle } from "@/lib/pageTitle";
import { matchesKeyboardShortcut } from "@/lib/keyboardShortcuts";
import type { PagePresenceSnapshot } from "@/lib/pagePresenceView";
import type { NativePageMetadataChange } from "@/lib/nativePageMetadata";
import type { PageLockForMe, PageSuggestingControl } from "@/components/RowMenu";
import type { PageBodyReads } from "@/lib/pageBodyStats";
import type { Page, Session } from "@/types";
import type { PageTitleBase } from "@/lib/pageTitleFollow";
import type { TextSpan } from "@/lib/types";
import { WikiDatabaseView, type WikiDatabaseViews } from "../WikiDatabaseView";
import { CommentsPanel } from "../CommentsPanel";
import { AppSidePanel, useAppPanel } from "../apps/AppSidePanel";
import { useCommentLinkOpen } from "../comments/commentLinks";
import { KeptNewComment } from "../comments/KeptNewComment";
import { MarginDiscussions } from "../comments/MarginDiscussions";
import { type DatabaseDescriptionSource, useDatabaseDescription, useTrashedSourcesHead } from "./DatabaseDescription";
import { useInlineDatabaseHeadLocked } from "../database/databaseHeadLock";
import { useInlineDatabaseWindowTitle, type InlineDatabasePage } from "@/lib/inlineDatabaseFullPage";
import { InlineDatabasePageTitle } from "./InlineDatabasePageTitle";
import { usePageCommentSummary } from "./usePageCommentSummary";
import { useAskedPageThread } from "./useAskedPageThread";
import { usePageColumn } from "./usePageColumn";
import {
  OPEN_COMMENTS_EVENT,
  commentsPanelAsks,
  commentsPanelKey,
  openComments,
  useMarginCompose,
  type OpenCommentsDetail,
} from "../comments/commentPanelEvents";
import { useOpenedDiscussions } from "../comments/openedDiscussions";
import { usePageTrashRoot } from "@/lib/pageTrash";
import { editsPageForUpdates } from "@/lib/pageUpdatesOpened";
import { PageTrashBanner } from "./PageTrashBanner";
import { PageArchiveBanner } from "./PageArchiveBanner";
import { PageGuestBand } from "./PageGuestBand";
import { PageTeamspaceArchiveBanner } from "./PageTeamspaceArchiveBanner";
import { PageTemplateBands } from "./PageTemplateBands";
import { PageCover } from "./PageCover";
import {
  PageAnalyticsObserver,
  type PageAnalyticsObservation,
} from "./PageAnalyticsObserver";
import { PageFindBar, selectedTextForPageFind } from "./PageFindBar";
import { PageHeader } from "./PageHeader";
import { PageHeaderBacklinks } from "./PageHeaderBacklinks";
import { ReadFailed } from "@/components/ReadFailed";
import { PageVerifiedBadge, PageVerifyControl, useDatabaseVerification } from "./PageVerification";
import { PageVerifiedLabel } from "./PageVerifiedLabel";
import type { PagePresentationChange } from "./pagePresentation";
import { PageSiteBand, PageTopBands } from "./PageTopBands";
import { LandingPageBanner } from "./LandingPageBanner";
import { useAppFileEditAccess } from "@/components/apps/appFileOpening";
import { PageBar } from "./PageDraftBar";
import { panelOpeningBeside, usePageSidePanel, useUpdatesBesideShown } from "./usePageSidePanel";
import { PageUpdatesSidePanel } from "./PageUpdatesSidePanel";
import { PageBodyLead, readPageBodyLead } from "./pageBodyLead";
import { PageCustomizationContext } from "./pageCustomizationContext";
import styles from "./PageView.module.css";
import { usePageDiscussionPlace } from "./usePageDiscussionPlace";
import { usePageOnlyRead } from "./usePageOnlyRead";
import { usePageScrollPlace } from "@/lib/pageScrollPlace";
import { holdPageScrollHost } from "@/components/shell/pageScrollHost";

export function PageView({
  page,
  children,
  onTitleChange,
  onTitleTyped,
  onPresentationChange,
  onFocusBody,
  publicReadOnly = false, contentLanguage,
  sharedToken,
  publicSiteSlug,
  faviconHref,
  unbranded = false,
  hideTopBar = false,
  topBarActions, topBarPath,
  session, discussionsSession = session,
  pages,
  presence,
  onPageChange,
  favorite = false,
  onFavoriteChange,
  onPageMetadataChange,
  onDuplicatePage,
  databasePage,
  inlineDatabasePage,
  onTrashChange,
  onImport,
  readDocumentStats,
  lockedForMe,
  viewOnly = false,
  accessPending = false,
  canComment = true,
  suggesting,
  lockForMe,
  onStatus,
  organizationId,
  onPageDeleted,
  wikiDatabase,
  databaseDescription,
  workspaceGuest = false,
  landingPage = false,
}: {
  page: Page;
  children: ReactNode;
  /** Saves the title typed in the page's head, with the title it was typed on (PageHeader). */
  onTitleChange: (title: string, base?: PageTitleBase, spans?: TextSpan[]) => unknown;
  /** A title as it is typed, shown before it is saved (PageHeader). */
  onTitleTyped?: (title: string) => void;
  onPresentationChange: (
    change: PagePresentationChange,
    basePage?: Page,
  ) => boolean | Page | void | Promise<boolean | Page | void>;
  onFocusBody: (selection: BodyFocus) => void;
  publicReadOnly?: boolean; /** A published page's language, read from its words (contentLanguage.ts). */ contentLanguage?: string;
  sharedToken?: string;
  publicSiteSlug?: string;
  faviconHref?: string;
  /** A published site with Leafen's branding off; a page shown to the public is named alone in the window either way. */
  unbranded?: boolean;
  hideTopBar?: boolean;
  /** A public page's own tools in its bar (a web link visitor's "댓글"), and its path there (PublicTopBarPath). */
  topBarActions?: ReactNode; topBarPath?: ReactNode;
  session?: Session;
  /** What the page's discussions are read by when no one is signed in on it: a web link's visitor's (visitorDiscussions.ts). */
  discussionsSession?: Session;
  pages?: Page[];
  presence?: PagePresenceSnapshot;
  onPageChange?: (page: Page) => void;
  favorite?: boolean;
  onFavoriteChange?: (favorite: boolean) => Promise<void>;
  onPageMetadataChange?: (
    page: Page,
    change: NativePageMetadataChange,
    signal: AbortSignal,
  ) => Promise<boolean | Page | void>;
  onDuplicatePage?: (page: Page, signal: AbortSignal) => Promise<Page>;
  databasePage?: boolean;
  /** One of the page's inline databases opened alone, as its own page. */
  inlineDatabasePage?: InlineDatabasePage;
  onTrashChange?: (
    page: Page,
    inTrash: boolean,
    signal: AbortSignal,
  ) => Promise<boolean | Page | void>;
  /** Opens the import screen, which imports into the page. */
  onImport?: (page: Page, mode?: "csvMerge") => void;
  readDocumentStats?: (page: Page) => PageBodyReads;
  /** The page's lock stops this person's changes. */
  lockedForMe?: boolean;
  /** This person can view or comment on the page but not change it. */
  viewOnly?: boolean;
  /** What this person may do on the page shown is still being read. */
  accessPending?: boolean;
  /** This person can comment on the page; one who may only view reads its discussions. */
  canComment?: boolean;
  /** Suggesting mode, where the reader may suggest edits to the page's text. */
  suggesting?: PageSuggestingControl;
  lockForMe?: PageLockForMe;
  onStatus?: ProductStatusSink;
  organizationId?: string;
  onPageDeleted?: () => void;
  /** A wiki whose pages are its database's pages: its database's views. */
  wikiDatabase?: WikiDatabaseViews;
  /** The database the page shows as its own, whose description sits under its title: its writes, where the reader may change it. */
  databaseDescription?: DatabaseDescriptionSource;
  /** The viewer is a guest in the page's workspace and reads none of its settings. */
  workspaceGuest?: boolean;
  /** The page is its workspace's landing page and the viewer one who can change it. */
  landingPage?: boolean;
}) {
  const { t } = useTranslation("pageHeader");
  // Its place in each step of the tab's history comes back with the way back (pageScrollPlace.ts).
  const scrollRef = usePageScrollPlace<HTMLDivElement>(page.id);
  // The page area it stands in lays it under the bars over it (pageScrollHost.ts).
  const scrollHostRef = useCallback((scroll: HTMLDivElement | null) => {
    scrollRef.current = scroll;
    const release = holdPageScrollHost(scroll);
    return () => { scrollRef.current = null; release?.(); };
  }, [scrollRef]);
  const [findOpen, setFindOpen] = useState(false);
  const [findFocusTick, setFindFocusTick] = useState(0);
  const [findInitialQuery, setFindInitialQuery] = useState("");
  const discussions = useOpenedDiscussions(), { open: openDiscussions, closeAll: closeAllDiscussions, close: closeDiscussions } = discussions;
  // An app opened beside the page, in the discussions' place.
  const [appPanel, setAppPanel] = useAppPanel();
  // A page in the trash, or under one, reads as it was and takes no edits
  // until the trashed page that holds it is restored.
  const trashRoot = usePageTrashRoot(publicReadOnly ? null : page, pages);
  // "업데이트와 애널리틱스" beside the page.
  const [updatesAsked, setUpdatesPanel] = useState(false);
  const updatesPanel = useUpdatesBesideShown(updatesAsked, editsPageForUpdates(page, trashRoot, !viewOnly), canComment);
  const docRef = useRef<HTMLDivElement>(null);
  usePageColumn(docRef);
  const bodyLead = useCallback(() => readPageBodyLead(docRef.current), []);
  // A wide page shows its block discussions beside its text.
  const [marginDiscussions, setMarginDiscussions] = useState(false);
  const marginCompose = useMarginCompose(), takeMarginCompose = marginCompose.take;
  const analyticsInput: PageAnalyticsObservation | null = publicSiteSlug
    ? { kind: "publicSite", siteSlug: publicSiteSlug, pageId: page.id }
    : sharedToken
      ? { kind: "public", token: sharedToken, pageId: page.id }
      : publicReadOnly
        ? null
        : {
            kind: "member",
            workspaceId: page.workspaceId,
            pageId: page.id,
            // An inline database opened alone is viewed as itself, not its page.
            ...(inlineDatabasePage ? { containerId: inlineDatabasePage.blockId } : {}),
            inTrash: page.inTrash,
          };
  // While suggesting, the page's title, icon and cover stay as they are; locked, its verification is still offered and its "인증됨" still changes (verifyHeld).
  const inTrash = Boolean(trashRoot || inlineDatabasePage?.trashBanner), onlyRead = usePageOnlyRead(page, { userId: session?.user.id, viewOnly, canComment, accessPending, inTrash });
  const verifyHeld = publicReadOnly || inTrash || viewOnly || onlyRead || Boolean(suggesting?.active), readOnly = verifyHeld || Boolean(lockedForMe);
  // An inline database opened alone heads itself under its own lock, as a full page under its page's (databaseHeadLock.ts).
  const headLocked = useInlineDatabaseHeadLocked(inlineDatabasePage);
  useAppFileEditAccess(page.id, !readOnly, !verifyHeld && Boolean(lockedForMe));
  // A view block's page — a dashboard's, or a link's still waiting for its
  // source, opened alone or turned into a page — heads itself with its icon
  // alone, its name in its window and path only.
  const viewBlockPage = inlineDatabasePage ? inlineDatabasePage.viewBlock === true
    : page.kind === "database" && page.viewBlock === true && !databaseDescription?.linked;
  // A description is its database's own page's: a linked view's page, full
  // page or opened alone, neither shows nor offers its source's, nor does a
  // view block's.
  const description = useDatabaseDescription({
    source: databaseDescription?.linked || inlineDatabasePage?.linked || viewBlockPage ? null : databaseDescription?.source ?? null,
    readOnly: verifyHeld, locked: Boolean(lockedForMe) || headLocked, onChange: databaseDescription?.onChange,
  });
  const isWikiRoot = page.isWiki && page.wikiRootId === page.id;
  // A wiki lays its page on the whole canvas and heads it as a database's,
  // its cover a database's too.
  const databaseCanvas = Boolean(databasePage || (isWikiRoot && page.wikiDataSourceId && wikiDatabase));

  // An inline database opened alone names the window after itself, its sources as named now.
  const windowTitle = useInlineDatabaseWindowTitle(inlineDatabasePage) ?? page.title;
  // Its spans say its mentions in the window's title and the bar (closedMentions.ts).
  const windowTitleSpans = (inlineDatabasePage ? inlineDatabasePage.titleSpans : page.titleSpans) as TextSpan[] | undefined;
  // A full-page database whose own sources are all in the trash heads itself with the open view's source.
  const trashedSourcesHead = useTrashedSourcesHead(databaseDescription, session?.user.id);
  const pageName = databasePageNameWrite(page, databaseDescription, onPageChange);
  const pageNameSpans = pageName.spans, writePageName = pageName.write;
  // A full page heading itself so, linked or a view block, keeps its icon,
  // cover and name on the page itself (linkedDatabasePageHead.ts).
  const pageIcon = { icon: page.icon ?? "", iconType: (page.iconType ?? "none") as InlineDatabasePage["icon"]["iconType"], workspaceId: page.workspaceId };
  const linkedPage = inlineDatabasePage ? undefined : linkedDatabasePageHead(page, databaseDescription, pageName, { onTitleChange, onTitleTyped, onPresentationChange });
  const nameWrite = databaseDescription?.onNameChange;
  const viewBlockFullPage: InlineDatabasePage | undefined = !inlineDatabasePage && viewBlockPage ? {
    blockId: "", title: page.title, viewBlock: true, windowTitle: page.title, placeholder: untitledPageDisplayTitle(page), onTitleShown: onTitleTyped,
    icon: pageIcon, cover: page.cover ?? "", coverPosition: page.coverPosition ?? 50, href: "",
    onTitleChange: nameWrite ?
      (title, spans) => nameTypedForPage(page, title, spans as TextSpan[] | undefined,
        nameWrite(title, (spans ?? []) as TextSpan[]), onPageChange) :
      (title) => void onTitleChange(title),
    onIconChange: (icon) => void onPresentationChange(icon),
  } : undefined;
  const fullPageHead = linkedPage ?? viewBlockFullPage;
  const headerDatabase = inlineDatabasePage ?? fullPageHead;
  const databaseVerification = useDatabaseVerification(publicReadOnly ? null : session, page.id, inlineDatabasePage?.blockId);
  const pageFavicon = usePageFaviconHref(page);

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if (!matchesKeyboardShortcut("findInPage", event)) return;
      event.preventDefault();
      setFindInitialQuery(selectedTextForPageFind(docRef.current));
      setFindOpen(true);
      setFindFocusTick((tick) => tick + 1);
    }

    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, []);

  useEffect(() => {
    const frame = window.requestAnimationFrame(() => setFindOpen(false));
    return () => window.cancelAnimationFrame(frame);
  }, [page.id]);

  // The page keeps its docked discussions or updates open (pageSidePanelKept); not an inline database alone, on its holder's page.
  const keptPageId = session && !publicReadOnly && !inlineDatabasePage ? page.id : undefined;
  const sidePanelDocked = usePageSidePanel(discussions.all ? "discussions" : appPanel ? "app" : updatesPanel ? "updates" : null, () => {
    closeAllDiscussions(); setAppPanel(null); setUpdatesPanel(false);
  }, keptPageId);

  // An open thread of the page's own is shown in its discussion under the title; anything else opens in the panel.
  const askedThread = useAskedPageThread(page, session), takePageThread = askedThread.take;
  useEffect(() => {
    const beside = keptPageId ? panelOpeningBeside(keptPageId) : null; // Its updates asked from a peek, or the panel kept open (usePageSidePanel).
    closeDiscussions(); if (beside === "discussions") openDiscussions({ pageId: page.id, blockId: null, all: true });
    setAppPanel(null); setUpdatesPanel(beside === "updates");
    function onOpenComments(event: Event) {
      const detail = (event as CustomEvent<OpenCommentsDetail>).detail;
      if (detail?.pageId !== page.id) return;
      if (takePageThread(detail)) return;
      if (detail.all) setUpdatesPanel(false);
      // A new comment on a wide page is written beside its block, where its card will stand.
      // A visitor's press on its words opens the card there too, to read.
      openDiscussions(detail, { beside: takeMarginCompose(detail, canComment || publicReadOnly) });
    }
    window.addEventListener(OPEN_COMMENTS_EVENT, onOpenComments);
    return () => window.removeEventListener(OPEN_COMMENTS_EVENT, onOpenComments);
  }, [canComment, closeDiscussions, keptPageId, openDiscussions, publicReadOnly, takeMarginCompose, takePageThread, page.id]);
  // A comment's address ("#comment-…") opens its discussion.
  useCommentLinkOpen(session ? commentServiceFor(session, api) : null, page.id);
  // The page's own open threads show under its title whenever it opens;
  // "Add comment" in the header starts one when there are none.
  const pageComments = usePageCommentSummary({ pageId: session ? page.id : undefined, session: session ?? undefined });
  const discussionPlace = usePageDiscussionPlace(page.id, pageComments.open, pageComments.reactions, onStatus);
  const { composing: composingPageComment, setComposing: setComposingPageComment } = discussionPlace;
  // Its place under the title, apart from the same page shown in a peek.
  const commentsHostId = `page-comments-inline-${page.id}-${useId()}`;
  const pageDiscussionShown = page.pageCommentsDisplay !== "off" && Boolean(session) && discussionPlace.shown;

  const outlineEnabled = page.tableOfContentsDisplay !== "off" && !(databaseDescription && !isWikiRoot) && !inlineDatabasePage;
  const customization = useMemo(() => ({ outlineEnabled }), [outlineEnabled]);
  return (
    <PageCustomizationContext.Provider value={customization}>
    <PageBodyLead.Provider value={bodyLead}>
      <PageWindowChrome pageId={page.id} typedFor={inlineDatabasePage ? null : page.id} title={windowTitle} titleSpans={windowTitleSpans}
        untitled={untitledPageDisplayTitle(page)} iconHref={faviconHref || pageFavicon} plain={publicReadOnly || unbranded} />
      {analyticsInput ? <PageAnalyticsObserver input={analyticsInput} /> : null}
      {!hideTopBar ? (
        <PageBar
          // An inline database opened alone names itself in its bar.
          title={inlineDatabasePage ? windowTitle : page.title}
          titleSpans={windowTitleSpans}
          standalone={publicReadOnly}
          screenActions={topBarActions} crumbs={topBarPath}
          page={publicReadOnly ? undefined : page} named={page} madeTitle={pageGoesByMadeName(page, databaseDescription?.generatedPageTitle)}
          pages={pages}
          presence={presence}
          session={session}
          // A database has no page discussions of its own: its bar has no comments.
          onOpenComments={session && !inlineDatabasePage ? () => { setAppPanel(null); setUpdatesPanel(false); openDiscussions({ pageId: page.id, blockId: null, all: true }); } : undefined}
          onPageChange={onPageChange}
          favorite={favorite}
          onFavoriteChange={onFavoriteChange}
          onPresentationChange={onPresentationChange}
          onPageMetadataChange={onPageMetadataChange}
          onDuplicatePage={onDuplicatePage}
          databasePage={databasePage && linkedPage ? "linked" : databasePage}
          // A linked database is exported as itself, its block or its full
          // page, which the server reads as its source named after it — not by one its source is closed to.
          exportDatabase={databasePage && databaseDescription?.source ? (inlineDatabasePage?.linked
            ? { id: inlineDatabasePage.blockId, title: windowTitle, linked: true }
            : linkedPage ? { id: page.id, title: windowTitle, linked: true }
              : { id: databaseDescription.source.id, title: databaseDescription.source.title }) : undefined}
          inlineDatabase={inlineDatabasePage?.blockId}
          trailingCrumb={inlineDatabasePage ? { id: inlineDatabasePage.blockId, label: windowTitle, icon: inlineDatabasePage.icon, href: inlineDatabasePage.href } : undefined}
          // Its "인증됨" after its path: a database opened alone has its own (useDatabaseVerification).
          verifiedMark={publicReadOnly || !session ? (inlineDatabasePage ? undefined : <PageVerifiedLabel page={page} />) : !inlineDatabasePage ? (
            <PageVerifiedBadge page={page} session={session} organizationId={organizationId}
              readOnly={verifyHeld} inTrash={inTrash} onChange={(change) => onPageChange?.({ ...page, ...change })} />
          ) : databaseVerification && !databaseVerification.failed ? (
            <PageVerifiedBadge page={databaseVerification.fields} session={session} organizationId={organizationId}
              readOnly={readOnly} inTrash={inTrash} onChange={databaseVerification.onChange} />
          ) : undefined}
          onTrashChange={onTrashChange}
          onImport={onImport}
          readDocumentStats={readDocumentStats}
          lockForMe={lockForMe}
          canEdit={!viewOnly}
          accessPending={accessPending}
          suggesting={suggesting}
          onStatus={onStatus}
          onClosePanel={!sidePanelDocked ? undefined : discussions.all ? closeAllDiscussions : appPanel ? () => setAppPanel(null)
            : updatesPanel ? () => setUpdatesPanel(false) : undefined}
          commentsPanelOpen={Boolean(discussions.all)}
          onOpenUpdatesPanel={session && pages ? () => { closeDiscussions(); setAppPanel(null); setUpdatesPanel(true); } : undefined}
          onOpenAppPanel={session ? (appId) => { closeDiscussions(); setUpdatesPanel(false); setAppPanel(appId); } : undefined}
        />
      ) : null}
      {!hideTopBar && !publicReadOnly && session ? (
        <PageTopBands session={session} workspaceId={page.workspaceId} pageId={page.id} guest={workspaceGuest} trashed={Boolean(trashRoot)} />
      ) : null}
      {!hideTopBar && !publicReadOnly && session && landingPage ? <LandingPageBanner session={session} workspaceId={page.workspaceId} pageId={page.id} /> : null}
      {!publicReadOnly && pages ? <PageTemplateBands page={page} pages={pages} session={session} viewOnly={viewOnly} /> : null}
      {!publicReadOnly && session && pages ? <PageTeamspaceArchiveBanner page={page} pages={pages} session={session} /> : null}
      <PageFindBar
        focusTick={findFocusTick}
        initialQuery={findInitialQuery}
        onClose={() => setFindOpen(false)}
        open={findOpen}
        pageId={page.id}
        revision={`${page.revision}:${page.cursor}:${page.updatedAt}`}
        rootRef={docRef}
      />
      <div ref={scrollHostRef} data-page-scroll className={`${styles.scroll} nscroll`}
        data-side-panel={session && sidePanelDocked ? "true" : undefined} data-database-canvas={databaseCanvas ? "true" : undefined}>
        {/* A guest's band first, then an archived page's: both go up with the page. */}
        {!publicReadOnly && session && pages ? <>
          <PageGuestBand session={session} workspaceId={page.workspaceId} />
          <PageArchiveBanner page={page} pages={pages} session={session} onPageMetadataChange={onPageMetadataChange} />
        </> : null}
        {trashRoot && session ? <>
          <PageTrashBanner
            page={page} pages={pages}
            trashRoot={trashRoot}
            session={session}
            onPageMetadataChange={onPageMetadataChange}
            onPageDeleted={onPageDeleted}
          />
          {hideTopBar ? null : <PageSiteBand session={session} workspaceId={page.workspaceId} pageId={page.id} guest={workspaceGuest} />}
        </> : inlineDatabasePage?.trashBanner ?? null}
        {/* An inline database opened alone shows its own cover, not the page's. */}
        {inlineDatabasePage ? (
          <PageCover page={{ ...page, cover: inlineDatabasePage.cover, coverPosition: inlineDatabasePage.coverPosition }}
            onChange={(change) => inlineDatabasePage.onCoverChange?.({ cover: change.cover, coverPosition: change.coverPosition })}
            readOnly={readOnly || headLocked || !inlineDatabasePage.onCoverChange} database />
        ) : <PageCover page={page} onChange={onPresentationChange} readOnly={readOnly} database={databaseCanvas} />}<div data-page-outline-slot />
        <div
          ref={docRef}
          className={styles.doc}
          // The page's frame reads as the app does (its handles, menus, head
          // buttons, icon and tables, lib/readingDirection); each text takes
          // its direction from its words (lib/textDirection).
          data-page-search-root lang={contentLanguage || undefined}
          data-has-cover={(inlineDatabasePage ? inlineDatabasePage.cover : page.cover) ? "true" : "false"}
          data-kind={inlineDatabasePage ? "database" : "page"}
          data-inline-database-page={inlineDatabasePage ? "true" : undefined}
          data-database-page={databaseCanvas ? "true" : undefined}
          data-font={page.font}
          data-small-text={page.smallText ? "true" : "false"}
          data-full-width={page.fullWidth ? "true" : "false"}
          data-margin-discussions={marginDiscussions ? "true" : undefined}
          data-all-discussions={discussions.all ? "true" : undefined}
          data-public-read-only={publicReadOnly ? "true" : undefined} data-only-read={onlyRead ? "true" : undefined}
        >
          {headerDatabase ? (
            <InlineDatabasePageTitle title={headerDatabase.title} titleSpans={headerDatabase.titleSpans as TextSpan[] | undefined} icon={headerDatabase.icon}
              name={headerDatabase.viewBlock ? "none" : headerDatabase.linked || inlineDatabasePage?.onceNamed ? "onceNamed" : "shown"} placeholder={headerDatabase.placeholder}
              readOnly={readOnly || headLocked} nameTarget={headerDatabase.nameTarget} onTitleChange={headerDatabase.onTitleChange}
              onTitleMade={headerDatabase.onTitleMade} onTitleShown={headerDatabase.onTitleShown} onIconChange={headerDatabase.onIconChange} uploadTarget={{ workspaceId: page.workspaceId, pageId: page.id }}
              cover={fullPageHead ? { current: page.cover ?? "", onChange: onPresentationChange } : inlineDatabasePage?.onCoverChange
                ? { current: inlineDatabasePage.cover, onChange: inlineDatabasePage.onCoverChange } : undefined}
              description={description}
              verifyControl={fullPageHead ? (session && !verifyHeld ? (
                <PageVerifyControl page={page} session={session} onChange={(change) => onPageChange?.({ ...page, ...change })} />
              ) : undefined) : session && !readOnly && databaseVerification && !databaseVerification.failed ? (
                <PageVerifyControl page={databaseVerification.fields} session={session} onChange={databaseVerification.onChange} />
              ) : undefined}
              verificationNote={!fullPageHead && session && databaseVerification?.failed ? (
                <ReadFailed message={t("pageHeader:verify.loadFailed")} onRetry={databaseVerification.retry} />
              ) : undefined} />
          ) : <PageHeader
            page={trashedSourcesHead ? { ...page, title: trashedSourcesHead.title, titleSpans: trashedSourcesHead.spans }
              : pageGoesByMadeName(page, databaseDescription?.generatedPageTitle) ? { ...page, title: "" } : page}
            titlePlaceholder={trashedSourcesHead?.placeholder ?? (pageGoesByMadeName(page, databaseDescription?.generatedPageTitle) ? t("pageHeader:addTitle") : undefined)}
            databaseDescription={databaseDescription ? description : undefined}
            databaseHead={Boolean(databaseDescription)}
            // Its name is read the same way by whoever opens it — owner, guest, a web link's or site's visitor.
            databaseName={trashedSourcesHead ? { spans: trashedSourcesHead.spans, onChange: trashedSourcesHead.onChange ?? (() => {}) }
              : databaseDescription?.named && !pageGoesByMadeName(page, databaseDescription.generatedPageTitle) ? {
              spans: databaseDescription.source?.titleSpans as TextSpan[] | undefined,
              onChange: (title, spans, typedOn) => nameTypedForPage(page, title, spans, databaseDescription.onNameChange?.(title, spans, typedOn), onPageChange),
            } : databaseDescription?.pageName && !databaseDescription.linked ? { spans: pageNameSpans, onChange: writePageName ?? (() => {}) } : undefined}
            onTitleChange={onTitleChange}
            onTitleTyped={onTitleTyped}
            onPresentationChange={onPresentationChange}
            onFocusBody={onFocusBody}
            readOnly={readOnly} lockHeld={!verifyHeld && readOnly}
            staticReadOnlySemantics={Boolean(publicSiteSlug)}
            // A full-page database takes no page comment.
            onOpenComments={page.pageCommentsDisplay !== "off" && session && canComment && !onlyRead && !trashRoot && discussionPlace.addInHead && !databaseDescription
              ? () => setComposingPageComment(true) : undefined}
            // A phone's tools in the title start one in a sheet, a discussion under the title or not (CommentsPanel).
            onStartComment={page.pageCommentsDisplay !== "off" && session && canComment && !onlyRead && !trashRoot && !databaseDescription
              ? () => openComments({ pageId: page.id, blockId: null, compose: true }) : undefined}
            commentsHostId={commentsHostId}
            verifyControl={session && !verifyHeld ? (
              <PageVerifyControl page={page} session={session}
                onChange={(change) => onPageChange?.({ ...page, ...change })} />
            ) : undefined}
            backlinks={!publicReadOnly && session && pages ? (
              <PageHeaderBacklinks
                page={page}
                pages={pages}
                session={session}
                onPageChange={onPageChange}
              />
            ) : undefined}
          />}
          {isWikiRoot && page.wikiDataSourceId && wikiDatabase ? (
            <WikiDatabaseView root={page} wiki={wikiDatabase}>{children}</WikiDatabaseView>
          ) : children}
          {page.inlineCommentsDisplay !== "minimal" && discussionsSession && !inlineDatabasePage ? (
            <MarginDiscussions pageId={page.id} session={discussionsSession} workspaceId={page.workspaceId}
              canEditPage={!viewOnly} canComment={canComment} compose={marginCompose.compose} onComposeClose={marginCompose.closeCompose} onStatus={onStatus}
              onActiveChange={setMarginDiscussions} onFitChange={marginCompose.setRoom} />
          ) : null}
        </div>
      </div>
      {session && !publicReadOnly && !inlineDatabasePage ? <KeptNewComment key={page.id} on={page.id} session={session} canComment={canComment} onStatus={onStatus} /> : null}
      {discussionsSession ? [discussions.all, discussions.one?.asked].map((asked) => asked ? (
        <CommentsPanel
          key={commentsPanelKey(asked)}
          {...commentsPanelAsks(asked)}
          pageId={asked.pageId}
          docked={asked.all && sidePanelDocked}
          workspaceId={page.workspaceId}
          organizationId={organizationId}
          session={discussionsSession}
          canEditPage={!viewOnly}
          canComment={canComment}
          onClose={asked.all ? closeAllDiscussions : discussions.closeOne}
          onStatus={onStatus}
        />
      ) : null) : null}
      {session && appPanel && (!discussions.all || sidePanelDocked)
        ? <AppSidePanel key={`${page.id}:${appPanel}`} session={session} appId={appPanel} pageId={page.id} workspaceId={page.workspaceId} organizationId={organizationId}
          docked={sidePanelDocked} hidden={Boolean(discussions.all)} onClose={() => setAppPanel(null)} /> : null}
      {session && pages && updatesPanel && !discussions.all && !appPanel ? (
        <PageUpdatesSidePanel key={page.id} page={page} pages={pages} session={session} canEdit={!viewOnly}
          database={inlineDatabasePage ? { blockId: inlineDatabasePage.blockId, title: windowTitle, href: inlineDatabasePage.href,
            sourceId: inlineDatabasePage.sourceId, titleLabel: inlineDatabasePage.titleLabel } : undefined}
          onClose={() => setUpdatesPanel(false)} onPageChange={onPageChange} onStatus={onStatus} />
      ) : null}
      {session && pageDiscussionShown ? (
        <CommentsPanel
          key={`page-discussion:${page.id}`}
          inline sideOnly={discussionPlace.sideOnly}
          inlineHostId={commentsHostId}
          autoFocus={composingPageComment}
          activeCommentId={askedThread.commentId}
          activeQuiet={askedThread.quiet}
          pageId={page.id}
          workspaceId={page.workspaceId}
          blockId={null}
          organizationId={organizationId}
          session={session}
          canEditPage={!viewOnly}
          canComment={canComment}
          onClose={() => setComposingPageComment(false)}
          onStatus={onStatus}
        />
      ) : null}
    </PageBodyLead.Provider>
    </PageCustomizationContext.Provider>
  );
}

/**
 * Names the window after the page: a title being typed in its field as it is
 * typed, which draws this alone and not the page (lib/pageNames.ts).
 */
function PageWindowChrome({ pageId, typedFor, title, titleSpans, untitled, iconHref, plain }: {
  pageId: string;
  /** The page whose typed title names the window, none where the window is named otherwise (an inline database opened alone). */
  typedFor: string | null;
  title: string;
  titleSpans?: TextSpan[];
  untitled: string;
  iconHref: string;
  plain: boolean;
}) {
  const shown = useNamedPage(typedFor ? { id: typedFor, title } : null)?.title ?? title;
  useEffect(() => {
    setDocumentChrome({ title: shown || untitled, titleSpans, iconHref, plain, pageId });
  }, [iconHref, pageId, plain, shown, titleSpans, untitled]);
  return null;
}

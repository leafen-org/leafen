"use client";

import { notifyLevelChosenKey } from "@/components/comments/notifyLevelWords";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { usePageFullAccess, usePageHeldBy } from "@/lib/pageActionAccessContext";
import { requestReadLogDialog } from "@/lib/readLog";
import { pageChangeLanded, sayPageChangeFailure } from "@/lib/pageChangeFailureWords";
import type { ProductStatusSink } from "@/lib/productStatus";
import { type RefObject, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { readDatabasePageViews } from "@/lib/databasePageLink";
import type { NativePageMetadataChange } from "@/lib/nativePageMetadata";
import { pageDuplicationRefusal, type PageDuplicationOptions } from "@/lib/pageDuplicationService";
import { offlinePagePinService } from "@/lib/offlinePagePins";
import { lockedForMeHere } from "@/lib/pageUnlockSession";
import { pageArchiveRoot, pageLookup } from "@/lib/pageArchive";
import { createPageAnalyticsPanelService } from "@/lib/pageAnalyticsPanelService";
import { editsPageForUpdates, useOpensPageUpdates } from "@/lib/pageUpdatesOpened";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { titleWithClosedMentions } from "@/lib/closedMentions";
import { editorName } from "@/lib/peopleDirectory";
import { usePeopleDirectoryRevision } from "@/lib/workspacePeopleDirectory";
import { useProductToast } from "@/lib/productToast";
import { pageBusyNoticeKey } from "@/lib/pageBusy";
import { openPageBodyReads, pageContentReads, type PageBodyReads } from "@/lib/pageBodyStats";
import { usePageBodyWords } from "@/lib/pageBodyWords";
import { pushRoute } from "@/lib/router";
import { pageTrashRoot, routeLeavingTrashed } from "@/lib/pageTrash";
import type { Page, Session } from "@/types";
import { api } from "@/api";
import type { PageNotificationLevel } from "@/notificationSettingsApi";
import type { PageExportChoice } from "./PageExportDialog";
import type { PagePresentationChange } from "./page/pagePresentation";
import { usePageMenu } from "./PageMenu";
import { useRowMenuGroups } from "./RowMenuActions";
import { useRowMenuApps } from "./RowMenuApps";
import { RowMenuDeveloper } from "./RowMenuDeveloper";
import { RowMenuDialogs } from "./RowMenuDialogs";
import { RowMenuEditedFoot } from "./RowMenuEditedFoot";
import { RowMenuPhoneSheet, RowMenuPhoneSidebarSheet, type RowMenuPhoneActions } from "./RowMenuPhoneSheet";
import { TouchSheetLayout, useSidebarLayout } from "@/components/shell/AppShell";
import { pageEditedActivity, useMenuLastEdit } from "@/lib/pageEditedActivity";
import { RowMenuSidebarActions } from "./RowMenuSidebarActions";
import { useRowMenuDatabaseBlock } from "./useRowMenuDatabaseBlock";
import { RowMenuNotifySubmenu, usePageConnections, notifyValueKey } from "./RowMenuSubmenus";
import { RowMenuConnectionsSubmenu } from "./RowMenuConnections";
import { openInPlaceOf, openPagePeek } from "@/lib/pagePeek";
import styles from "./RowMenu.module.css";
import { PageActionSearch } from "./PageActionSearch";
import { confirmDatabasePageTrashWithSprints, readDatabasePageTrashAhead } from "./editor/databaseBlockRemoval";
import { takeNoticedBack, trashAlong } from "./editor/pageChangeSteps";
import { requestPageUndo } from "./editor/pageUndo";
import { requestPageLayoutBuilder } from "@/lib/databasePageLayout";
import { useDeveloperMode } from "@/lib/developerMode";
import { canPresentPage, requestPresentation } from "@/lib/pageSlides";
import { archivesPages, copiesPageContents, pageMenuGuestRows } from "@/lib/pageReaderChrome";
import { NativeActionMenu, NativeMenuHeader, NativeMenuSection } from "@/lib/nativeActionMenu";
import { withLoadDeadline } from "@/lib/lazyScreen";
import { databaseMenuGuide, PlacedPageMenu } from "./RowMenuPlaced";
import { useRowMenuSharedHandlers } from "./useRowMenuSharedHandlers";
import { wikiStillTurning } from "@/lib/turningWikis";
import { useGuestRowMenu } from "./useGuestRowMenu";

type MetadataResult = boolean | Page | void;
/** Unlocking a locked page for oneself only, and locking it again. */
export type PageLockForMe = { unlockedForMe: boolean; change: (unlocked: boolean) => Promise<void> };
/** Suggesting mode on the page, where the reader may suggest edits to its text. */
export type PageSuggestingControl = { active: boolean; onChange: (active: boolean) => void };
/** A page's menu on a touch screen wider than a phone's is the phone's "작업" sheet in its middle, its page's "⋯" and a database page's alike (TouchSheetLayout); a sidebar row's keeps its own. */
export const RowMenu = (props: Parameters<typeof PageRowMenu>[0]) => props.variant === "sidebar" ? <PageRowMenu {...props} /> : <TouchSheetLayout><PageRowMenu {...props} /></TouchSheetLayout>;

function PageRowMenu({
  anchor,
  opener,
  lockForMe,
  page,
  pages,
  session,
  onClose,
  onPageChange,
  favorite = false,
  onFavoriteChange,
  onPresentationChange,
  onPageMetadataChange,
  onDuplicatePage,
  databasePage,
  exportDatabase,
  inlineDatabase,
  onTrashChange,
  onImport,
  readDocumentStats,
  onRename,
  canEdit,
  accessKnown = true,
  variant = "page",
  favoritesList = false,
  suggesting,
  onStatus,
  initialPanel,
  onOpenUpdatesPanel,
  onOpenAppPanel,
  onShare,
  ahead = false,
}: {
  anchor?: { x: number; y: number } | null;
  /** The bar's "…" it hangs from where it opens at no point (the focused control when none is given). */
  opener?: RefObject<HTMLElement | null>;
  /** The page lock as it applies to this person, where they can unlock it for themselves. */
  lockForMe?: PageLockForMe;
  page: Page;
  pages: Page[];
  session: Session;
  onClose: () => void;
  onPageChange?: (page: Page) => void | Promise<void>;
  favorite?: boolean;
  onFavoriteChange?: (favorite: boolean) => Promise<void>;
  onPresentationChange?: (
    change: PagePresentationChange,
    basePage?: Page,
  ) => boolean | Page | void | Promise<boolean | Page | void>;
  onPageMetadataChange?: (
    page: Page,
    change: NativePageMetadataChange,
    signal: AbortSignal,
  ) => Promise<MetadataResult>;
  onDuplicatePage?: (page: Page, signal: AbortSignal, options?: PageDuplicationOptions & { onOpened?: (copy: Page) => void }) => Promise<Page>;
  // A full-page database may be duplicated without its rows; "linked" a
  // linked database's page, whose lock locks its views.
  databasePage?: boolean | "linked";
  /**
   * The database a database page shows, which its HTML and Markdown & CSV
   * export (its data source and name); a linked one's, itself (its block, or
   * its page as a full page), exported in every format as its source named
   * after it.
   */
  exportDatabase?: { id: string; title: string; linked?: boolean };
  /** The block of an inline database opened alone, which the menu works on in place of its page. */
  inlineDatabase?: string;
  onTrashChange?: (page: Page, inTrash: boolean, signal: AbortSignal) => Promise<MetadataResult>;
  /** Opens the import screen, which imports into the page. */
  onImport?: (page: Page, mode?: "csvMerge") => void;
  readDocumentStats?: (page: Page) => PageBodyReads;
  onRename?: () => void;
  /** The reader may change the page; a view-only page's menu offers no changes. */
  canEdit: boolean;
  /** Whether canEdit comes from a read of the person's access; until then a sidebar menu names no one. */
  accessKnown?: boolean;
  /** A sidebar page's own short menu, or the page's full one. */
  variant?: "page" | "sidebar";
  /** The sidebar row is in the favorites, whose short menu has no duplicate or trash. */
  favoritesList?: boolean;
  suggesting?: PageSuggestingControl;
  onStatus?: ProductStatusSink;
  /** Opens straight at the page's updates, as the top bar's edited time does, or its export window (the app's 파일 › 인쇄). */
  initialPanel?: "updates" | "export";
  /** Opens the page's updates beside it; only the open page's own menu has it. */
  onOpenUpdatesPanel?: () => void;
  /** Opens an app beside the page; only the open page's own menu has it. */
  onOpenAppPanel?: (appId: string) => void;
  /** Opens the page's share, from a phone's sheet. */
  onShare?: () => void;
  /** Drawn ahead and hidden (TopBarPageMenu): it takes no layer and no focus until it shows. */
  ahead?: boolean;
}) {
  const { t } = useTranslation(["rowMenu", "topBar", "common", "syncStatusBadge"]);
  const { notify, dismissMessage } = useProductToast();
  // What holds the page's changes back for now is why the menu is short.
  const held = usePageHeldBy(page.id);
  // The foot names who edited last once the people directory knows them.
  usePeopleDirectoryRevision();
  const [busy, setBusy] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);
  const databaseBlock = useRowMenuDatabaseBlock({ blockId: inlineDatabase, canEdit, menuRef, onClose, notify });
  const lockedForMe = databaseBlock ? databaseBlock.lockedForMe : (lockedForMeHere(page) && !lockForMe?.unlockedForMe) || !canEdit;
  // Moving asks the page's full access.
  const fullAccess = usePageFullAccess(page.id, canEdit);
  const [offlinePinned, setOfflinePinned] = useState(false);
  const [historyOpen, setHistoryOpen] = useState(false);
  const [historyVersionId, setHistoryVersionId] = useState<string | undefined>();
  const [analyticsOpen, setAnalyticsOpen] = useState<false | "updates" | "analytics">(initialPanel === "updates" ? "updates" : false);
  const analyticsService = useMemo(() => (session ? createPageAnalyticsPanelService(session) : null), [session]);
  const [exportOpen, setExportOpen] = useState(initialPanel === "export");
  const [notifyLevel, setNotifyLevel] = useState<PageNotificationLevel | null>(null);
  const [notifyReadFailed, setNotifyReadFailed] = useState(false);
  const [notifyAttempt, setNotifyAttempt] = useState(0);
  const searchRef = useRef<HTMLInputElement>(null);
  const operationRef = useRef<AbortController | null>(null);
  // The page menu's search, and the rows open beside it.
  const [query, setQuery] = useState("");
  const pageMenu = usePageMenu(query);
  const connections = usePageConnections(page, session, variant === "page" && canEdit);
  // Its mentions as a plain title says them (closedMentions.ts).
  const title = titleWithClosedMentions(page.title, page.titleSpans) || untitledPageDisplayTitle(page);
  const archiveRoot = pageArchiveRoot(page, pageLookup(pages));
  // The page's own menu on a page in the trash keeps its updates, export and foot alone (useRowMenuGroups).
  const trashRoot = variant === "page" ? pageTrashRoot(page, pageLookup(pages)) : null, trashed = Boolean(trashRoot);
  const archiveState = !archiveRoot ? "active" : archiveRoot.id === page.id ? "archived" : "inherited";
  // A locked page offers no 보관, its sidebar menus neither; an archived one can still come back.
  const archiveHiddenByLock = lockedForMeHere(page) && !lockForMe?.unlockedForMe && archiveState === "active";
  // A page open in a peek counts the body shown there (pageBodyStats.ts); a menu drawn ahead none yet, a long body once painted (usePageBodyWords).
  // A database's menus end without a word count, its description or not, and a wiki's.
  const counted = !ahead && !(page.kind === "database" || databaseBlock || (page.isWiki && page.wikiRootId === page.id));
  const words = usePageBodyWords(() => readDocumentStats?.(page) ?? openPageBodyReads(page.id) ?? pageContentReads(page.content ?? ""), counted, page.id) ?? 0;
  // What had focus as it opened, which a bar's menu hangs from (RowMenuPlaced); one drawn ahead
  // (TopBarPageMenu) opens as it shows.
  const [focusedAtOpen, setFocusedAtOpen] = useState<Element | null | undefined>(() => ahead ? undefined : typeof document === "undefined" ? null : document.activeElement);
  if (!ahead && focusedAtOpen === undefined) setFocusedAtOpen(document.activeElement);
  const hangsFrom = () => opener?.current ?? (focusedAtOpen instanceof HTMLElement && focusedAtOpen !== document.body ? focusedAtOpen : null);

  const close = useCallback(() => {
    operationRef.current?.abort();
    operationRef.current = null;
    onClose();
  }, [onClose]);
  const { copyLink, copyContents, openMove, moveOpen, setMoveOpen, moveAnchor, openInNewTab, rename, wiki, toTeamspace } = useRowMenuSharedHandlers({
    page, pages, session, anchor, menuRef, hangsFrom, close, notify, runOperation, runPastMenu, onPageChange, onRename,
  });
  // "업데이트와 애널리틱스" for one who may open them (useOpensPageUpdates), a page in the trash's for one who may bring it back, on its updates: beside the open page from its own menu, else in a window.
  const openAnalytics = !useOpensPageUpdates(page.id, editsPageForUpdates(page, trashRoot, canEdit)) ? undefined : onOpenUpdatesPanel ? () => { close(); onOpenUpdatesPanel(); }
    : analyticsService ? () => setAnalyticsOpen("updates") : undefined;

  const showMenu = !historyOpen && !exportOpen && !analyticsOpen && !moveOpen && !databaseBlock?.moving;
  // Its last edit for its foot, a database alone's its own (useMenuLastEdit).
  const { edited, lastEditorId, via } = useMenuLastEdit(session, page, inlineDatabase, showMenu && accessKnown);
  // A phone's page menu is the "작업" sheet, which keeps its own layer.
  const { phone: phoneSheet } = useSidebarLayout(true);
  const apps = useRowMenuApps({ session, query, onOpenPanel: onOpenAppPanel, onClose: close,
    pageId: variant === "page" && showMenu && !phoneSheet && !trashed ? page.id : undefined });
  const developer = useDeveloperMode();

  useEffect(() => () => {
    operationRef.current?.abort();
    operationRef.current = null;
  }, []);

  // The page's own menu opens at its search field: a letter typed after the top bar's "⋯" goes into its search.
  useEffect(() => {
    if (showMenu && variant === "page") searchRef.current?.focus({ preventScroll: true });
  }, [showMenu, variant]);
  // A sidebar full-page database's views, for its link (databasePageLink.ts); a full-page database's trash question, read while open.
  useEffect(() => {
    if (showMenu && variant === "sidebar") void readDatabasePageViews(session, page);
    return showMenu && page.kind === "database" && !inlineDatabase ? readDatabasePageTrashAhead(session, page.id) : undefined;
  }, [showMenu, variant, page.id, page.kind, session, inlineDatabase]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    const controller = new AbortController();
    setNotifyLevel(null);
    setNotifyReadFailed(false);
    // A page in the trash has no notifications row to fill (useRowMenuGroups).
    if (trashed) return;
    void api.readPageNotificationPreference(session, page.id, controller.signal, inlineDatabase).then((preference) => {
      if (!controller.signal.aborted) setNotifyLevel(preference.level);
    }).catch(() => {
      // The row says it couldn't load, and reads again when chosen.
      if (!controller.signal.aborted) setNotifyReadFailed(true);
    });
    return () => controller.abort();
  }, [notifyAttempt, page.id, inlineDatabase, trashed, session.user.id]);

  useEffect(() => {
    let current = true;
    void offlinePagePinService.read(session.user.id, page.id).then((pinned) => {
      if (current) setOfflinePinned(pinned);
    }).catch(() => {
      if (current) setOfflinePinned(false);
    });
    return () => { current = false; };
  }, [page.id, session.user.id]);

  function runOperation<T>(
    operation: (signal: AbortSignal) => Promise<T>,
    options: {
      closeAfter?: boolean;
      onFailure?: (error: unknown) => void;
      onSuccess?: (result: T) => void | Promise<void>;
    } = {},
  ) {
    if (busy) return;
    operationRef.current?.abort();
    const controller = new AbortController();
    operationRef.current = controller;
    setBusy(true);
    void operation(controller.signal).then(async (result) => {
      if (operationRef.current !== controller || controller.signal.aborted) return;
      await options.onSuccess?.(result);
    }).catch((error) => {
      if (
        operationRef.current === controller
        && !controller.signal.aborted
        && !(error instanceof DOMException && error.name === "AbortError")
      ) options.onFailure?.(error);
    }).finally(() => {
      if (operationRef.current !== controller) return;
      operationRef.current = null;
      setBusy(false);
      if (options.closeAfter !== false) onClose();
    });
  }

  // Archive and trash take the page out of the sidebar row this menu belongs
  // to as soon as they start, so they run past the menu, which closes, and
  // their notice still comes.
  function runPastMenu<T>(operation: (signal: AbortSignal) => Promise<T>, options: {
    onFailure(error: unknown): void;
    onSuccess(result: T): void;
  }) {
    close();
    void operation(new AbortController().signal).then(options.onSuccess, options.onFailure);
  }

  async function exportPage(choice: PageExportChoice, signal: AbortSignal) {
    const adapter = await withLoadDeadline(() => import("./nativeExport"));
    signal.throwIfAborted();
    const database = exportDatabase && { id: exportDatabase.id, title: titleWithClosedMentions(exportDatabase.title), workspaceId: page.workspaceId,
      inline: Boolean(inlineDatabase) || exportDatabase.linked === true };
    await adapter.exportMenuChoice(page, database || null, choice, { session, signal });
    // A file comes down with its window closing and no notice; a PDF says its print window opened, if one did.
    if (choice.format === "pdf" && adapter.pdfOpensPrintWindow()) notify(t("pageExport:printing"), "success");
  }

  // A database may be duplicated without its rows.
  function duplicatePage(options?: { withoutContent?: boolean; toPrivatePages?: boolean }) {
    if (!onDuplicatePage || busy) return;
    // The copy shows in the list as the menu closes (usePageMenuActions); a longer one opens while it is made, and fills
    // in as it goes (lib/pageCopyProgress.ts). A sidebar row's copy opens nowhere: the reader stays on what they were
    // reading, the page the row stands for too; the open page's own menu goes to its copy, a peeked one's in its peek.
    const stay = variant === "sidebar";
    let opened = false, shown = page.id;
    const openCopy = (copy: Page) => {
      opened = true;
      shown = copy.id;
      onPageChange?.(copy);
      openInPlaceOf(page.id, copy.id);
    };
    runPastMenu((signal) => onDuplicatePage(page, signal, { ...options, ...(stay ? {} : { onOpened: openCopy }) }), {
      onFailure: (error) => {
        if (error instanceof DOMException && error.name === "AbortError") return;
        notify(t(pageDuplicationRefusal(error)), "error");
        if (opened) openInPlaceOf(shown, page.id);
      },
      onSuccess: (duplicate) => {
        onPageChange?.(duplicate);
        if (opened || stay) return;
        // Where the copy's caret goes is the page's own rule: a copy of
        // a page with a title and blocks opens without one,
        // an empty or untitled one with it (useEmptyPageTitleCaret).
        openInPlaceOf(page.id, duplicate.id);
      },
    });
  }

  async function trashPage() {
    if (!onTrashChange) return;
    // A database asks first: its pages go with
    // it. One that only links other databases goes at once.
    // The notice offers a page or a database back as "복원하기".
    const database = page.kind === "database";
    let withIt: Page[] = [];
    if (database) {
      close();
      const sprints = await confirmDatabasePageTrashWithSprints(session, page);
      if (!sprints) return;
      withIt = sprints.flatMap((id) => pageLookup(pages)(id) ?? []);
    }
    // The page open going, or the one it is under, shows at once: it leaves the list, and the screen moves
    // on from the page itself or draws the trash's band over a page under it; a refusal brings both back.
    // Restoring brings the person back where they were; else they stay.
    const { next, left, holdsOpen } = routeLeavingTrashed(page, pageLookup(pages));
    if (holdsOpen) onPageChange?.({ ...page, inTrash: true, trashedAt: new Date().toISOString() });
    if (next) pushRoute(next);
    runPastMenu(async (signal) => {
      const result = pageChangeLanded(await onTrashChange(page, true, signal));
      await Promise.all(withIt.map((other) => trashAlong(page.id, (trash) => onTrashChange(other, trash, signal))));
      return result;
    }, {
      onFailure: (error) => {
        sayPageChangeFailure(notify, error, t("rowMenu:toast.couldntMoveToTrash"));
        if (holdsOpen) { onPageChange?.(page); if (left) pushRoute(left); }
      },
      onSuccess: (result) => {
        const trashedPage = typeof result === "object" ? result : { ...page, inTrash: true };
        if (typeof result === "object") onPageChange?.(result);
        notify(t("rowMenu:toast.movedToTrash"), "success", {
          label: t("rowMenu:trashDatabase.restore"),
          onClick: async () => {
            const controller = new AbortController();
            const restored = await takeNoticedBack("trash", page.id, () => onTrashChange(trashedPage, false, controller.signal));
            await Promise.all(withIt.map((other) => onTrashChange({ ...other, inTrash: true }, false, controller.signal)));
            // Refused, it said why (changePageMetadata).
            if (restored === false) return;
            if (typeof restored === "object") onPageChange?.(restored);
            if (left) pushRoute(left);
          },
        });
      },
    });
  }

  function updatePageStyle(change: PagePresentationChange) {
    if (lockedForMe || (!onPageMetadataChange && !onPresentationChange)) return;
    // Each style goes out at once, in order behind the page's earlier changes
    // (the page's metadata queue), so a switch pressed while the last one is
    // still saving lands too and the menu stays live.
    const saving = onPageMetadataChange ? onPageMetadataChange(page, change, new AbortController().signal) : onPresentationChange?.(change, page);
    void Promise.resolve(saving).catch(() => undefined);
  }

  // The menu stays open with the locked page's rows, shown at once as a style's
  // change is (the page's metadata queue), and says nothing more.
  function toggleLock() {
    if (onPageMetadataChange) void onPageMetadataChange(page, { isLocked: !page.isLocked }, new AbortController().signal).catch(() => undefined);
  }

  // An archived page leaves the sidebar, so its notice offers it back as "보관 취소"; it comes
  // at the press with the page's band, and one the server refuses is taken back with the reason.
  function toggleArchive() {
    if (!onPageMetadataChange) return;
    const archiving = archiveState === "active", said = t("rowMenu:toast.archivedPage");
    let archived = page;
    if (archiving) notify(said, "success", { label: t("rowMenu:actions.unarchive"), onClick: async () => {
      const restored = await takeNoticedBack("archive", page.id, () => onPageMetadataChange(archived, { isArchived: false }, new AbortController().signal));
      if (typeof restored === "object") onPageChange?.(restored);
    } });
    runPastMenu(async (signal) => pageChangeLanded(await onPageMetadataChange(page, { isArchived: archiving }, signal)), {
      onFailure: (error) => {
        if (archiving) dismissMessage(said);
        sayPageChangeFailure(notify, error, t(archiving ? "rowMenu:toast.couldntArchivePage" : "rowMenu:toast.couldntUnarchivePage"));
      },
      onSuccess: (result) => {
        if (!archiving || typeof result !== "object") return;
        onPageChange?.(result);
        archived = result;
      },
    });
  }

  // Choosing closes the menu and says what the
  // page now sends, "실행 취소" putting back what it sent before.
  function changeNotifyLevel(level: PageNotificationLevel) {
    if (level === notifyLevel) return;
    const before = notifyLevel;
    const failed = () => notify(t("rowMenu:toast.couldntUpdateNotifications"), "error");
    runPastMenu(() => api.savePageNotificationPreference(session, page.id, level, inlineDatabase), {
      onFailure: failed,
      onSuccess: (preference) => {
        setNotifyLevel(preference.level);
        notify(t(notifyLevelChosenKey(preference.level)), "default", before ? {
            label: t("rowMenu:actions.undo"),
            icon: "none",
            onClick: () => void api.savePageNotificationPreference(session, page.id, before, inlineDatabase)
              .then((back) => setNotifyLevel(back.level), failed),
          } : undefined);
      },
    });
  }

  // The favorites show it at once (pageFavoriteService), the menu closing.
  function toggleFavorite() {
    if (!onFavoriteChange) return;
    runPastMenu(async () => onFavoriteChange(!favorite), {
      onFailure: (error) => sayPageChangeFailure(notify, error, t("rowMenu:toast.couldntUpdateFavorites")), onSuccess: () => undefined,
    });
  }

  function toggleOfflinePin() {
    const next = !offlinePinned;
    setOfflinePinned(next);
    runPastMenu(async () => offlinePagePinService.set(session.user.id, page.id, next), {
      onFailure: () => undefined,
      onSuccess: (result) => onStatus?.(t(result.readiness === "ready"
        ? "topBar:offlinePinReady"
        : result.readiness === "pending"
          ? "topBar:offlinePinPending"
          : "topBar:offlinePinRemoved"), "default"),
    });
  }

  // Only whether the reader is a guest there: the whole list, new with each edit's time, drew the bar's
  // menu put away again with each line made (2026-11-15, its React Aria menu new each time).
  const guest = useProductPagesSelect((pages) => pages?.workspaces?.find(({ id }) => id === page.workspaceId)?.guest === true);
  const { editsAbove, leavesAbove, trash, move, leave, rows: guestRows, turnsWiki, toPrivate, sidebar } = useGuestRowMenu({
    session, page, pages, guest, canEdit, fullAccess, lockedForMe, favoritesList, alone: Boolean(databaseBlock), close });
  const onTrash = trash.offered ? () => void trashPage() : undefined;
  const groups = useRowMenuGroups({
    guest,
    archiveState,
    busy,
    offlinePinned,
    page,
    lockedForMe,
    canEdit,
    canMove: fullAccess,
    databasePage: Boolean(databasePage), trashed,
    onArchive: onPageMetadataChange ? toggleArchive : undefined,
    onCopyLink: copyLink, onCopyContents: copyContents, onDuplicate: () => duplicatePage(),
    onDuplicateWithoutContent: databasePage ? () => duplicatePage({ withoutContent: true }) : undefined,
    // A wiki's page also goes to one's private pages; one under a page, or in a teamspace, closed to the reader only there (duplicatesToPrivate).
    onDuplicateToPrivate: (page.wikiDataSourceId && !page.isWiki) || toPrivate ? () => duplicatePage({ toPrivatePages: true }) : undefined,
    onExport: () => setExportOpen(true),
    onHistory: () => { setHistoryVersionId(undefined); setHistoryOpen(true); },
    onAnalytics: openAnalytics,
    onReadLog: () => { close(); requestReadLogDialog({ workspaceId: page.workspaceId, scope: `page:${page.id}` }); },
    onImport: onImport ? () => { close(); onImport(page); } : undefined,
    onMergeCSV: onImport && (databasePage || (page.isWiki && page.wikiRootId === page.id && page.wikiDataSourceId && !wikiStillTurning(page)))
      ? () => { close(); onImport(page, "csvMerge"); } : undefined,
    onCustomizeLayout: databasePage ? () => { close(); requestPageLayoutBuilder({ pageId: page.id }); } : undefined,
    onPresent: canPresentPage(page.id) ? () => { close(); requestPresentation({ pageId: page.id }); } : undefined,
    onLock: toggleLock,
    lockKind: databasePage === "linked" ? "views" : databasePage && page.kind === "database" ? "database" : "page",
    onMove: openMove,
    notifyLevel,
    onNotifyLevel: changeNotifyLevel,
    onNotifyRetry: notifyReadFailed ? () => setNotifyAttempt((current) => current + 1) : undefined,
    connectionsValue: connections.value,
    onConnections: true,
    onOffline: toggleOfflinePin,
    onPresentationChange: updatePageStyle,
    onTrash,
    suggesting: suggesting?.active,
    onSuggesting: suggesting ? () => { suggesting.onChange(!suggesting.active); close(); } : undefined,
    onUndo: () => { close(); requestPageUndo(page.id); },
    onWiki: wiki,
    panels: {
      notify: (row, onClose) => <RowMenuNotifySubmenu row={row} level={notifyLevel} onLevel={changeNotifyLevel} onClose={onClose} />,
      connections: (row, onClose, onCloseAll) => <RowMenuConnectionsSubmenu row={row} connections={connections} guest={guest} onClose={onClose} onAnswered={onCloseAll} />,
    },
    ...databaseBlock?.groups,
  });

  const phoneActions = (): RowMenuPhoneActions => {
    const wikiRoot = Boolean(page.isWiki && page.wikiRootId === page.id);
    return {
      kind: databasePage ? "database" : wikiRoot ? "wiki" : "page", canEdit, canExport: copiesPageContents(guest, fullAccess), exportsOf: page, headOf: page.id, busy, lockedForMe, trashed,
      undoOf: wikiRoot ? undefined : page.id, style: page, onStyle: updatePageStyle,
      favorite: onFavoriteChange ? { on: Boolean(favorite), onToggle: toggleFavorite } : undefined,
      onShare,
      onCopyLink: copyLink,
      onCopyContents: copyContents,
      onDuplicate: editsAbove && !toPrivate ? () => duplicatePage() : undefined,
      onDuplicateWithoutContent: databasePage ? () => duplicatePage({ withoutContent: true }) : undefined,
      onDuplicateToPrivate: (page.wikiDataSourceId && !page.isWiki) || toPrivate ? () => duplicatePage({ toPrivatePages: true }) : undefined,
      move: openMove && { onPress: openMove }, moveDisabled: !move.moves,
      onTrash, trashDisabled: !trash.trashes,
      onCustomizeLayout: databasePage ? () => { close(); requestPageLayoutBuilder({ pageId: page.id }); } : undefined,
      lock: {
        on: page.isLocked,
        label: t(wikiRoot ? "rowMenu:actions.wikiLock" : databasePage === "linked" ? "rowMenu:actions.viewLock"
          : databasePage && page.kind === "database" ? "rowMenu:actions.databaseLock" : "rowMenu:actions.pageLock"),
        onToggle: toggleLock, forMe: lockForMe,
      },
      archive: archivesPages(guest) && onPageMetadataChange && archiveState !== "inherited" && !archiveHiddenByLock
        ? { label: t(archiveState === "archived" ? "rowMenu:actions.unarchive" : "rowMenu:actions.archive"), onToggle: toggleArchive } : undefined,
      onExport: () => setExportOpen(true),
      wiki: wiki && pageMenuGuestRows(guest, fullAccess).wiki ? { label: t(wikiRoot ? "topBar:undoWiki" : "topBar:turnIntoWiki"), onToggle: wiki } : undefined,
      onAnalytics: openAnalytics,
      onHistory: () => { setHistoryVersionId(undefined); setHistoryOpen(true); },
      onReadLog: guest && !fullAccess ? undefined : () => { close(); requestReadLogDialog({ workspaceId: page.workspaceId, scope: `page:${page.id}` }); },
      notify: {
        value: notifyLevel ? t(`rowMenu:${notifyValueKey(notifyLevel)}`) : notifyReadFailed ? t("rowMenu:notify.loadFailed") : "",
        current: notifyLevel,
        choices: (["all_comments", "replies_and_mentions"] as const).map((level) => ({
          value: level, label: t(level === "all_comments" ? "rowMenu:notify.allComments" : "rowMenu:notify.repliesAndMentions"),
        })),
        onChoose: (level) => changeNotifyLevel(level as PageNotificationLevel),
        onRetry: notifyReadFailed ? () => setNotifyAttempt((current) => current + 1) : undefined,
      },
      connections: canEdit && pageMenuGuestRows(guest, fullAccess).phoneConnections ? { // a guest's with full access alone
        value: connections.value ?? "", state: connections, guest,
      } : undefined,
      offline: { on: offlinePinned, onToggle: toggleOfflinePin },
      foot: canEdit || trashed ? <RowMenuEditedFoot name={editorName(lastEditorId, session.user.id)}
        editorId={lastEditorId} via={via} at={edited.updatedAt}
        words={words > 0 ? t("rowMenu:meta.wordCount", { count: words }) : undefined} marker="page-menu-edited" /> : undefined,
    };
  };

  return (
    <>
      {showMenu && phoneSheet && variant === "page" ? <RowMenuPhoneSheet actions={{ ...phoneActions(), ...databaseBlock?.phone }} onClose={close} /> : null}
      {showMenu && phoneSheet && variant === "sidebar" ? (
        <RowMenuPhoneSidebarSheet onClose={close} actions={{
          canEdit, busy, favoritesList, guestRows, aboveClosed: !leavesAbove, moveDisabled: !move.moves, trashDisabled: !trash.trashes, lockedForMe,
          onLeave: leave, favorite: { on: Boolean(favorite), onToggle: toggleFavorite },
          sharedHead: sidebar.sharedHead, onCopyLink: copyLink, onDuplicate: () => duplicatePage(sidebar.toPrivate ? { toPrivatePages: true } : undefined), onMove: openMove, onTrash,
          archive: archivesPages(guest) && onPageMetadataChange && archiveState !== "inherited" && !archiveHiddenByLock
            ? { label: t(archiveState === "archived" ? "rowMenu:actions.unarchive" : "rowMenu:actions.archive"), onToggle: toggleArchive } : undefined,
          wiki: wiki && turnsWiki && page.kind !== "database" ? { label: t(page.isWiki && page.wikiRootId === page.id ? "topBar:undoWiki" : "topBar:turnIntoWiki"), onToggle: wiki } : undefined,
          foot: accessKnown ? <RowMenuEditedFoot name={editorName(lastEditorId, session.user.id)}
            editorId={lastEditorId} via={via} at={edited.updatedAt} marker="sidebar-menu-edited" /> : undefined, database: page.kind === "database",
        }} />
      ) : null}
      {showMenu && !phoneSheet ? <PlacedPageMenu menuRef={menuRef} anchor={anchor} hangsFrom={hangsFrom} ahead={ahead} onClose={close} initialFocus={searchRef}
        label={t("rowMenu:aria.pageActionsFor", { title: databaseBlock?.title || title })} variant={variant} accessOf={accessKnown ? undefined : page.id}
        onPointerMove={variant === "page" ? pageMenu.onPointerMove : undefined} after={variant === "page" ? pageMenu.overlay(groups) : null} guide={databaseMenuGuide(variant, page, databasePage, query)}>
        {variant === "sidebar" ? (
          <RowMenuSidebarActions busy={busy} canEdit={canEdit} heldBy={held ? t(pageBusyNoticeKey(held)) : ""} restricted={accessKnown && !canEdit} favorite={favorite} favoritesList={favoritesList}
            archiveState={archiveState} onArchive={archiveHiddenByLock ? undefined : toggleArchive}
            edited={{ name: editorName(lastEditorId, session.user.id), at: edited.updatedAt,
              editorId: lastEditorId, via, activity: pageEditedActivity({ ...page, ...edited }, session.user.id) }}
            lockedForMe={lockedForMe} page={page} guest={guest} guestRows={guestRows} aboveClosed={!leavesAbove} sharedHead={sidebar.sharedHead} move={move} trash={trash} onLeave={leave}
            onCopyLink={copyLink} onDuplicate={() => duplicatePage(sidebar.toPrivate ? { toPrivatePages: true } : undefined)} onFavorite={toggleFavorite} onMove={openMove}
            onDuplicateWithoutContent={page.kind === "database" ? () => duplicatePage({ withoutContent: true }) : undefined}
            onOpenInNewTab={openInNewTab} onRename={rename} onTrash={onTrash} onWiki={turnsWiki ? wiki : undefined} onTeamspace={turnsWiki ? toTeamspace : undefined}
            onOpenInSidePeek={() => { close(); openPagePeek(page.id); }} />
        ) : (
          <>
          <NativeActionMenu aria-label={t("rowMenu:aria.pageActionsFor", { title: databaseBlock?.title || title })}
            nothingFound={<p className={styles.menuEmpty}>{t("rowMenu:noResults")}</p>}>
          {/* The search keeps its letters while its arrows move the menu's highlight. */}
          <NativeMenuSection aria-label={t("rowMenu:searchActions")}><NativeMenuHeader>
            <PageActionSearch className={styles.actionSearch} label={t("rowMenu:searchPageActions")} value={query} inputRef={searchRef}
              marker="page-menu-search" onChange={setQuery} />
          </NativeMenuHeader></NativeMenuSection>
          {pageMenu.list(groups, trashed ? [] : [
            apps, developer && !query.trim() ? <RowMenuDeveloper key="developer" page={page} session={session} busy={busy} onClose={close} /> : null])}
          </NativeActionMenu>
          {/* A search lists rows alone, as the database page's menu. */}
          {(canEdit || trashed) && !query.trim() ? <RowMenuEditedFoot name={editorName(lastEditorId, session.user.id)}
            editorId={lastEditorId} via={via} at={edited.updatedAt}
            words={words > 0 ? t("rowMenu:meta.wordCount", { count: words }) : undefined} activity={pageEditedActivity({ ...page, ...edited }, session.user.id)}
            marker="page-menu-edited" /> : null}
          </>
        )}
      </PlacedPageMenu> : null}
      <RowMenuDialogs page={page} pages={pages} session={session} canEdit={canEdit} title={title}
        analyticsService={analyticsService} exportOpen={exportOpen} historyOpen={historyOpen} historyVersionId={historyVersionId} analyticsOpen={analyticsOpen}
        moveOpen={moveOpen} moveAnchor={moveAnchor} onExport={exportPage} database={databaseBlock?.history}
        onCloseExport={() => { setExportOpen(false); close(); }}
        onCloseHistory={() => { setHistoryOpen(false); close(); }}
        onCloseAnalytics={() => { setAnalyticsOpen(false); close(); }}
        onHistoryFromAnalytics={(versionId) => { setAnalyticsOpen(false); setHistoryVersionId(versionId); setHistoryOpen(true); }}
        onCloseMove={() => { setMoveOpen(false); close(); }}
        onPageChange={onPageChange} onStatus={onStatus} />
      {databaseBlock?.dialog}
    </>
  );
}

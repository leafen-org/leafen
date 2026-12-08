import { useContext, useEffect } from "react";
import { useTranslation } from "react-i18next";
import { menuKeyHint } from "@/lib/menuKeyHint";
import { useProductPages } from "@/components/product/productPagesContext";
import type { GraphBlock } from "@/contentGraph";
import { copyPageLink } from "./pageLinkClipboard";
import { usePageNames } from "@/lib/pageNames";
import { archivesPages, useWorkspaceGuest } from "@/lib/pageReaderChrome";
import { requestInlineDatabase } from "@/lib/inlineDatabaseRequests";
import { pageChangeLanded, sayPageChangeFailure } from "@/lib/pageChangeFailureWords";
import { databasePageHref, openPageInNewTab, readDatabasePageViews, readPageLinkToCopy } from "@/lib/databasePageLink";
import { openPagePeek } from "@/lib/pagePeek";
import { lockedForMeHere } from "@/lib/pageUnlockSession";
import { pushRoute } from "@/lib/router";
import { SidePeekContext } from "@/components/database/databaseRowOpeners";
import { hasDesktopTabs } from "@/lib/desktopMenuCommands";
import { openPageInNewWindow } from "@/lib/newWindowRequests";
import { blockTurnChoices } from "./blockTurnInto";
import { syncedBlockMayGoIn } from "./syncedBlockModel";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import type { BlockMenuDatabase, BlockMenuDatabaseRow } from "./useBlockDatabaseMenu";

/** The page a sub-page block shows, by its own ID or, in older content, its page ID. */
export function childPageBlockPageId(block: GraphBlock) {
  for (const value of [block.content.childPageId, block.content.pageId]) {
    if (typeof value === "string" && value.trim()) return value.trim();
  }
  return "";
}

/** Where a link block's "새 탭에서 열기" opens its page: a full-page database at its view, as its line's press (databasePageHref). */
export function linkedPageHref(adapter: NativeEditorGraphAdapter, pageId: string) {
  return databasePageHref(adapter.moveContext?.pages.find((candidate) => candidate.id === pageId) ?? { id: pageId }, adapter.session?.user.id);
}

/**
 * Where a link block's menu opens its page: a new tab, the side peek, and —
 * in a side peek — the full page between them, as a sub-page's
 * (useBlockPageMenu). Choosing the side peek lets the block go.
 */
export function useLinkedPageOpens(adapter: NativeEditorGraphAdapter, pageId: string, close: () => void, letGo: () => void) {
  const inSidePeek = useContext(SidePeekContext);
  if (!pageId) return undefined;
  return {
    onNewTab: () => { close(); window.open(linkedPageHref(adapter, pageId), "_blank", "noopener,noreferrer"); },
    onFullPage: inSidePeek ? () => { close(); pushRoute(linkedPageHref(adapter, pageId)); } : undefined,
    // The block's choosing ends as the peek opens, as Notion's (seen 2026-11-07).
    onSidePeek: () => { close(); letGo(); openPagePeek(pageId); },
  };
}

/**
 * A sub-page block's own menu, as Notion's (seen 2026-10-12): "페이지" over
 * turn and color, its icon, a favorite, its name (⌘⇧R); opening it in a new
 * tab (⌘⇧↵) or the side peek (⌥Click); its link, duplicate, move, "보관"
 * and "휴지통으로 이동"; a computer's app opens it in a new window too, under
 * the new tab, as Notion's app (seen 2026-11-16). Its icon and name change on the block itself. A
 * locked page's keeps the favorite, the opens and its link only (Notion,
 * seen 2026-10-31). A full-page database's link, and the new tab or window
 * it opens, name its view (databasePageLink.ts), read as its menu opens.
 * In a side peek it opens the page full too, between the new tab and the side
 * peek, as Notion's (seen 2026-11-29: a sub-page, a full-page database's line
 * and a link to a page in a row's side peek list 새 탭에서 열기 · 전체 페이지로
 * 열기 · 사이드 보기에서 열기; a page, a row opened whole and a center peek
 * leave it out), as a row's "다음에서 열기 ›" does (useDatabaseRowViewMenu).
 */
export function useBlockPageMenu(adapter: NativeEditorGraphAdapter, block: GraphBlock, onDone: () => void,
  notify: (message: string, tone?: "default" | "success" | "error") => void, open = false): BlockMenuDatabase | undefined {
  const pageNames = usePageNames();
  const { t } = useTranslation(["blockHandle", "rowMenu", "pageArchive", "databaseView"]);
  const openImport = useProductPages()?.openImport;
  const context = adapter.moveContext;
  const pageId = block.type === "child_page" ? childPageBlockPageId(block) : "";
  const page = pageId ? context?.pages.find((candidate) => candidate.id === pageId) : undefined;
  const pageMenu = context?.pageMenu;
  const session = adapter.session;
  // A guest archives no page (archivesPages).
  const archives = archivesPages(useWorkspaceGuest(adapter.workspaceId));
  const inSidePeek = useContext(SidePeekContext);
  useEffect(() => {
    if (open && page) void readDatabasePageViews(session, page);
  }, [open, page?.id, page?.kind, session]); // eslint-disable-line react-hooks/exhaustive-deps
  if (!page || !pageMenu || !context || adapter.fixedBody) return undefined;
  // A page locked for the reader (lockedForMeHere) keeps its own rows from its block's menu.
  const editable = !adapter.readOnly && !lockedForMeHere(page);
  const favorite = pageMenu.favoritePageIds.includes(page.id);
  const archived = Boolean(page.archivedAt);
  const ask = (request: "icon" | "rename") => () => { onDone(); requestInlineDatabase(block.id, request); };
  const change = (work: (signal: AbortSignal) => Promise<unknown>, failure: string, success?: string, stayOpen = false) => {
    if (!stayOpen) onDone();
    void work(new AbortController().signal)
      .then(() => { if (success) notify(t(success), "success"); })
      .catch((error: unknown) => sayPageChangeFailure(notify, error, t(failure)));
  };
  // A full-page database's line is the database's, as Notion's (seen 2026-11-05): no turn but into an inline one (BlockHandle),
  // its lock, "추가 옵션" for its name and CSV, no "보관". Once a favorite it has no favorite row, and its name and CSV
  // stand in the menu with the room (seen 2026-11-06). A full-page view block's line (Page.viewBlock — a linked view's
  // turned into a page) is the view block's, as an inline one's (useBlockDatabaseMenu): "이름 바꾸기 ⌘⇧R" then
  // "보기 잠금" in the menu, no CSV merge, and "복제 ⌘D" alone (Notion's, seen 2026-12-08 in Chrome, two tabs at
  // different times, in two workspaces).
  const database = page.kind === "database";
  const viewBlock = database && page.viewBlock === true;
  const folded = database && !favorite && !viewBlock ? "more" as const : "top" as const;
  const lockable = database && !adapter.readOnly;
  const lockRow = (label: "lockDatabase" | "lockViews", en: string): BlockMenuDatabaseRow => ({ id: "lock", label: t(`databaseView:${label}`), en,
    place: "top", attributes: { "data-database-lock": "unlocked" }, switched: false,
    run: () => change(async (signal) => {
      const result = pageChangeLanded(await pageMenu.onPageMetadataChange(page, { isLocked: true }, signal));
      if (typeof result === "object") context.onPageChange(result);
    }, "rowMenu:toast.couldntChangePageLock", undefined, true) });
  const rows: (BlockMenuDatabaseRow | false)[] = [
    editable && { id: "edit-icon", label: t("blockHandle:database.editIcon"), en: "edit icon", place: "top", run: ask("icon") },
    !(database && favorite) && { id: "favorite", label: t(favorite ? "rowMenu:actions.removeFromFavorites" : "rowMenu:actions.addToFavorites"),
      en: favorite ? "remove from favorites" : "add to favorites", place: "top",
      run: () => change(() => pageMenu.onFavoriteChange(page.id, !favorite), "rowMenu:toast.couldntUpdateFavorites") },
    // Switched on, the menu stays open as a locked database's, which has no lock row: the lock
    // beside the database's title takes it off (Notion's line, seen 2026-11-05, as an inline one's).
    lockable && !viewBlock && !page.isLocked && lockRow("lockDatabase", "lock database"),
    editable && { id: "rename", label: t("blockHandle:media.rename"), en: "rename", place: folded, run: ask("rename"), shortcut: "renamePage" },
    lockable && viewBlock && !page.isLocked && lockRow("lockViews", "lock views"),
    database && !viewBlock && editable && !!openImport && { id: "merge-csv", label: t("blockHandle:database.mergeCSV"), en: "merge with csv", place: folded,
      run: () => { onDone(); openImport({ pageId: page.id, title: page.title ?? "", format: "csv", mergeIntoPage: true }); } },
    { id: "open-tab", label: t("blockHandle:database.openInNewTab"), en: "open in new tab", place: "open", shortcut: "openInNewTab",
      run: () => { onDone(); openPageInNewTab(page, session?.user.id); } },
    hasDesktopTabs() && { id: "open-window", label: t("blockHandle:database.openInNewWindow"), en: "open in new window", place: "open",
      run: () => { onDone(); openPageInNewWindow(databasePageHref(page, session?.user.id)); } },
    inSidePeek && { id: "open-full", label: t("databaseView:openAsFullPage"), en: "open as full page", place: "open",
      run: () => { onDone(); pushRoute(databasePageHref(page, session?.user.id)); } },
    { id: "open-side", label: t("blockHandle:database.openInSidePeek"), en: "open in side peek", place: "open",
      hint: menuKeyHint("⌥Click"),
      run: () => { onDone(); openPagePeek(page.id); } },
    editable && !database && archives && { id: "archive", label: t(archived ? "pageArchive:unarchive" : "blockHandle:database.archive"),
      en: archived ? "unarchive" : "archive", place: "trash",
      run: () => change(async (signal) => {
        const result = pageChangeLanded(await pageMenu.onPageMetadataChange(page, { isArchived: !archived }, signal));
        if (typeof result === "object") context.onPageChange(result);
      }, archived ? "rowMenu:toast.couldntUnarchivePage" : "rowMenu:toast.couldntArchivePage") },
  ];
  return {
    header: t(database ? "blockHandle:database.title" : "blockHandle:page.header"),
    page: true,
    // A view block's copy is one press (BlockMenuDatabase.copiesWithoutContent).
    copiesWithoutContent: database && !viewBlock,
    structureLocked: lockedForMeHere(page),
    // "전환" lists a line's choices but "페이지 위치", "페이지" checked, and
    // turns the page back into a line holding its blocks (Notion's, seen
    // 2026-10-13 and 2026-10-14).
    turnChoices: editable && !database ? blockTurnChoices(1, syncedBlockMayGoIn(adapter.graph, block.parentId)).filter((choice) => !choice.placeIn) : undefined,
    rows: rows.filter((row): row is BlockMenuDatabaseRow => row !== false),
    onCopyLink: () => {
      onDone();
      void readPageLinkToCopy(session, page).then((url) => copyPageLink(url, page.id, pageNames.title(page)))
        .then((ok) => notify(ok ? t("rowMenu:toast.copiedLink") : t("rowMenu:toast.couldntCopyLink"), ok ? "success" : "error"));
    },
  };
}

import { useDatabasePageTurning } from "@/lib/turningDatabasePages";
import { useRef, useState, type MouseEvent, type ReactNode } from "react";
import type { GraphBlock } from "@/contentGraph";
import { AnchoredIconPicker, leftByHandle } from "@/components/page/AnchoredEmojiPicker";
import { EmojiGlyph, PageIconGlyph } from "@/components/page/PageIcon";
import { TitleWithCustomEmoji } from "@/components/page/TitleWithCustomEmoji";
import { ArchivedPageName } from "@/components/page/PageNameArchivedMark";
import { PageNameVerifiedMark, verifiedNameStyles } from "@/components/page/PageNameVerifiedMark";
import { isPageVerified } from "@/lib/pageVerification";
import i18next from "i18next";
import { DotsHorizontal, EyeSlashIcon } from "@/icons/leafen";
import { TRASH_MARK, TRASH_MARK_BACKGROUND, TRASH_MARK_COLOR } from "./trashMark";
import { useInlineDatabaseRequests } from "@/lib/inlineDatabaseRequests";
import { titleWithClosedMentions } from "@/lib/closedMentions";
import { blockAnchor, blockIsPageItself, commentAddress } from "@/lib/blockAddress";
import { inlineDatabaseFullPageHref } from "@/lib/inlineDatabaseFullPage";
import { databasePageHref, databasePageViewUnknown, readDatabasePageViews, useDatabasePageViewsRead } from "@/lib/databasePageLink";
import { readDatabaseViewChoice, useDatabaseViewChoices } from "@/lib/databaseViewChoice";
import { pageHref } from "@/lib/navigation";
import { usePageArchived } from "@/lib/pageArchive";
import { usePageTrashRoot } from "@/lib/pageTrash";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { useNamedPage, usePageNames } from "@/lib/pageNames";
import { usePageLinkTarget } from "@/lib/pageLinkTargets";
import { usePageCopyUnderWay } from "@/lib/pageCopyProgress";
import { usePublicPageHref } from "@/lib/publicPageLinks";
import { openInSidePeek, openPagePeek } from "@/lib/pagePeek";
import { pushRoute } from "@/lib/router";
import { ownWords } from "@/lib/textDirection";
import type { Page } from "@/lib/types";
import type { Page as WorkspacePage } from "@/types";
import { takeIconCompanions } from "./blockIconCompanions";
import { blockItemText } from "./blockItemLabels";
import { CommentLinkBlock } from "./commentLink";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { PageLinkPicker } from "./PageLinkPicker";
import { removeEditorBlockLettingLinesGo } from "./blockLinesLeft";
import { editorBlockChildren } from "./editorGraphModel";
import { isDatabaseSourceTitle, type DatabaseSourceTitle } from "./databaseTitles";
import type { PageLinkChoice } from "./pageLinkChoices";
import { staticProjectionSpans } from "./nativeTiptapGraph";
import { BreadcrumbBlock, TableOfContentsBlock } from "./PageOutlineBlocks";
import { selectBlockWithoutCaret } from "./slashBlockPlacement";
import { childPageBlockPageId, linkedTarget } from "./pageBlock";
import { asOneStep } from "./pageUndo";
import styles from "./editorStyles.generated.module.css";
import { fieldEnter, fieldEscape } from "@/lib/fieldKeyBoundary";
import { pageChangeLanded, sayPageChangeFailure } from "@/lib/pageChangeFailureWords";

type LinkedPages = Readonly<Record<string, Pick<Page, "title" | "icon" | "iconType">>>;

// The page each link block last opened where it isn't the one it names: a
// database's or comment's page, or where a page turned database went.
const shownPages = new Map<string, string>();

/** The page a link block opens beside the one it names, as it last drew (its widget reads that page's entries too). */
export function pageLinkShownPage(blockId: string) {
  return shownPages.get(blockId);
}

function useLinkedPage(block: GraphBlock, adapter?: NativeEditorGraphAdapter, pagesById?: LinkedPages) {
  const publicHref = usePublicPageHref();
  const target = linkedTarget(block.content);
  // In the app the server says what the target is for this reader; a public
  // page shows what the server projected for it.
  const resolved = usePageLinkTarget(publicHref ? null : adapter?.session, adapter?.pageId, target.kind, target.id);
  // A link to the page a full-page database left as it turned inline leads
  // to the database, where the server says it is now.
  const moved = target.kind === "page" && Boolean(resolved?.pageId) && resolved?.pageId !== target.id;
  const pageId = target.kind === "page" && !moved ? target.id : target.publicPageId ?? resolved?.pageId ?? "";
  if (pageId && pageId !== target.id) shownPages.set(block.id, pageId); else shownPages.delete(block.id);
  // Each named as it is named everywhere now, followed (lib/pageNames.ts).
  const page = useNamedPage(publicHref || target.kind !== "page" || moved ? undefined : pageId ? pagesById?.[pageId] : undefined);
  // The workspace's own record of the page, when the reader has it; a
  // full-page database turning inline still a database (turningDatabasePages).
  const turning = useDatabasePageTurning(pageId);
  // A database's link names that page only when it is the database's own, a
  // full-page one's: the page holding a database in a page is not it (its
  // name, icon and block menu are the database's).
  const listedPage = pageId && !publicHref && !moved
    ? adapter?.moveContext?.pages.find((candidate) => candidate.id === pageId
      && (target.kind !== "database" || candidate.kind === "database" || turning)) : undefined;
  const workspacePage = useNamedPage(listedPage && turning ? { ...listedPage, kind: "database" as const } : listedPage);
  const stored = [block.content.childPageTitle, block.content.title]
    .find((value): value is string => typeof value === "string" && value.trim() !== "");
  // An untitled link reads "새 페이지", or "새 데이터베이스" for a
  // database, "제목 없음" for a view block's page, "A 및 B" for a database of
  // several sources by their titles, which a public page's link carries, as
  // it says a view block's page (public_content_page_link_projection.go), and
  // the server says of a database to its reader (page_link_targets.go)
  // (untitledPageDisplayTitle). A link to a full-page database's own reads as
  // its page does.
  const projectedSources = publicHref ? block.content.childPageSourceTitles : resolved?.sourceTitles;
  const projectedViewBlock = Boolean(publicHref) && block.content.childPageViewBlock === true;
  const untitledKind = Array.isArray(projectedSources) && projectedSources.every(isDatabaseSourceTitle)
    ? { kind: "database", sourceTitles: projectedSources as DatabaseSourceTitle[] }
    : target.kind === "database" ? (workspacePage?.kind === "database" ? workspacePage : "database")
    : workspacePage ?? (block.content.childPageKind !== "database" ? "page" : projectedViewBlock ? { kind: "database", viewBlock: true } : "database");
  const untitled = untitledPageDisplayTitle(untitledKind);
  // A title's mentions say themselves as a plain title says them, as a
  // sub-page line does ("W202 제목 @W202 대상 와 …"), by the
  // spans of the page it names (closedMentions.ts).
  // A public page's link carries its target's title's spans as the visitor
  // reads them (public_content_page_links.go), as a member's list has them.
  const projectedSpans = publicHref ? staticProjectionSpans(block.content.childPageTitleSpans) : undefined;
  // A title of spaces alone is a title, its line blank (pageTitle.ts).
  const named = page?.title ? page : workspacePage?.title ? workspacePage
    : projectedSpans?.length && stored ? { title: stored, titleSpans: projectedSpans } : undefined;
  const title = target.kind === "comment"
    ? blockItemText("pageLink.comment")
    : titleWithClosedMentions(named?.title || resolved?.title || stored || "", named && "titleSpans" in named ? named.titleSpans : undefined) || untitled;
  const iconType = page ? page.iconType : resolved ? resolved.iconType : block.content.childPageIconType;
  const icon = page ? page.icon : resolved ? resolved.icon : block.content.childPageIcon;
  const emoji = target.kind === "comment" ? "💬" : iconType === "emoji" && typeof icon === "string" && icon ? icon : "";
  // That record shows the page's icon of any kind; a public page's link and
  // the server's answer say whether its target holds anything, its empty or
  // lined document.
  const filled = publicHref ? block.content.childPageHasContent : undefined;
  const holds = typeof filled === "boolean" ? filled : resolved?.hasContent;
  const iconSource = workspacePage ?? {
    icon: typeof icon === "string" ? icon : "",
    iconType: (typeof iconType === "string" ? iconType : "none") as Page["iconType"],
    // A database's, with no page of the reader's list for it, by the database's mark.
    kind: target.kind === "database" || moved ? "database"
      // A public page's link to a wiki, a database, says so too.
      : publicHref && block.content.childPageWiki === true ? "database"
      : typeof block.content.childPageKind === "string" ? block.content.childPageKind : undefined,
    ...(typeof holds === "boolean" ? { hasContent: holds } : {}),
  };
  const blockId = target.kind === "database" ? target.publicBlockId ?? resolved?.blockId : resolved?.blockId;
  // A database's link, and one to the page a full-page database left as it
  // turned inline, opens the database by its own address — alone where it is
  // in a page — as its mention does (/p/<database>?v=, nothing chosen); a
  // public page's at its place on the page holding it. A comment's opens its
  // page at the comment; a public page shows no comments, so there its page.
  // None names the page itself (blockAddress.ts).
  const database = (target.kind === "database" || moved) && !publicHref && pageId && blockId ? blockId : "";
  const fullPage = Boolean(database) && (blockIsPageItself(pageId, database) || workspacePage?.kind === "database");
  const anchor = target.kind === "page" && !moved || database || publicHref && target.kind === "comment" ? ""
    : blockAnchor(pageId, target.kind === "comment" ? commentAddress(target.id) : blockId);
  // A database's address names the view it opens at (databasePageHref), a
  // ⌘-click opening a new tab at it: a full-page one's, the person's choice there, else its
  // saved or first view once read — read as the pointer or the focus comes to
  // a link to one with none chosen yet, so its press names it; one in a page
  // opened alone, the person's choice there, as its "전체 페이지로 열기" names
  // the view it shows. Drawn again as those change.
  const userId = adapter?.session?.user.id;
  const databasePage = !publicHref && pageId && (database ? fullPage : workspacePage?.kind === "database")
    ? { id: pageId, kind: "database", isWiki: workspacePage?.isWiki } : null;
  useDatabaseViewChoices(Boolean(database || databasePage));
  useDatabasePageViewsRead(Boolean(databasePage));
  const inlineView = database && !fullPage ? readDatabaseViewChoice(userId, database) : null;
  // Empty at a view link, whose links open nothing (opensNoPage).
  const shownAt = publicHref ? publicHref(pageId) : pageHref(pageId);
  const href = !pageId ? "" : databasePage ? databasePageHref(databasePage, userId)
    : database ? inlineDatabaseFullPageHref(pageId, database, inlineView ?? undefined)
    : shownAt && shownAt + anchor;
  const readView = databasePage && databasePageViewUnknown(databasePage, userId)
    ? () => { void readDatabasePageViews(adapter?.session, databasePage); } : undefined;
  // A page the reader can open opens in a side peek on ⌥Click: one of their own list, or
  // one the server says they can that the list lacks — a database's page, whose link pressed in a side
  // peek opens there.
  const peekable = target.kind === "page" && Boolean(pageId) && !publicHref
    && (Boolean(page ?? workspacePage) || (!moved && resolved?.available === true && !resolved.inTrash));
  const onClick = (event: MouseEvent<HTMLAnchorElement>) => {
    if (event.button === 0 && event.altKey && !event.metaKey && !event.ctrlKey && !event.shiftKey && peekable && pageId) {
      event.preventDefault();
      openPagePeek(pageId);
      return;
    }
    if (!href || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    // Pressed in a side peek, a page the reader can open opens in it (openInSidePeek).
    if (peekable && pageId && !anchor && openInSidePeek(pageId, event.currentTarget)) return;
    pushRoute(href);
  };
  // A database or comment has a page to open only once the server says so;
  // on a public page, only when its projection names that page. A page in
  // the reader's own page list is theirs to open, though the server was
  // asked before it was made, as for a block just turned into a page.
  const listed = Boolean(page ?? workspacePage);
  const unavailable = block.content.pageLinkUnavailable === true || (resolved?.available === false && !listed)
    || (publicHref !== null && publicHref !== undefined && target.kind !== "page" && !target.publicPageId);
  // A sub-page of a copy still being made, the server not asked yet, holds its line as one being made: taken for a page
  // without a name, it stood a moment as "새 페이지" until the answer said it was still being made (2026-12-09: the 30
  // sub-pages of a copy, some 190 ms each time).
  const holderCopying = usePageCopyUnderWay(publicHref ? null : adapter?.pageId);
  const copying = !listed && (resolved?.copying === true || (holderCopying && !resolved && !stored && target.kind === "page"));
  // In the trash, the page still opens, under the trash's banner; its link
  // says so. The reader's own list says it as it changes (a restore clears it
  // at once); the server's answer, kept a while, where the list hasn't it.
  // A sub-page goes to the trash with the page holding it, so it is in the
  // trash when that page is, and its link shows it.
  // Under a database item in the trash too, by the path read above the page it is in (pageTrash.ts).
  const trashRoot = usePageTrashRoot(workspacePage, adapter?.moveContext?.pages ?? NO_PAGES);
  const inTrash = workspacePage ? trashRoot !== null : resolved?.inTrash === true;
  // It names something, though a database's or comment's page comes later.
  const namesTarget = Boolean(target.id || target.publicPageId);
  // Its title's custom emoji are drawn by the page's own spans (TitleWithCustomEmoji).
  const titled = target.kind === "comment" ? undefined : named;
  // Its verification, for the mark after its name: the reader's list's, else the server's for a page it lacks, a database's; a
  // public page's link carries its target's.
  const verification = workspacePage ?? (target.kind !== "page" || moved ? undefined : publicHref ? projectedVerification(block.content) : resolved);
  // Archived, itself or with a page above it: by the reader's list as it changes, else as the server says of a page the
  // list lacks. One in the trash says that alone.
  const listArchived = usePageArchived(workspacePage, adapter?.moveContext?.pages ?? NO_PAGES);
  const archived = !inTrash && (workspacePage ? listArchived : resolved?.archived === true);
  return { pageId, namesTarget, title, titled, emoji, iconSource, workspacePage, verification, href, onClick, readView, unavailable, copying, inTrash, archived };
}

const NO_PAGES: readonly WorkspacePage[] = [];

/** How a public page's link says its target is verified (public_content_page_link_projection.go). */
function projectedVerification({ childPageVerifiedAt: at, childPageVerificationExpiresAt: until }: GraphBlock["content"]) {
  return typeof at === "string" && at ? { verifiedAt: at, verificationExpiresAt: typeof until === "string" ? until : "" } : undefined;
}

function NoAccess() {
  return <div className={styles.childPageMissing} data-page-link-no-access="true">
    <span className={styles.childPageIcon}>↗</span>{blockItemText("pageLink.noAccess")}</div>;
}

/**
 * A sub-page or full-page database in the page: its icon and title, the
 * page's card when the pointer rests on it (mentionPreviewCard.tsx), and its
 * block menu on right-click or the menu key. It has no buttons of its own:
 * opening in a new tab and copying its link
 * are its block menu's.
 */
function ChildPageBlock({ adapter, block, pagesById }: { adapter?: NativeEditorGraphAdapter; block: GraphBlock; pagesById?: LinkedPages }) {
  const link = useLinkedPage(block, adapter, pagesById);
  const [iconAnchor, setIconAnchor] = useState<{ top: number; bottom: number; left: number; contextElement?: Element } | null>(null);
  const [renaming, setRenaming] = useState<string | null>(null);
  const linkRef = useRef<HTMLAnchorElement>(null), companions = useRef<readonly string[]>([]);
  const context = adapter?.moveContext;
  const menuPage = context?.pageMenu ? link.workspacePage : undefined;
  // Its block menu's "아이콘 편집" opens the page's icon picker by the block,
  // and "이름 바꾸기" names the page in place.
  // The picker is a window of its own, the menu gone, so the menu's 284px
  // doesn't cut it: its middle under the block's handle 25px before the link
  // and its top 2px under it.
  useInlineDatabaseRequests(block.id, (request) => {
    if (!menuPage || adapter?.readOnly) return;
    if (request === "rename") {
      setRenaming(menuPage.title);
      return;
    }
    // Several chosen pages' "아이콘 편집" opens this one's picker for them all (blockIconCompanions).
    companions.current = takeIconCompanions(block.id);
    const link = linkRef.current;
    if (!link) return;
    setIconAnchor({
      get top() { return link.getBoundingClientRect().top; },
      get bottom() { return link.getBoundingClientRect().bottom - 2; },
      get left() { return leftByHandle(link, 25); },
      contextElement: link,
    });
  });
  function changeIcon(icon: string, iconType: WorkspacePage["iconType"]) {
    setIconAnchor(null);
    if (!menuPage || !context?.pageMenu) return;
    const pageMenu = context.pageMenu;
    const others = companions.current.flatMap((id) => {
      const one = adapter?.graph.blocks.find((candidate) => candidate.id === id);
      return (one && context.pages.find((page) => page.id === childPageBlockPageId(one))) ?? [];
    });
    asOneStep(menuPage.id, () => {
      for (const page of [menuPage, ...others]) void pageMenu.onPageMetadataChange(page, { icon, iconType }, new AbortController().signal).then((result) => {
        const landed = pageChangeLanded(result);
        if (typeof landed === "object") context.onPageChange(landed);
      }).catch((error: unknown) => sayPageChangeFailure((said, tone) => context.onStatus?.(said, tone), error, blockItemText("childPage.iconFailed")));
    });
  }

  function rename(title: string | null) {
    setRenaming(null);
    if (title === null || !menuPage || !context?.pageMenu || title === menuPage.title) return;
    void context.pageMenu.onPageMetadataChange(menuPage, { title }, new AbortController().signal).then((result) => {
      const landed = pageChangeLanded(result);
      if (typeof landed === "object") context.onPageChange(landed);
    }).catch((error: unknown) => sayPageChangeFailure((said, tone) => context.onStatus?.(said, tone), error, blockItemText("childPage.renameFailed")));
  }
  // A page of a copy still being made holds its line, and shows once made
  // (usePageLinkTarget asks again meanwhile).
  if (link.copying) {
    return <span className={styles.childPageWrap} contentEditable={false} data-page-copying="">
      <span className={styles.childPageCopying} aria-hidden="true"><span className={styles.childPageIcon} /></span>
    </span>;
  }
  // A sub-page its reader may not open isn't drawn (NativeTiptapBlockView).
  if (link.unavailable) return block.type === "child_page" ? null : <NoAccess />;
  if (!link.pageId) return <div className={styles.childPageMissing}>{blockItemText("pageLink.unavailable")}</div>;
  const database = block.type === "child_database" || link.iconSource.kind === "database";

  return <span className={styles.childPageWrap} contentEditable={false}>
    <a ref={linkRef} className={styles.childPageLink} href={link.href || undefined} data-page-card="" data-page-id={link.pageId}
      onClick={(event) => { if (renaming === null) link.onClick(event); else event.preventDefault(); }}
      onPointerEnter={link.readView} onFocus={link.readView}>
      <span className={styles.childPageIcon}>
        <PageIconGlyph page={link.iconSource} size={20} fallback={database ? "database" : "file"} /></span>
      {renaming !== null ? (
        <input className={styles.childPageRename} value={renaming} autoFocus aria-label={blockItemText("childPage.rename")} {...ownWords()}
          onFocus={(event) => event.currentTarget.select()} onChange={(event) => setRenaming(event.target.value)}
          onClick={(event) => event.stopPropagation()} onBlur={(event) => rename(event.currentTarget.value)}
          onKeyDown={(event) => {
            event.stopPropagation();
            if (fieldEnter(event)) event.currentTarget.blur();
            if (fieldEscape(event)) rename(null);
          }} />
      ) : <NamedWithMark page={link.inTrash ? undefined : link.verification} archived={link.archived}>
        <span className={styles.childPageTitle} {...ownWords()}><TitleWithCustomEmoji text={link.title} named={link.titled} workspaceId={adapter?.workspaceId} /></span>
      </NamedWithMark>}
      {/* A sub-page in the trash says so after its name, as a link to a page
          does ("🗑 휴지통에 있음"). */}
      {link.inTrash && renaming === null ? <TrashPill /> : null}
    </a>
    {iconAnchor && menuPage && context?.pageMenu ? (
      // The block menu's picker has two tabs, no "업로드", 356px high, and
      // "제거" only while the page has an icon; the page's own head keeps all
      // three.
      <AnchoredIconPicker anchor={iconAnchor} marker="child-page-icon-picker" onClose={() => setIconAnchor(null)} picker={{
        uploadTarget: { workspaceId: menuPage.workspaceId, pageId: menuPage.id },
        short: true, current: menuPage,
        onPick: (emoji) => changeIcon(emoji, "emoji"),
        onPickCustomEmoji: (emoji) => changeIcon(emoji.id, "custom_emoji"),
        onPickBuiltInIcon: (value) => changeIcon(value, "icon"),
        onRemove: menuPage.icon ? () => changeIcon("", "none") : undefined,
      }} />
    ) : null}
  </span>;
}

/**
 * A link to a page: the page's icon and title, and the page's card when the
 * pointer rests on it, with no buttons. An
 * empty link opens a picker of the workspace's pages, which can also make a
 * new page here that takes the link's place; one the reader can't open can
 * be pointed elsewhere.
 */
export function LinkToPageBlock({ adapter, block, pagesById }: { adapter?: NativeEditorGraphAdapter; block: GraphBlock; pagesById?: LinkedPages }) {
  const pageNames = usePageNames();
  const link = useLinkedPage(block, adapter, pagesById);
  const pages = adapter?.moveContext?.pages;
  const session = adapter?.session;
  const editable = Boolean(adapter && !adapter.readOnly && pages && session);
  // Only a link that names nothing opens on its picker: one to a database or
  // a comment learns its page from the server after it is drawn.
  const [pickerOpen, setPickerOpen] = useState(() => editable && !link.namesTarget && block.content.pageLinkPickerDismissed !== true);
  // The page it names as the reader's list has it, none for a database's holder (useLinkedPage).
  const linked = link.workspacePage;
  // A wiki's link to one of its pages stands for the page's block, as a
  // wiki's home shows its pages (child_page_block_moves.go): no arrow,
  // and it names its page for good.
  const wikiPage = block.content.wikiPage === true;

  function choose({ page, target }: PageLinkChoice) {
    if (!adapter) return;
    const { pageLinkPickerDismissed: _dismissed, sourcePageHref: _source, childPageId: _page, pageId: _old, databaseContainerId: _database,
      childPageTitle: _title, childPageIcon: _icon, childPageIconType: _iconType, childPageKind: _kind, ...content } = block.content;
    // A database in a page or a row's is named by its block, as a link to it always is (linkedTarget).
    adapter.replaceBlocks([{ ...block, content: "databaseId" in target ? { ...content, databaseContainerId: target.databaseId } : {
      ...content, childPageId: target.pageId, childPageTitle: pageNames.title(page),
      childPageIcon: page.icon, childPageIconType: page.iconType, childPageKind: page.kind ?? "page",
    } }]);
    // The picker's field had the caret; the link is left selected, even with
    // an empty line after it, so its keys act on it.
    selectBlockWithoutCaret(block.id);
    setPickerOpen(false);
  }

  // A link that names no page goes as its picker closes unchosen, by Escape or a press outside (the block gone from
  // the page, after a reload too). A block whose empty state is a place of its own stays: a picture's "이미지 추가", an
  // equation's field, a linked view's "데이터 소스 연결".
  // One left shut before (pageLinkPickerDismissed, no longer written) keeps its picker shut. Blocks one holds — an
  // older write put some under a link — stay where it stood as it goes, shown and moved as any.
  function leave() {
    if (adapter && !link.namesTarget) {
      if (editorBlockChildren(adapter.graph, block.id).length > 0) {
        adapter.changeLayout((graph) => removeEditorBlockLettingLinesGo(graph, block.id));
      } else {
        adapter.remove([block.id]);
      }
    }
    setPickerOpen(false);
  }

  const picker = pickerOpen && pages && adapter ? (
    <PageLinkPicker pages={pages} workspaceId={adapter.workspaceId} snapshot={adapter.mentionSnapshot}
      initialQuery="" onChoose={choose} onEscape={leave} onClose={leave} />
  ) : null;
  const change = editable ? (
    <button type="button" aria-haspopup="dialog" aria-expanded={pickerOpen} aria-label={blockItemText("pageLink.change")}
      title={blockItemText("common.change")} onClick={() => setPickerOpen(true)}><DotsHorizontal size="tiny" aria-hidden="true" /></button>
  ) : null;
  // Its page is on its way there (lib/pagesToCome.ts).
  if (block.pageToCome) return <div className={styles.linkToPageWrap} contentEditable={false} data-page-to-come="">
    <span className={styles.pageToCome}>{blockItemText("database.copying")}</span></div>;
  if (picker) return <div className={styles.linkToPageWrap} contentEditable={false}>{picker}</div>;
  // One its reader may not open shows
  // the crossed-out eye with the link's arrow, and "사용 권한 없음".
  if (link.unavailable) {
    return <div className={styles.linkToPageWrap} contentEditable={false}><div className={styles.linkToPageRow}>
      <a className={styles.linkToPage} href={link.href || undefined} data-page-link-no-access="true" onClick={link.href ? link.onClick : undefined}>
        <span className={styles.childPageIcon} data-link-arrow=""><EyeSlashIcon pixels={20} aria-hidden="true" /></span>
        <span className={styles.linkToPageText}><span>{blockItemText("pageLink.mentionNoAccess")}</span></span>
      </a>
      {change ? <span className={styles.linkToPageActions}>{change}</span> : null}</div></div>;
  }
  return <div className={styles.linkToPageWrap} contentEditable={false}>
    {link.pageId ? <div className={styles.linkToPageRow}>
      <a className={styles.linkToPage} href={link.href || undefined} data-page-card="" data-page-id={link.pageId} onClick={link.onClick}
        onPointerEnter={link.readView} onFocus={link.readView}>
        {/* A page the reader's list doesn't hold, a database's, draws its
            icon or the document as any page's (a row with no icon, the
            empty document with the link's arrow). */}
        <span className={styles.childPageIcon} data-link-arrow={wikiPage ? undefined : ""}>
          {linked ? <PageIconGlyph page={linked} size={20} /> : link.emoji ? <EmojiGlyph emoji={link.emoji} />
            : <PageIconGlyph page={link.iconSource} size={20} />}</span>
        <span className={styles.linkToPageText}><NamedWithMark page={link.inTrash ? undefined : link.verification} archived={link.archived}>
          <span {...ownWords()}><TitleWithCustomEmoji text={link.title} named={link.titled} workspaceId={adapter?.workspaceId} /></span>
        </NamedWithMark></span>
        {link.inTrash ? <TrashPill /> : null}
      </a>
    </div> : null}
  </div>;
}

export function PageBlockContent({ adapter, block, pagesById }: {
  adapter?: NativeEditorGraphAdapter;
  block: GraphBlock;
  pagesById?: LinkedPages;
}) {
  if (block.type === "child_page" || block.type === "child_database") return <ChildPageBlock adapter={adapter} block={block} pagesById={pagesById} />;
  if (block.type === "link_to_page") {
    const link = <LinkToPageBlock adapter={adapter} block={block} pagesById={pagesById} />, target = linkedTarget(block.content);
    // One to a comment is its card, where the reader can read it (commentLink.tsx).
    return adapter?.session && target.kind === "comment" && target.id
      ? <CommentLinkBlock adapter={adapter} block={block} commentId={target.id} instead={link} /> : link;
  }
  if (block.type === "breadcrumb") return <BreadcrumbBlock adapter={adapter} block={block} />;
  return adapter ? <TableOfContentsBlock adapter={adapter} color={typeof block.content.color === "string" ? block.content.color : undefined} /> : null;
}

/**
 * A sub-page's or a linked page's name, a verified page's blue mark 4px after
 * it on its baseline (PageNameVerifiedMark), or an archived page's box in its
 * place, the name faint (ArchivedPageName).
 */
function NamedWithMark({ page, archived, children }: { page?: Parameters<typeof isPageVerified>[0]; archived: boolean; children: ReactNode }) {
  if (archived) return <ArchivedPageName>{children}</ArchivedPageName>;
  if (!isPageVerified(page)) return <>{children}</>;
  return <span className={verifiedNameStyles.line}>{children}<PageNameVerifiedMark page={page} place="line" /></span>;
}

/** "휴지통에 있음" after the name of a page in the trash, gray with its bin. */
function TrashPill() {
  return <span className={styles.linkToPageTrash} style={{ color: TRASH_MARK_COLOR, background: TRASH_MARK_BACKGROUND }}
    data-page-link-in-trash="">
    <span className={styles.linkToPageTrashMark} style={{ backgroundImage: TRASH_MARK }} aria-hidden="true" />
    {i18next.t("pageView:inTrashTopBarTitle")}
  </span>;
}

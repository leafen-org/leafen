import {
  type ComponentProps,
  type MouseEvent as ReactMouseEvent,
  type ReactNode,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useTranslation } from "react-i18next";
import { ArchivedMarkIcon } from "@/icons/leafen";
import { isSyntheticNotionImportRootPage } from "@/lib/importedNotionUi";
import { databasePageHref, databasePageViewUnknown, readDatabasePageViews, useDatabasePageViewsRead } from "@/lib/databasePageLink";
import { chosenViewHref, useDatabaseViewChoices } from "@/lib/databaseViewChoice";
import { useNamedPage, usePageNames } from "@/lib/pageNames";
import { titleWithClosedMentions } from "@/lib/closedMentions";
import { usePeopleDirectoryRevision } from "@/lib/workspacePeopleDirectory";
import { inlineDatabasePieceBlock, knownPathHref, knownPathPage, knownRowSource, pathLeavesOwnPages, pathParent, pathPieceIsPage } from "@/lib/pagePathPieces";
import { usePagePathsAbove } from "@/lib/usePagePathsAbove";
import { useRouter } from "@/lib/router";
import type { Page } from "@/types";
import { hasExplicitPageIcon, PageIconGlyph } from "./PageIcon";
import { TitleWithCustomEmoji } from "./TitleWithCustomEmoji";
import { PageNameVerifiedMark, verifiedNameStyles } from "./PageNameVerifiedMark";
import { isPageVerified } from "@/lib/pageVerification";
import {
  partitionTopBarBreadcrumbs,
  projectTopBarBreadcrumbs,
  revealedBreadcrumbLabel,
  type TopBarBreadcrumb,
} from "./topBarBreadcrumbModel";
import { styles } from "./topBarStyles";
import { renamePopoverUnder } from "./PageRenamePopover";
import { PATH_SHEET_MARK, TopBarPathSheet } from "./TopBarPathSheet";
import { onPagePathSheetRequest } from "./pagePathSheetRequest";
import { useProductPages } from "@/components/product/productPagesContext";
import { CrumbMenu, pageRows, pagesBeside, useCrumbHover, type CrumbMenuList } from "./TopBarCrumbMenu";
import { crumbRowsList, useCrumbRows } from "./TopBarCrumbRows";
import { DEFAULT_SIDEBAR_LAYOUT, SIDEBAR_HOME_TAB, sidebarSection } from "@/components/sidebar/sidebarLayoutModel";
import { useReadSidebarLayout } from "@/components/sidebar/useSidebarLayout";
import { pageMapOf } from "@/lib/pageIndex";
import { ownWords } from "@/lib/textDirection";
import { usePageBarUnderPeek } from "@/components/shell/pageBarUnderPeek";
import { PhoneParentLine, phonePathClass, usePhoneTitleAway, type PhoneTitlePage } from "./TopBarPhoneTitle";

function includeBreadcrumb(page: Page) {
  return !isSyntheticNotionImportRootPage(page);
}

function BreadcrumbContent({ breadcrumb, cut = false, current = false }: { breadcrumb: TopBarBreadcrumb<Page>; cut?: boolean; current?: boolean }) {
  const pageNames = usePageNames();
  const { t } = useTranslation("topBar");
  // The page as it is named now, a title being typed in its field as it is typed (lib/pageNames.ts).
  const page = useNamedPage(breadcrumb.page);
  const name = page === breadcrumb.page ? breadcrumb.label : pageNames.title(page);
  // Spread out from the "…", its own title cut, else the name it goes by whole (revealedBreadcrumbLabel).
  const label = cut ? revealedBreadcrumbLabel(titleWithClosedMentions(page.title, page.titleSpans), name) : name;
  const showIcon = hasExplicitPageIcon(breadcrumb.page);
  // An archived page's name is dimmed in the path, and one above this page has
  // the archive box after it (ArchivedRowMark's); this page's own has none,
  // its band saying so (a row archived alone: its name dimmed, its database's as ever).
  const archived = Boolean(breadcrumb.page.archivedAt);
  const labelled = (
    <span className={styles.crumbLabel} data-topbar-crumb-label data-archived={archived ? "" : undefined} {...ownWords()}>
      <TitleWithCustomEmoji text={label} named={breadcrumb.page} workspaceId={breadcrumb.page.workspaceId} />
    </span>
  );
  // A verified page above this one has its blue mark after its name in
  // the path (PageNameVerifiedMark); the page's own piece has its
  // "인증됨" after the path instead (PageVerifiedBadge).
  const verified = !current && isPageVerified(breadcrumb.page);
  return (
    <>
      {showIcon ? (
        <span className={styles.crumbIcon} data-topbar-crumb-icon aria-hidden="true">
          <PageIconGlyph page={breadcrumb.page} size={18} fallback="none" />
        </span>
      ) : null}
      {verified ? (
        <span className={verifiedNameStyles.path}>{labelled}<PageNameVerifiedMark page={breadcrumb.page} place="path" /></span>
      ) : labelled}
      {archived && !current ? (
        <span className={styles.crumbArchived} data-topbar-crumb-archived title={t("archivedPage")}>
          <ArchivedMarkIcon size="small" aria-label={t("archivedPage")} />
        </span>
      ) : null}
    </>
  );
}

/** A last piece after the page's own, as an inline database opened alone shows its name. */
export type TopBarTrailingCrumb = {
  /** Its block, whose row its menu marks among what its page holds. */
  id?: string;
  label: string;
  icon: ComponentProps<typeof PageIconGlyph>["page"];
  href: string;
};

/**
 * The bar's path, marked while a side peek lies over the bar's end, when its
 * pieces keep the widths they have in the whole bar (AppShell.module.css).
 * The mark is the path's own, so a peek opening styles only the path again
 * (pageBarUnderPeek.ts).
 */
/**
 * The bar's path; on a phone (`phone`) it names the page only once the page's
 * title has scrolled away, the page above it on a second line: a page's bar
 * and a database row's opened as its own page (RowPagePath), whose own marks
 * come as `data`.
 */
export function TopBarPath({ className, children, phone, data }: {
  className: string; children: ReactNode; phone?: PhoneTitlePage; data?: Partial<Record<`data-${string}`, string>>;
}) {
  const underPeek = usePageBarUnderPeek();
  const ref = useRef<HTMLDivElement>(null);
  const away = usePhoneTitleAway(Boolean(phone), ref, phone?.page.id);
  return <div ref={ref} className={phone ? `${className} ${phonePathClass}` : className} {...data} data-topbar-path data-under-side-peek={underPeek ? "true" : undefined}
    data-phone-title={phone ? away ? "away" : "top" : undefined}>{children}{phone && away ? <PhoneParentLine {...phone} /> : null}</div>;
}

export function TopBarBreadcrumbs({
  onOpenPage,
  page,
  pages,
  trailing,
  hrefOf,
  currentOnly = false,
  onRenameCurrent,
  known = false,
}: {
  /** Opens a piece of the path its own way; false leaves it to the page's address. */
  onOpenPage?: (pageId: string) => boolean;
  page: Page;
  pages: readonly Page[];
  trailing?: TopBarTrailingCrumb;
  /** A piece's own address where it isn't a page's, as an inline database's. */
  hrefOf?: (pageId: string) => string | undefined;
  currentOnly?: boolean;
  /** Opens the rename popover at the current piece; none where the page can't be renamed. */
  onRenameCurrent?: (at: { top: number; left: number }) => void;
  /** Draws the path as this window knows it and asks the server nothing: a page's place while the page is read (RowPageReading). */
  known?: boolean;
}) {
  const pageNames = usePageNames();
  const { t } = useTranslation(["topBar", "sidebar"]);
  const router = useRouter();
  const productPages = useProductPages();
  // A full-page database's piece names the view it opens at
  // (databasePageHref: a row page's database piece
  // /p/<database>?v=<the view last chosen there>), its views read as the
  // pointer comes to it where none is chosen yet.
  const userId = productPages?.session?.user.id;
  const pageOf = (pageId: string) => pages.find(({ id }) => id === pageId) ?? (pageId === page.id ? page : knownPathPage(pageId) ?? { id: pageId });
  // An inline database's and a source's pieces are no pages (pathPieceIsPage):
  // each opens at the address it was named with — an inline database's at
  // the view chosen there (chosenViewHref) — and nothing is
  // read for it as for a page (2026-11-30: spread out from the "…" under the
  // pointer, their IDs were read as full-page databases' for their views,
  // which the server could only refuse).
  const hrefFor = (pageId: string) => {
    const own = hrefOf?.(pageId) ?? knownPathHref(pageId);
    const block = inlineDatabasePieceBlock(pageId);
    if (own && block) return chosenViewHref(own, block, userId);
    return own ?? databasePageHref(pageOf(pageId), userId);
  };
  useDatabasePageViewsRead(pages.some(({ kind }) => kind === "database"));
  const readView = (pageId: string) => pathPieceIsPage(pageId) && databasePageViewUnknown(pageOf(pageId), userId)
    ? () => { void readDatabasePageViews(productPages?.session, pageOf(pageId)); } : undefined;
  // Where the path goes past the reader's pages — under a database's page —
  // the server names the rest, up through the database
  // page and its database.
  const leaves = useMemo(() => {
    const byId = pageMapOf(pages);
    return pathLeavesOwnPages(page, (id) => byId.get(id));
  }, [page, pages]);
  const pathsRead = usePagePathsAbove(leaves && !known ? [page] : [], { fresh: true });
  // A person a title mentions reads by their name once the people directory says it.
  const peopleNamed = usePeopleDirectoryRevision();
  const breadcrumbs = useMemo(
    () => projectTopBarBreadcrumbs(page, pages, includeBreadcrumb, pageNames.title, pathParent),
    // The paths read so far draw it again.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [page, pages, pathsRead, pageNames, peopleNamed],
  );
  // An inline database's piece names the view chosen there as it changes.
  useDatabaseViewChoices(breadcrumbs.some(({ id }) => inlineDatabasePieceBlock(id) !== undefined));
  const { hidden, visible } = useMemo(
    // A phone shows only the last piece: the page's, or the database's opened alone.
    () => currentOnly ? { hidden: [], visible: trailing ? [] : breadcrumbs.slice(-1) } : partitionTopBarBreadcrumbs(breadcrumbs),
    [breadcrumbs, currentOnly, trailing],
  );

  // The "…" spreads the pieces it hides out in its place, each titled one
  // cut to its first letters (revealedBreadcrumbLabel); they stay out — through a
  // click elsewhere, Escape and a rename — until another page opens, back
  // to the same page too. Pressed or keyed, the focus goes with the "…" to
  // the page, and the next Tab goes on to the first piece shown.
  const [revealedFor, setRevealedFor] = useState<string | null>(null);
  if (revealedFor !== null && revealedFor !== page.id) setRevealedFor(null);
  const revealed = revealedFor === page.id && hidden.length > 0;
  const firstRevealed = useRef<HTMLAnchorElement>(null);
  const focusRevealed = useRef(false);
  useLayoutEffect(() => {
    if (!revealed || !focusRevealed.current) return;
    focusRevealed.current = false;
    // Tab goes on from the piece before the first shown, which keeps no focus.
    const before = firstRevealed.current?.parentElement?.previousElementSibling?.querySelector<HTMLElement>("a");
    before?.focus({ preventScroll: true });
    before?.blur();
  }, [revealed]);

  // A piece the pointer rests on lists the pages beside its page:
  // a page of the workspace's own list, or a database a page of it
  // holds — its piece in the path or opened alone — listing what that page
  // holds, the database among them; not a database page standing in for
  // a page.
  const workspacePages = productPages?.pages, held = productPages?.inlineDatabases;
  const hover = useCrumbHover();
  const hoverable = (pageId: string) => !currentOnly && Boolean(workspacePages?.some(({ id }) => id === pageId));
  const heldDatabase = (id: string) => {
    const block = trailing?.id && id === trailing.id ? id : inlineDatabasePieceBlock(id);
    const database = block ? held?.find(({ containerId }) => containerId === block) : undefined;
    return database && hoverable(database.pageId) ? database : undefined;
  };
  // A database's page beyond the reader's own pages — the page's own piece
  // on its page, a page's above one under it — lists its database's other
  // pages, under the name of the piece it is listed under: its database's
  // or source's, past the items a sub-item sits under (TopBarCrumbRows.tsx).
  // One shared with a reader who doesn't open its database has no piece above.
  const rowAbove = (key: string) => {
    let over = breadcrumbs.findIndex(({ id }) => id === key) - 1;
    while (over > 0 && knownRowSource(breadcrumbs[over].id)) over -= 1;
    return over >= 0 ? breadcrumbs[over] : undefined;
  };
  const rowSource = (id: string) => currentOnly || !productPages?.session || hoverable(id) || !rowAbove(id) ? undefined : knownRowSource(id);
  const pieceHoverable = (id: string) => hoverable(id) || heldDatabase(id) !== undefined || rowSource(id) !== undefined;
  const hoveredPage = hover.open ? workspacePages?.find(({ id }) => id === hover.open?.key) : undefined;
  const hoveredHolder = hover.open ? heldDatabase(hover.open.key)?.pageId : undefined;
  const hoveredSource = hover.open && !hoveredPage && !hoveredHolder ? rowSource(hover.open.key) : undefined;
  const hoveredRows = useCrumbRows(productPages?.session, page.workspaceId, hoveredSource);
  const rowsList = (key: string) => {
    const piece = breadcrumbs.find(({ id }) => id === key), above = rowAbove(key);
    return piece && above ? crumbRowsList(piece.page, hoveredRows, t("topBar:crumbMenuDatabasePages", { name: above.label }), hrefFor(above.id)) : null;
  };
  // Its menu's way to the rest opens the database at the view its piece
  // would, read as the pointer comes, as for the database's piece.
  const readAhead = (pageId: string, current: boolean) => {
    const above = rowSource(pageId) !== undefined ? rowAbove(pageId) : undefined;
    return above ? readView(above.id) : current ? undefined : readView(pageId);
  };
  // The private and shared pages in their sidebar sections' order.
  const layout = useReadSidebarLayout(productPages?.session?.user.id ?? "", page.workspaceId) ?? DEFAULT_SIDEBAR_LAYOUT;
  // An inline database's piece passes through its block's row.
  const onPath = useMemo(() => new Set([...breadcrumbs.flatMap(({ id }) => {
    const block = inlineDatabasePieceBlock(id);
    return block ? [id, block] : [id];
  }), page.teamspaceId ?? ""]), [breadcrumbs, page.teamspaceId]);
  const hoveredList: CrumbMenuList | null = !hover.open || !workspacePages ? null
    : hoveredHolder ? { rows: pageRows(workspacePages, hoveredHolder, held ?? []) }
    : hoveredPage ? pagesBeside(hoveredPage, workspacePages, { shared: productPages?.sharedPageIds ?? [], workspaceWide: productPages?.workspaceWidePageIds ?? [] },
      { shared: t("sidebar:sharedPages"), private: t("sidebar:privatePages") },
      { shared: sidebarSection(layout, SIDEBAR_HOME_TAB, "shared").sort, private: sidebarSection(layout, SIDEBAR_HOME_TAB, "private").sort }, held)
    : hoveredSource ? rowsList(hover.open.key)
    : null;

  function openBreadcrumb(
    event: ReactMouseEvent<HTMLAnchorElement | HTMLButtonElement>,
    pageId: string,
  ) {
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    if (onOpenPage?.(pageId)) return;
    router.push(hrefFor(pageId));
  }

  // The last piece, the page's own or an inline database's opened alone:
  // on a phone it opens the path as a sheet,
  // elsewhere the rename popover under it.
  const [pathOpen, setPathOpen] = useState(false);
  // The page's "…" sheet opens the same sheet from its "이동 경로 보기" (pageHeadSheetOptions).
  useEffect(() => currentOnly ? onPagePathSheetRequest((pageId) => { if (pageId === page.id) setPathOpen(true); }) : undefined, [currentOnly, page.id]);
  function openCurrent(event: ReactMouseEvent<HTMLAnchorElement>) {
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    if (currentOnly) setPathOpen(true);
    else onRenameCurrent?.(renamePopoverUnder(event.currentTarget));
  }

  function link(breadcrumb: TopBarBreadcrumb<Page>, cut = false) {
    const current = breadcrumb.id === page.id && !trailing;
    return (
      <a
        ref={cut && breadcrumb === hidden[0] ? firstRevealed : undefined}
        className={styles.crumb}
        href={hrefFor(breadcrumb.id)}
        aria-current={current ? "page" : undefined}
        // The cut name keeps the whole one for readers.
        aria-label={cut ? breadcrumb.label : undefined}
        onClick={(event) => current ? openCurrent(event) : openBreadcrumb(event, breadcrumb.id)}
        onPointerOver={readAhead(breadcrumb.id, current)}
        {...(pieceHoverable(breadcrumb.id) ? hover.bind(breadcrumb.id) : {})}
      >
        <BreadcrumbContent breadcrumb={breadcrumb} cut={cut} current={current} />
      </a>
    );
  }

  return (
    <>
      {hidden.length > 0 && !revealed ? (
        <>
          <span className={styles.crumbWrap}>{link(visible[0])}</span>
          <span className={styles.crumbWrap} data-hidden-crumbs>
            <span className={styles.sep} aria-hidden="true">/</span>
            {/* The pointer on it names how many it hides in the dark tip
                (its title), and lists no pages. */}
            <button
              type="button"
              className={styles.crumb}
              aria-label={t("hiddenBreadcrumbPages")}
              aria-expanded={false}
              title={t("hiddenBreadcrumbCount", { count: hidden.length })}
              onClick={(event) => {
                // A press from the keyboard (no pointer detail) leaves Tab's place before the pieces.
                focusRevealed.current = event.detail === 0;
                setRevealedFor(page.id);
              }}
            >
              {/* Three full stops in the path's own words (24px, dots on the line). */}
              <span aria-hidden="true">...</span>
            </button>
          </span>
          {visible.slice(1).map((breadcrumb) => (
            <span key={breadcrumb.id} className={styles.crumbWrap}>
              <span className={styles.sep} aria-hidden="true">/</span>
              {link(breadcrumb)}
            </span>
          ))}
        </>
      ) : (revealed ? breadcrumbs : visible).map((breadcrumb, index) => {
        const cut = revealed && hidden.includes(breadcrumb);
        return (
          <span key={breadcrumb.id} className={styles.crumbWrap} data-revealed={cut ? "true" : undefined}>
            {index > 0 ? (
              <span className={styles.sep} aria-hidden="true">/</span>
            ) : null}
            {link(breadcrumb, cut)}
          </span>
        );
      })}
      {trailing ? (
        <span className={styles.crumbWrap} data-topbar-trailing-crumb>
          {visible.length > 0 ? <span className={styles.sep} aria-hidden="true">/</span> : null}
          <a className={styles.crumb} href={trailing.href} aria-current="page" onClick={openCurrent} {...(trailing.id && pieceHoverable(trailing.id) ? hover.bind(trailing.id) : {})}>
            {hasExplicitPageIcon(trailing.icon) ? (
              <span className={styles.crumbIcon} data-topbar-crumb-icon aria-hidden="true">
                <PageIconGlyph page={trailing.icon} size={18} fallback="none" />
              </span>
            ) : null}
            <span className={styles.crumbLabel} data-topbar-crumb-label {...ownWords()}>{trailing.label}</span>
          </a>
        </span>
      ) : null}
      {hover.open && hoveredList && workspacePages ? (
        <CrumbMenu key={hover.open.key} anchor={hover.open.anchor} pages={workspacePages} currentId={trailing ? trailing.id ?? "" : page.id} onPath={onPath}
          list={hoveredList} onStay={hover.stay} onLeave={hover.leave} onClose={hover.close} />
      ) : null}
      {pathOpen ? (
        <TopBarPathSheet page={page} pages={pages} userId={productPages?.session?.user.id ?? ""} onClose={() => setPathOpen(false)}
          rows={[
            ...breadcrumbs.map((breadcrumb) => ({
              key: breadcrumb.id, icon: <PageIconGlyph page={breadcrumb.page} size={PATH_SHEET_MARK} emojiBox={PATH_SHEET_MARK + 2} />, label: breadcrumb.label,
              onPress: () => {
                setPathOpen(false);
                if (breadcrumb.id === page.id && !trailing) return;
                if (!onOpenPage?.(breadcrumb.id)) router.push(hrefFor(breadcrumb.id));
              },
            })),
            ...(trailing ? [{
              key: "trailing", icon: <PageIconGlyph page={trailing.icon} size={PATH_SHEET_MARK} emojiBox={PATH_SHEET_MARK + 2} fallback="database" />, label: trailing.label,
              onPress: () => setPathOpen(false),
            }] : []),
          ]} />
      ) : null}
    </>
  );
}

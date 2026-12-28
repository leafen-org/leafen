import { useEffect, useMemo, useState, useSyncExternalStore, type ReactNode } from "react";
import type { PagePresentationChange } from "@/components/page/pagePresentation";
import { PageRenamePopover } from "@/components/page/PageRenamePopover";
import { TopBarBreadcrumbs, TopBarPath } from "@/components/page/TopBarBreadcrumbs";
import type { PhoneTitlePage } from "@/components/page/TopBarPhoneTitle";
import { TopBarTeamspaceCrumb } from "@/components/page/TopBarTeamspaceCrumb";
import { styles as topBarStyles } from "@/components/page/topBarStyles";
import { useProductPages } from "@/components/product/productPagesContext";
import type { DatabaseRowPageRow } from "@/databaseRowPageWire.generated";
import { inlineDatabaseOpenedAlone } from "@/lib/inlineDatabaseFullPage";
import { dataSourcePieceId, inlineDatabasePieceId, knownPathAboveId, rememberDrawnRowPiece } from "@/lib/pagePathPieces";
import { pagePathUnread, pagePathWaitsForMaking, usePagePathsAbove } from "@/lib/usePagePathsAbove";
import { onServerAnswersAgain, onServerAway, serverAway } from "@/lib/serverAnswers";
import { routeInfoFromPath } from "@/lib/router";
import type { Page } from "@/types";
import type { TitleValue } from "@/lib/titleMerge";
import type { TextSpan } from "@/lib/types";
import { untitledPageDisplayTitle } from "../../lib/pageTitle";
import { titleWithClosedMentions } from "@/lib/closedMentions";

/** A database page as the last piece of a path, under the page its database lives on; as a page, its menu's too. */
export function rowPathPage(row: DatabaseRowPageRow, title: string, workspaceId: string): Page {
  return {
    id: row.id, workspaceId, teamspaceId: "", title, content: "", revision: 0, cursor: 0,
    parentId: row.containerPageId, position: 0, isLocked: row.locked, inTrash: Boolean(row.trashedAt),
    ...(row.archivedAt ? { archivedAt: row.archivedAt } : {}),
    icon: row.icon, iconType: row.iconType, cover: row.cover, coverPosition: row.coverPosition,
    font: row.font, smallText: row.smallText, fullWidth: row.fullWidth,
    tableOfContentsDisplay: row.tableOfContentsDisplay === "off" ? "off" : "default", inlineCommentsDisplay: "default",
    backlinksDisplay: "default", pageCommentsDisplay: "default", kind: "page",
    createdAt: row.createdAt, updatedAt: row.updatedAt, createdBy: row.createdBy, lastEditedBy: row.lastEditedBy,
  };
}

/** An inline database, as a piece of its pages' path. */
export type RowPathDatabase = {
  blockId: string;
  title: string;
  /** Its title is what it goes by while it has no name of its own — its sources' ("A 및 B"), an untitled one's — drawn whole where the "…" cuts names (revealedBreadcrumbLabel). */
  unnamed?: boolean;
  /** Its name's spans, which say its mentions (closedMentions.ts). */
  titleSpans?: readonly TextSpan[];
  icon: Pick<Page, "icon" | "iconType">;
  /** The database opened alone as a page. */
  href: string;
  /** It holds several sources, the page's source a piece of its own under it: the path through it alone isn't whole. */
  several?: boolean;
  /** The page's source, its piece under the database's while it holds several; with it the path is whole. */
  source?: RowPathSource;
  /** Read from a linked view of it, which knows its block alone: the workspace's list names it (rowPathDatabaseHere.ts). */
  linked?: boolean;
};

/** A database page's source, as a piece of its path. */
export type RowPathSource = {
  id: string;
  title: string;
  /** Untitled: its title is what it goes by meanwhile ("새 데이터 소스"), as an unnamed database's. */
  unnamed?: boolean;
  titleSpans?: readonly TextSpan[];
  icon: Pick<Page, "icon" | "iconType">;
  /** The database opened alone at the source's view. */
  href: string;
};

/** A piece's own title and spans, or, while it has none, the name it goes by (pagePathPieces.ts pieceNames). */
function pieceNames(piece: Pick<RowPathDatabase, "title" | "titleSpans" | "unnamed">) {
  if (piece.unnamed) return { title: "", ...(piece.title ? { untitledName: piece.title } : {}) };
  return { title: piece.title, ...(piece.titleSpans ? { titleSpans: [...piece.titleSpans] } : {}) };
}

/** The inline database's piece: under the page holding it, over its pages; its page locked, archived or in the trash is the page's own. */
function databasePathPage(database: RowPathDatabase, row: DatabaseRowPageRow, workspaceId: string): Page {
  return {
    ...rowPathPage(row, "", workspaceId),
    ...pieceNames(database),
    id: inlineDatabasePieceId(database.blockId), parentId: row.containerPageId, kind: "database",
    icon: database.icon.icon, iconType: database.icon.iconType, cover: "", isLocked: false, inTrash: false, archivedAt: undefined,
  };
}

/** The source's piece of a database of several: under the database's, over its pages, as the server names it (pagePathPieces.ts). */
function sourcePathPage(source: RowPathSource, row: DatabaseRowPageRow, databasePieceId: string, workspaceId: string): Page {
  return {
    ...rowPathPage(row, "", workspaceId),
    ...pieceNames(source),
    id: dataSourcePieceId(source.id), parentId: databasePieceId, kind: "database",
    icon: source.icon.icon, iconType: source.icon.iconType, cover: "", isLocked: false, inTrash: false, archivedAt: undefined,
  };
}

/** The page's stored title and the spans spelling it, for its piece to draw their custom emoji. */
type RowSpelledTitle = { title: string; titleSpans?: readonly TextSpan[] };

/** The page's verification as read, none while it isn't (PageNameVerifiedMark). */
type RowPathVerification = { verifiedAt?: string | null; verificationExpiresAt?: string | null } | null;

/**
 * A database page drawn here as its path's piece, under the piece the
 * server named above it, else its source's piece while its database holds
 * several, its inline database's piece, the page it is a sub-item of or the
 * page holding its database; and its inline database's and source's
 * pieces. While the workspace's pages are here it names itself so for the
 * pages under it (pagePathPieces.ts rememberDrawnRowPiece), each time its
 * name, its mark or its place changes — its verification too, once read
 * (`verified`), for the mark after its name in their paths — and with its
 * source, whose other pages its piece's menu lists (TopBarCrumbRows.tsx).
 */
function useRowPathPiece({ database, drawsPath = false, empty, pages, row, spelled, title, untitled, verified, workspaceId }: {
  database?: RowPathDatabase; drawsPath?: boolean; empty?: boolean; pages?: readonly Page[]; row: DatabaseRowPageRow; spelled?: RowSpelledTitle; title: string;
  untitled?: string; verified?: RowPathVerification; workspaceId: string;
}) {
  const databasePage = useMemo(() => database ? databasePathPage(database, row, workspaceId) : null, [database, row, workspaceId]);
  const sourcePage = useMemo(() => database?.several && database.source && databasePage
    ? sourcePathPage(database.source, row, databasePage.id, workspaceId) : null, [database, databasePage, row, workspaceId]);
  // A wiki's page under another of its pages sits under that page in its
  // path; a database's own sub-items aren't among the workspace's pages.
  const above = row.subitemParentId && pages?.some(({ id }) => id === row.subitemParentId) ? row.subitemParentId : null;
  const named = knownPathAboveId(row.id);
  // Under its source's piece, while its database holds several, else under its database's.
  const overPage = sourcePage ?? databasePage;
  // Its piece draws its title's custom emoji by its spans while they spell the title shown (TitleWithCustomEmoji).
  const spelledTitle = spelled?.titleSpans?.length && titleWithClosedMentions(spelled.title, spelled.titleSpans) === title
    ? JSON.stringify({ title: spelled.title, titleSpans: spelled.titleSpans }) : "";
  // While its title is blank — its field emptied as it is typed in too — it goes by its database's name for its untitled pages, as its title's place does (untitledRowPageName).
  const verifiedAt = verified ? verified.verifiedAt ?? "" : undefined, verificationExpiresAt = verified?.verificationExpiresAt ?? "";
  const page = useMemo(() => ({
    ...rowPathPage(row, title, workspaceId),
    ...(spelledTitle ? JSON.parse(spelledTitle) as { title: string; titleSpans: TextSpan[] } : {}),
    ...(named ? { parentId: named } : overPage ? { parentId: overPage.id } : above ? { parentId: above } : {}),
    ...(untitled ? { untitledName: untitled } : {}),
    ...(verifiedAt !== undefined ? { verifiedAt, verificationExpiresAt } : {}),
    ...(empty !== undefined ? { hasContent: !empty } : {}),
  }), [above, empty, named, overPage, row, spelledTitle, title, untitled, verifiedAt, verificationExpiresAt, workspaceId]);
  const listed = Boolean(pages), databaseHref = database?.href, sourceHref = database?.source?.href, dataSourceId = row.dataSourceId;
  useEffect(() => {
    if (!listed) return;
    rememberDrawnRowPiece(page, [
      ...(databasePage && databaseHref ? [{ page: databasePage, href: databaseHref }] : []),
      ...(sourcePage && sourceHref ? [{ page: sourcePage, href: sourceHref }] : []),
    ], dataSourceId, drawsPath);
  }, [databaseHref, databasePage, dataSourceId, drawsPath, listed, page, sourceHref, sourcePage]);
  return { databasePage, named, page, sourcePage };
}

const NO_PAGES: readonly [] = [];

function subscribeServerAway(listener: () => void) {
  const stopAway = onServerAway(listener), stopBack = onServerAnswersAgain(listener);
  return () => { stopAway(); stopBack(); };
}

/**
 * A database page drawn in a peek, which draws no path, names itself as a
 * piece all the same (useRowPathPiece): a page made in its body draws its
 * path through it once it shows whole — opened so from a center peek, or
 * from the side peek it opens in (pagePeek.ts hrefOfPageMadeIn).
 */
export function RowPathPiece(props: { database?: RowPathDatabase; row: DatabaseRowPageRow; spelled?: RowSpelledTitle; title: string; untitled?: string;
  verified?: RowPathVerification; workspaceId: string }) {
  const pages = useProductPages()?.pages;
  // The paths read meanwhile place it again.
  usePagePathsAbove(NO_PAGES);
  useRowPathPiece({ ...props, pages });
  return null;
}

/**
 * A database page opened as a full page shows its path:
 * the pages above the page its database lives on, that page, an inline
 * database, the page's source while its database holds several, and the
 * database page.
 * The server names the pieces (pagePathPieces.ts): a page whose path it has never named waits for
 * it, its path drawn once whole, and one it named before draws that while it reads it again; one
 * made here that the server doesn't have yet draws at once through the database it was made in
 * (rowPathDatabaseHere.ts), or what it knows once the server is out of reach. Without the server
 * the page draws the path its copy here keeps (usePagePathsAbove.ts), as it drew it with the
 * server; a read that fails otherwise, or a page kept without one, draws the path from the
 * reader's pages and the inline database given. The database's piece returns to the database the
 * page was opened over; the page's own renames it. Without the workspace's pages, as on a public
 * page, or when neither the database's page is among them nor the server names a piece above, it
 * offers the way back instead.
 */
export function RowPagePath({ alone, currentOnly, database, empty, fallback, onReturn, rename, row, spelled, title, trailing, untitled, verified, workspaceId }: {
  /**
   * One of the page's own databases opened alone (RowPageDatabaseAlone):
   * the path's last piece, after the page, which then opens the page.
   */
  alone?: { blockId: string; title: string; titleSpans?: readonly TextSpan[]; icon: Pick<Page, "icon" | "iconType"> };
  /** Only the page's own piece, which opens the path, as on a phone. */
  currentOnly?: boolean;
  /** The inline database the page is in; none for a full-page database. */
  database?: RowPathDatabase;
  /** Its body held nothing as it opened: its piece's menu row is a blank page's (TopBarCrumbRows.tsx). */
  empty?: boolean;
  fallback: ReactNode;
  /** Returns to the database the page is open over. */
  onReturn(): void;
  /** Renames the page from the rename popover, where its title can change. */
  rename?: {
    title: string;
    /** The title's spans as its reader reads them: its mentions, which the popover shows and keeps. */
    titleSpans?: readonly TextSpan[];
    onTitleChange(title: string, spans: TextSpan[] | undefined, typedOn: TitleValue): void;
    onPresentationChange?(change: PagePresentationChange): void;
  };
  row: DatabaseRowPageRow;
  spelled?: RowSpelledTitle;
  title: string;
  /** What follows the path in its place, or the fallback in its stead: a database alone's lock (RowPageDatabaseAlone), a full database page's (DatabaseRowPage). */
  trailing?: ReactNode;
  /** What the page is called while its title is blank (untitledRowPageName). */
  untitled?: string;
  /** Its verification once read, which its piece carries for the paths of the pages under it (useRowPathPiece). */
  verified?: RowPathVerification;
  workspaceId: string;
}) {
  const productPages = useProductPages();
  const pages = productPages?.pages;
  const [renameAt, setRenameAt] = useState<{ top: number; left: number } | null>(null);
  // A page moved to another database or page reads its path again at once.
  const place = `${row.containerPageId}/${row.dataSourceId}/${row.subitemParentId ?? ""}`;
  usePagePathsAbove(pages ? [{ id: row.id, workspaceId, place }] : [], { fresh: true });
  const { databasePage, named, page, sourcePage } = useRowPathPiece({ database, drawsPath: true, empty, pages, row, spelled, title, untitled, verified, workspaceId });
  const alonePage = useMemo(() => alone ? {
    ...rowPathPage(row, alone.title, workspaceId), ...(alone.titleSpans ? { titleSpans: [...alone.titleSpans] } : {}),
    id: alone.blockId, parentId: row.id, kind: "database" as const, icon: alone.icon.icon, iconType: alone.icon.iconType,
    cover: "", isLocked: false, inTrash: false, archivedAt: undefined,
  } : null, [alone, row, workspaceId]);
  const pathPages = useMemo(() => {
    const listed = pages && databasePage ? [...pages, databasePage, ...(sourcePage ? [sourcePage] : [])] : pages;
    return listed && alonePage ? [...listed, page] : listed;
  }, [alonePage, databasePage, page, pages, sourcePage]);
  // One made here whose path waits for the server to make it draws at once
  // what this window knows, so a new page draws its path at once,
  // when that is whole — through its database as the page it was made in
  // held it, its source too while it holds several, or as the workspace's
  // list names the database a linked view showed it in, or under the
  // database's page it is in — and whatever it is once the server is out
  // of reach, which may make it long after.
  const container = pathPages?.find(({ id }) => id === row.containerPageId);
  const wholeHere = container?.kind === "database" || container?.isWiki === true || Boolean(database && (!database.several || sourcePage));
  const away = useSyncExternalStore(subscribeServerAway, serverAway, serverAway);
  if (pathPages && productPages?.session && !currentOnly && pagePathUnread(row.id) && !(pagePathWaitsForMaking(row.id) && (wholeHere || away))) {
    return <div className={topBarStyles.left} data-row-page-path data-path-pending />;
  }
  if (!pathPages) return <>{fallback}{trailing}</>;
  // Shared with a reader who doesn't open its database, it heads what they
  // have of it: its own piece alone, no way back to a database closed to them.
  if (!named && !pathPages.some(({ id }) => id === row.containerPageId)) {
    const alonePiece = { ...page, parentId: "" };
    return (
      <RowPathBox phone={currentOnly ? { page: alonePiece, pages: [alonePiece] } : undefined} alone>
        <TopBarBreadcrumbs page={alonePiece} pages={[alonePiece]} known currentOnly={currentOnly} onRenameCurrent={rename ? setRenameAt : undefined} />
        {rename && renameAt ? (
          <PageRenamePopover page={page} title={rename.title} titleSpans={rename.titleSpans} untitled={untitledPageDisplayTitle(page)} at={renameAt}
            onTitleChange={rename.onTitleChange} onPresentationChange={rename.onPresentationChange} onClose={() => setRenameAt(null)} />
        ) : null}
        {trailing}
      </RowPathBox>
    );
  }
  return (
    <RowPathBox phone={currentOnly ? { page: alonePage ?? page, pages: pathPages } : undefined}>
      {productPages?.session && !currentOnly ? (
        <TopBarTeamspaceCrumb page={page} pages={pathPages} session={productPages.session} />
      ) : null}
      <TopBarBreadcrumbs page={alonePage ?? page} pages={pathPages} currentOnly={currentOnly}
        onRenameCurrent={rename && !alonePage ? setRenameAt : undefined}
        hrefOf={(pageId) => pageId === databasePage?.id ? database?.href : pageId === sourcePage?.id ? database?.source?.href : undefined}
        onOpenPage={(pageId) => {
          // Under a database of its own opened alone, the page's piece opens the page.
          if (pageId === row.id || pageId === alonePage?.id) return pageId !== row.id || !alonePage;
          const route = routeInfoFromPath(window.location.pathname);
          // The database's piece goes to the database opened alone, unless that is where the page is open.
          if (pageId === databasePage?.id) {
            if (!database || inlineDatabaseOpenedAlone() !== database.blockId) return false;
            onReturn();
            return true;
          }
          if (pageId !== row.containerPageId || route.kind !== "page" || route.pageId !== pageId) return false;
          onReturn();
          return true;
        }} />
      {rename && renameAt ? (
        <PageRenamePopover page={page} title={rename.title} titleSpans={rename.titleSpans} untitled={untitledPageDisplayTitle(page)} at={renameAt}
          onTitleChange={rename.onTitleChange} onPresentationChange={rename.onPresentationChange} onClose={() => setRenameAt(null)} />
      ) : null}
      {trailing}
    </RowPathBox>
  );
}

/**
 * The box of a row page's path. On a phone the page's piece waits until the
 * page's title has scrolled away, the page above it on a second line, as a
 * page's bar names its page (TopBarPath).
 */
function RowPathBox({ alone = false, children, phone }: { alone?: boolean; children: ReactNode; phone?: PhoneTitlePage }) {
  return phone ? (
    <TopBarPath className={topBarStyles.left} phone={phone} data={{ "data-row-page-path": "", ...(alone ? { "data-path-alone": "" } : {}) }}>{children}</TopBarPath>
  ) : <div className={topBarStyles.left} data-row-page-path data-path-alone={alone ? "" : undefined}>{children}</div>;
}

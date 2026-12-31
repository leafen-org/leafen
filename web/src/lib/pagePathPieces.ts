import { dataSourceDisplayTitle, untitledDatabaseSourcesName, type DatabaseSourceTitle } from "@/components/editor/databaseTitles";
import type { Page } from "@/types";
import type { TextSpan } from "@/lib/types";
import { chosenViewHref } from "./databaseViewChoice";
import { pageAddressId, rememberInlineDatabaseAddress } from "./inlineDatabaseAddress";
import { pageHref } from "./navigation";

/**
 * The pieces of pages' paths this window has read from the server
 * (page_path_route.go), for the paths the reader's own page list can't draw:
 * above a database's page its database — a full-page one by its page, an
 * inline one by its block — and, while it holds several sources, the page's
 * source ("… / DB / 소스 / 행"), and the database
 * pages a page under one sits below. Each piece is a stand-in page linked to
 * the piece above it, so a path goes on from the reader's pages through
 * them.
 */

/** A piece as the server reads it, from the top down. */
export type PagePathPieceWire = {
  kind: "page" | "database" | "source";
  id: string;
  pageId: string;
  blockId?: string;
  viewId?: string;
  title: string;
  /** The title's spans as its reader reads them, while it holds a mention. */
  titleSpans?: TextSpan[];
  icon: string;
  iconType: string;
  teamspaceId?: string;
  row?: boolean;
  /** A database's page: its source, whose other pages its piece's menu lists (TopBarCrumbRows.tsx). */
  dataSourceId?: string;
  /** What a database's page without a title is called (page_path_route.go pagePathUntitledName). */
  untitledName?: string;
  archivedAt?: string;
  sourceTitles?: DatabaseSourceTitle[];
  /** A database template's page: the source it is a template of (page_path_route.go). */
  templateOf?: string;
  /** A page's verification: a verified piece's mark after its name, a database's page too (PageNameVerifiedMark). */
  verifiedAt?: string;
  verificationExpiresAt?: string;
  /** A page in the trash itself, since `trashedAt`, sent there by `trashedBy`: the pages under it are there with it (page_path_trash.go). */
  inTrash?: boolean;
  trashedAt?: string;
  trashedBy?: string;
};

/** What a piece's name and address are read from, as a workspace update's place carries it too. */
export type PagePathPlace = Pick<PagePathPieceWire, "kind" | "id" | "pageId" | "blockId" | "viewId" | "title" | "sourceTitles">;

const pieces = new Map<string, { page: Page; href: string }>();
/** The piece just above each page asked for, "" when none is the reader's. */
const above = new Map<string, string>();
/** Each template's piece: the source it is a template of and the database piece over it. */
const templatePieces = new Map<string, { dataSourceId: string; database?: PagePathPieceWire }>();
/** Each database page's piece: the source it is a page of. */
const rowSources = new Map<string, string>();
const listeners = new Set<() => void>();
let version = 0;

const INLINE_DATABASE_PIECE = "inline-database:";
const DATA_SOURCE_PIECE = "data-source:";

/** An inline database's piece: its block, apart from pages' IDs. */
export function inlineDatabasePieceId(blockId: string) {
  return `${INLINE_DATABASE_PIECE}${blockId}`;
}

/** A source's piece, under its database of several: its ID, apart from pages' IDs. */
export function dataSourcePieceId(dataSourceId: string) {
  return `${DATA_SOURCE_PIECE}${dataSourceId}`;
}

/** Whether a piece stands for a source of several, under its database's piece. */
export function pathPieceIsSource(id: string) {
  return id.startsWith(DATA_SOURCE_PIECE);
}

/** The inline database's block a piece stands for; none for another piece. */
export function inlineDatabasePieceBlock(id: string) {
  return id.startsWith(INLINE_DATABASE_PIECE) ? id.slice(INLINE_DATABASE_PIECE.length) : undefined;
}

/**
 * Whether a piece is a page, at its own address: an inline database's and a
 * source's pieces stand in as pages only to be drawn — no page has their IDs,
 * and each opens the database alone at a view, at the address it was named
 * with.
 */
export function pathPieceIsPage(id: string) {
  return !id.startsWith(INLINE_DATABASE_PIECE) && !id.startsWith(DATA_SOURCE_PIECE);
}

function pieceId(wire: PagePathPieceWire) {
  if (wire.kind === "source") return dataSourcePieceId(wire.id);
  return wire.kind === "database" && wire.blockId ? inlineDatabasePieceId(wire.blockId) : wire.id;
}

/**
 * Where a piece opens: a page at its address; a database at the view its
 * reader (`userId`) last chose on it in this browser (chosenViewHref), else an
 * inline one alone at the view the server names, its first, a full-page one
 * at its page; a source of several at the view the server names, that
 * source's first, whatever was last chosen there. The server can't know a
 * choice kept in a browser, and the database opened at a view an address
 * names keeps it as this person's choice (chosenDatabaseView).
 */
export function pagePathPlaceHref(wire: PagePathPlace, userId?: string) {
  if (wire.kind === "page") return pageHref(wire.id);
  const view = wire.viewId ? new URLSearchParams({ v: wire.viewId }) : undefined;
  if (wire.blockId) rememberInlineDatabaseAddress(wire.blockId, wire.pageId);
  const href = wire.blockId ? pageHref(wire.blockId, view) : pageHref(wire.pageId, wire.kind === "source" ? view : undefined);
  return wire.kind === "database" && userId ? chosenViewHref(href, wire.blockId || pageAddressId(wire.pageId), userId) : href;
}

/**
 * A piece's name: a page's and a full-page database's their titles (an
 * untitled one named by its kind where drawn), an inline database's its first
 * source's or, while it holds several, its own, its sources' ("A 및 B")
 * while it has none (inlineDatabaseName), a source's its own ("새 데이터 소스"
 * untitled).
 */
export function pagePathPlaceTitle(wire: PagePathPlace) {
  if (wire.kind === "source") return dataSourceDisplayTitle(wire.title, 2);
  const titles = wire.sourceTitles ?? [];
  return wire.title || (wire.kind === "database" && titles.length > 0 ? untitledDatabaseSourcesName(titles) : "");
}

/**
 * A piece's own title, and what it goes by while it has none: a row as the
 * server names it, an unnamed database by its sources ("A 및 B"), an untitled
 * source "새 데이터 소스" — kept apart from a title, which alone the "…" cuts
 * (revealedBreadcrumbLabel).
 */
function pieceNames(wire: PagePathPieceWire) {
  const name = pagePathPlaceTitle(wire);
  const title = name === wire.title ? wire.title : "";
  return { title, untitledName: title ? wire.untitledName : wire.untitledName || name || undefined };
}

function piecePage(wire: PagePathPieceWire, id: string, parentId: string, workspaceId: string): Page {
  const { title, untitledName } = pieceNames(wire);
  return {
    id, workspaceId, teamspaceId: wire.teamspaceId ?? "", title, content: "", revision: 0, cursor: 0,
    // Its mentions as a plain title says them (closedMentions.ts).
    ...(title && wire.titleSpans?.length ? { titleSpans: wire.titleSpans } : {}),
    parentId, position: 0, isLocked: false, inTrash: wire.inTrash === true, ...(wire.archivedAt ? { archivedAt: wire.archivedAt } : {}),
    ...(wire.inTrash && wire.trashedAt ? { trashedAt: wire.trashedAt } : {}),
    ...(wire.verifiedAt ? { verifiedAt: wire.verifiedAt, verificationExpiresAt: wire.verificationExpiresAt ?? "" } : {}),
    ...(untitledName ? { untitledName } : {}),
    icon: wire.icon, iconType: wire.iconType || "none", cover: "", coverPosition: 0, font: "default", smallText: false, fullWidth: false,
    backlinksDisplay: "default", pageCommentsDisplay: "default", tableOfContentsDisplay: "default", inlineCommentsDisplay: "default",
    // Who sent a page in the trash there, as a trashed page's last edit says (PageTrashBanner).
    kind: wire.kind === "page" ? "page" : "database", createdAt: "", updatedAt: "", createdBy: "", lastEditedBy: wire.inTrash ? wire.trashedBy ?? "" : "",
  };
}

/**
 * Keeps the paths the server read, by the page each is above, and by each
 * page on the way: a database page above a page under it is placed by its
 * path too, wherever a list holds it.
 */
export function rememberPagePaths(workspaceId: string, paths: Record<string, readonly PagePathPieceWire[]>) {
  for (const [pageId, wires] of Object.entries(paths)) {
    let parentId = "";
    let database: PagePathPieceWire | undefined;
    for (const wire of wires) {
      const id = pieceId(wire);
      pieces.set(id, { page: piecePage(wire, id, parentId, workspaceId), href: pagePathPlaceHref(wire) });
      if (wire.kind === "page") above.set(id, parentId);
      if (wire.kind === "database") database = wire;
      if (wire.templateOf) templatePieces.set(id, { dataSourceId: wire.templateOf, database });
      if (wire.row && wire.dataSourceId) rowSources.set(id, wire.dataSourceId);
      parentId = id;
    }
    above.set(pageId, parentId);
  }
  version += 1;
  for (const listener of listeners) listener();
}

/** A database's page as a piece, by the name and mark a list draws it with, under `parentId`. */
export function rowPiecePage(row: { id: string; title: string; icon?: string | null; iconType?: string | null }, parentId: string, workspaceId: string): Page {
  return piecePage({ kind: "page", id: row.id, pageId: row.id, title: row.title, icon: row.icon ?? "", iconType: row.iconType ?? "none", row: true }, row.id, parentId, workspaceId);
}

/**
 * Names a database's page drawn here — opened whole or in a peek, or a row
 * of a sidebar section a page is being made under — as a piece, for the
 * pages under it: such a page's path goes on up through it from its first
 * frame, before the server has read a path above that page. One just made
 * in its body, which the server had yet to make, drew only its own name
 * meanwhile, not "… / 행 / 새 페이지", and the parent key went nowhere. The piece sits
 * under the one the server named above the page, else under `row.parentId`
 * as its drawer places it: its inline database and, of several, its source
 * (`over`, named with it unless the server named them), the page it is a
 * sub-item of, the page holding its database. A path the server reads through the page names it
 * again (rememberPagePaths). Paths drawn are drawn again where the piece
 * sits elsewhere than it did; a new piece, and a piece's name and mark, are
 * read by the next drawing — no path drawn runs through a piece not yet
 * named but the page's own, which it draws open whole (`drawsPath`).
 */
export function rememberDrawnRowPiece(row: Page, over: readonly { page: Page; href: string }[] = [], dataSourceId?: string, drawsPath = false) {
  // A source learned draws the paths through the piece again, for its menu (knownRowSource): none for a page new here
  // that a peek shows, whose press then drew the page under it, its bar and its views a second time.
  const learned = Boolean(dataSourceId) && rowSources.get(row.id) !== dataSourceId && (drawsPath || pieces.has(row.id));
  if (dataSourceId) rowSources.set(row.id, dataSourceId);
  const named = above.get(row.id);
  const parentId = named || row.parentId;
  const known = pieces.get(row.id)?.page;
  const was = known?.parentId;
  for (const piece of named ? [] : over) if (!pieces.has(piece.page.id)) pieces.set(piece.page.id, piece);
  // Drawn where its verification isn't read, it keeps the one the server named, for its mark (PageNameVerifiedMark).
  const marked = row.verifiedAt === undefined && known?.verifiedAt
    ? { ...row, verifiedAt: known.verifiedAt, verificationExpiresAt: known.verificationExpiresAt } : row;
  pieces.set(row.id, { page: parentId === row.parentId ? marked : { ...marked, parentId }, href: pageHref(row.id) });
  if (!learned && (was === undefined || was === parentId)) return;
  version += 1;
  for (const listener of listeners) listener();
}

export function subscribePagePaths(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function pagePathsVersion() {
  return version;
}

/** The source a database page's piece is a page of, as the server named it or its page was drawn (rememberDrawnRowPiece). */
export function knownRowSource(id: string) {
  return rowSources.get(id);
}

/** A piece the server named, as a page. */
export function knownPathPage(id: string) {
  return pieces.get(id)?.page;
}

/**
 * Where a piece the server named opens, where that isn't a page's own
 * address: an inline database's at the view its reader (`userId`) last chose
 * there, as its place opens it (pagePathPlaceHref).
 */
export function knownPathHref(id: string, userId?: string) {
  const href = pieces.get(id)?.href;
  if (!href || href === pageHref(id)) return undefined;
  const blockId = inlineDatabasePieceBlock(id);
  return blockId && userId ? chosenViewHref(href, blockId, userId) : href;
}

/**
 * The database template a page sits under, by the path the server read
 * above it: the template's page, the source it is a template of and the
 * database over it — its name and mark as the path names them (a full-page
 * database's page's, an inline one's first source's) and the page holding
 * it. None for a page not under one, or whose path is unread.
 */
export function knownPathTemplate(pageId: string) {
  const seen = new Set<string>();
  for (let id = above.get(pageId); id && !seen.has(id); id = pieces.get(id)?.page.parentId || undefined) {
    seen.add(id);
    const template = templatePieces.get(id);
    if (!template) continue;
    const { database } = template;
    return {
      templateId: id, dataSourceId: template.dataSourceId,
      database: database ? { title: pagePathPlaceTitle(database), icon: database.icon, iconType: database.iconType || "none", pageId: database.pageId, blockId: database.blockId } : undefined,
    };
  }
  return undefined;
}

/** Forgets the path read above a page that has gone elsewhere, for it to be read again where it is now. */
export function forgetPagePath(pageId: string) {
  if (!above.delete(pageId)) return;
  version += 1;
  for (const listener of listeners) listener();
}

/**
 * Whether the path read above a page passes through any of the given pages:
 * the page itself, or a page or piece above it as the path named them.
 */
export function pathPassesThrough(pageId: string, through: ReadonlySet<string>) {
  const seen = new Set<string>();
  for (let current: string | undefined = pageId; current && !seen.has(current);) {
    if (through.has(current)) return true;
    seen.add(current);
    current = above.get(current) ?? (pieces.get(current)?.page.parentId || undefined);
  }
  return false;
}

/** The piece just above a page the server was asked about: "" for none, undefined until asked. */
export function knownPathAboveId(pageId: string) {
  return above.get(pageId);
}

/**
 * The page above a page in its path: where the reader's own list has it, for
 * a page it holds; for a database's page, which it doesn't, the piece the
 * server named above it — the database or source between the page and the one
 * holding them, which no list holds —, else the reader's own page above it,
 * else the piece the server named.
 */
export function pathParent(page: Pick<Page, "id" | "parentId">, local: (id: string) => Page | undefined): Page | undefined {
  // Whatever a path read before it got there said: a database's page restored
  // to private pages draws at their top at once, and one moved out of an
  // inline database under the page it went to. A piece drawn by itself
  // (RowPageReading) is none of the list's.
  const mine = local(page.id), own = page.parentId ? local(page.parentId) : undefined;
  if (mine && mine !== pieces.get(page.id)?.page && (own || (!page.parentId && !mine.parentId))) return own;
  const named = above.get(page.id);
  const piece = named ? pieces.get(named) : undefined;
  if (named && piece && piece.page.kind === "database" && !local(named)) return piece.page;
  if (own) return own;
  const id = named ?? page.parentId;
  return id ? local(id) ?? pieces.get(id)?.page : undefined;
}

/** Whether a page's path goes past the reader's own pages: one above it isn't among them. */
export function pathLeavesOwnPages(page: Pick<Page, "id" | "parentId">, local: (id: string) => Page | undefined) {
  const seen = new Set<string>();
  for (let current: Pick<Page, "id" | "parentId"> | undefined = page; current?.parentId && !seen.has(current.id);) {
    seen.add(current.id);
    current = local(current.parentId);
    if (!current) return true;
  }
  return false;
}

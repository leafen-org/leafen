import { createContext } from "react";
import { i18next } from "@/i18n";
import type { GraphDataSource, GraphView } from "@/contentGraph";
import type { DatabaseDataSourceMoveBackRequest, DatabaseDataSourceMoveRequest } from "@/databaseDataSourceWire.generated";
import type { DataSourceMoved } from "@/lib/nativeDataSourceManager";
import type { DatabaseContainerSource } from "@/lib/databaseContainerPicker";
import type { Page, Session } from "@/types";
import { dataSourceDisplayTitle, type DatabaseSourceTitle } from "../editor/databaseTitles";
import type { SourcesBeside } from "./useSourcesBeside";

// The Manage data sources panel opens deep inside the database toolbar, so it
// reaches its database block through this context.
export type DatabaseDataSourcesSurface = {
  databaseId: string;
  /** The page holding the database, its workspace and who changes it, which a source's move picks a page in. */
  pageId: string;
  workspaceId: string;
  session?: Session | null;
  /** A locked database lists its sources without changing them. */
  readOnly?: boolean;
  /**
   * Whether the reader may change which sources it holds: add one, link another database's or take one off
   * (NativeDataSourceManager.sourcesChange). One who may not still turns its views among those it holds.
   */
  sourcesChange: boolean;
  /** Its own sources, each one it keeps in the trash where it stands marked `sourceInTrash`. */
  own: readonly GraphDataSource[];
  /**
   * How many sources name it (databaseNamingSourceIds), those it links
   * among them: an untitled one of several is "새 데이터 소스". One sent to
   * the trash with its views isn't counted.
   */
  naming: number;
  /** While it holds several: their titles and its own name, which end its sources' places ("… / A 및 B", databaseSourcePlace). */
  sourceTitles?: readonly DatabaseSourceTitle[];
  databaseTitle?: string;
  /**
   * Sources other databases own, each with where it opens (useLinkedSourceHref),
   * the database holding it and that database's page.
   */
  linked: readonly { dataSourceId: string; title: string; titleSpans?: readonly unknown[]; icon?: string; iconType?: GraphDataSource["iconType"]; href?: string; sourceContainerId?: string; pageId?: string }[];
  add(): Promise<boolean>;
  link(candidate: DatabaseContainerSource): Promise<boolean>;
  /**
   * Whether the database takes a new view of another database's source, and
   * another source of its own (lib/databaseSourceHistory.ts); what it doesn't
   * goes `beside` it, `add`, `link` and `switchView` putting it there.
   */
  takesLinked: boolean;
  takesOwn: boolean;
  beside: SourcesBeside | null;
  /** The database's views; one alone keeps its source. */
  viewCount: number;
  /** Its views themselves, which a new view of a linked source may take after too (DatabaseViewSourceViews). */
  views?: readonly GraphView[];
  /** How many of the database's views show each of its sources, as the source rows count them. */
  viewCounts: Readonly<Record<string, number>>;
  /**
   * Turns a view of the database to another source, linking it first when it
   * is another database's; "beside" where the source went beside the
   * database, a view just made to ask for it (`made`) gone.
   */
  switchView(viewId: string, candidate: DatabaseContainerSource, made?: boolean): Promise<boolean | "beside">;
  unlink(dataSourceId: string): Promise<boolean>;
  move(dataSourceId: string, target: DatabaseDataSourceMoveRequest): Promise<DataSourceMoved | null>;
  /** Undoes a move of the source alone, back into this database. */
  moveBack(dataSourceId: string, back: Omit<DatabaseDataSourceMoveBackRequest, "databaseId">): Promise<"moved" | "moving" | "refused" | null>;
  trash(dataSourceId: string): Promise<boolean>;
  restore(dataSourceId: string): Promise<boolean>;
  /**
   * Sources to link: a page of them, or unsearched up to `upTo` (nativeDataSourceManagement);
   * `toBuildOn`, those to build a new view on, People left out (SOURCES_TO_BUILD_ON).
   */
  loadCandidates(query: string, signal: AbortSignal, upTo?: number, toBuildOn?: boolean): Promise<DatabaseContainerSource[]>;
  /** The chosen source's views in its own database, which a new view may take after. */
  loadSourceViews(candidate: DatabaseContainerSource, cursor: string | undefined, signal: AbortSignal): Promise<{ views: GraphView[]; nextCursor?: string }>;
  /** Makes the view take after one of those views: its layout, name and settings. */
  adoptView(viewId: string, saved: GraphView): Promise<boolean>;
  loadPages(query: string, signal: AbortSignal): Promise<Page[]>;
  // Rereads the page after the server changed it on its own.
  reread(): Promise<boolean>;
};

export const DatabaseDataSourcesContext = createContext<DatabaseDataSourcesSurface | null>(null);

/**
 * What a source the database shows goes by: its own name, else, one of its
 * own, by how many of its own name the database (`naming`) — "새 데이터 소스"
 * as one of several —, one another database owns by one, as the sources it
 * lists name them (DatabaseDataSourcesPanel).
 */
export function surfaceDataSourceName(surface: DatabaseDataSourcesSurface | null, source: { id: string; title?: string; titleSpans?: readonly unknown[] }) {
  return dataSourceDisplayTitle(source, surface?.own.some(({ id }) => id === source.id) ? surface.naming : 1);
}

/** The source a view shows, as its database names it: its name and its icon. */
export type NamedViewSource = { name: string; icon?: string; iconType?: string };

/**
 * The source `view` shows, given the one `shown` now, among those the
 * database holds or links; none for a dashboard, which draws from its
 * widgets' sources, naming none of its own, nor for one its reader can't
 * open, which comes with no page: unnamed, it read as a new database.
 */
export function viewSourceNamed(surface: DatabaseDataSourcesSurface | null, view: { type: string; dataSourceId: string }, shown: GraphDataSource): NamedViewSource | null {
  if (view.type === "dashboard") return null;
  const source = view.dataSourceId === shown.id ? shown : surface?.own.find(({ id }) => id === view.dataSourceId)
    ?? surface?.linked.find(({ dataSourceId }) => dataSourceId === view.dataSourceId);
  if (!source || (source !== shown && !source.pageId)) return null;
  return { name: surfaceDataSourceName(surface, { ...source, id: view.dataSourceId }), icon: source.icon, iconType: source.iconType };
}

/**
 * The source a view's tab names over the view (ViewTabTip): the one it shows
 * while its database holds several, its own or linked. One of one source has
 * that name in its title already, and its tabs name their views alone.
 */
export function viewTabSource(surface: DatabaseDataSourcesSurface | null, view: { type: string; dataSourceId: string }, shown: GraphDataSource,
  tabs: readonly { dataSourceId: string }[]): NamedViewSource | null {
  // A linked database's own sources name nothing (naming): it holds those it links. A published page says only its tabs'.
  const held = surface ? surface.naming || surface.linked.length : new Set(tabs.map(({ dataSourceId }) => dataSourceId)).size;
  return held > 1 ? viewSourceNamed(surface, view, shown) : null;
}

/** A source the database links, as a source to link is listed. */
export function surfaceLinkedSource(surface: DatabaseDataSourcesSurface, dataSourceId: string): DatabaseContainerSource | undefined {
  const linked = surface.linked.find((member) => member.dataSourceId === dataSourceId);
  return linked && { id: linked.sourceContainerId ?? "", pageId: linked.pageId ?? "", pageTitle: "", dataSourceId, viewId: "", viewType: "table",
    viewName: "", viewConfig: {}, title: linked.title };
}

/** One of the database's own sources, as a source to turn a view to is listed. */
export function surfaceOwnSource(surface: DatabaseDataSourcesSurface, dataSourceId: string): DatabaseContainerSource | undefined {
  const own = surface.own.find(({ id }) => id === dataSourceId);
  return own && { id: surface.databaseId, pageId: own.pageId ?? "", pageTitle: "", dataSourceId, viewId: "", viewType: "table", viewName: "", viewConfig: {},
    title: own.title, icon: own.icon, iconType: own.iconType, sourceTitles: surface.sourceTitles && [...surface.sourceTitles], databaseTitle: surface.databaseTitle };
}

/**
 * Puts a copy of a view the database takes no other of beside it, as it
 * stands, named `name`: whether it did, where the copy would be one it takes.
 */
export function copyViewBeside(surface: DatabaseDataSourcesSurface | null, view: GraphView, name: string): boolean {
  if (!surface || surface.takesLinked || surface.own.some(({ id }) => id === view.dataSourceId)) return false;
  const source = surfaceLinkedSource(surface, view.dataSourceId);
  if (!source) return false;
  surface.beside?.linked(source, { view: { ...view, name } });
  return true;
}

/** Whether a view of the database shows a source another database owns, which its "데이터베이스" row marks "↗". */
export function viewSourceIsLinked(surface: DatabaseDataSourcesSurface | null, dataSourceId: string) {
  return Boolean(surface?.linked.some((member) => member.dataSourceId === dataSourceId));
}

/**
 * Whether a view's "데이터베이스 ›" turns it to another source, its view settings'
 * row and its tab's menu alike: a view of a source another database owns can
 * always turn, a linked view alone in its block too; a view of the
 * database's own source only beside another view, its only view keeping its
 * source; a locked or read-only database's views keep theirs. For a reader who
 * may not change its sources it turns only where the database holds another.
 */
export function viewSourceSwitchable(surface: DatabaseDataSourcesSurface | null, dataSourceId: string, locked: boolean) {
  return Boolean(surface && !surface.readOnly && !locked && (surface.viewCount > 1 || viewSourceIsLinked(surface, dataSourceId))
    && (surface.sourcesChange || sourcesHeld(surface).some((id) => id !== dataSourceId)));
}

/** The sources a database holds that a view of it may show: its own out of the trash, and those it links while it takes views of them. */
export function sourcesHeld(surface: DatabaseDataSourcesSurface): string[] {
  return [...surface.own.filter(({ sourceInTrash }) => !sourceInTrash).map(({ id }) => id),
    ...(surface.takesLinked ? surface.linked.map(({ dataSourceId }) => dataSourceId) : [])];
}

/**
 * How a source the database doesn't take goes beside it, said before it is
 * chosen: another database's ("linked") or a new one of its own ("own").
 * Null where the database takes it; `room` false where the reader can't put
 * any there, the reason then.
 */
export function sourceGoesBeside(surface: DatabaseDataSourcesSurface | null, kind: "linked" | "own"): { words: string; room: boolean } | null {
  if (!surface || (kind === "linked" ? surface.takesLinked : surface.takesOwn)) return null;
  // What it holds now doesn't say why where it held it before.
  return besideWords(surface.beside, kind, kind === "linked" ? surface.own.length < 2 : surface.linked.length === 0);
}

/** The words of sourceGoesBeside, `before` for a database that held what keeps it so before and holds it no more. */
export function besideWords(beside: SourcesBeside | null | undefined, kind: "linked" | "own", before = false): { words: string; room: boolean } {
  if (!beside?.room) return { words: i18next.t("databaseView:beside.noRoom"), room: false };
  const newPage = beside.place === "newPage";
  const where = kind === "own" ? i18next.t(newPage ? "databaseView:beside.ownOnNewPage" : "databaseView:beside.own")
    : i18next.t(newPage ? "databaseView:beside.linkedOnNewPage" : "databaseView:beside.linked");
  const why = before ? `${i18next.t(kind === "own" ? "databaseView:beside.linkedBefore" : "databaseView:beside.severalBefore")} ` : "";
  return { words: why + where, room: true };
}

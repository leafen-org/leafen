import { api } from "@/api";
import {
  commentBounds,
  type CommentActorProfile,
  type CommentRecord,
} from "@/commentWire.generated";
import { compareGraphOrder, materializeContentGraph, type GraphBlockType } from "@/contentGraph";
import type { GraphReadItem } from "@/contentGraphWire.generated";
import { readDatabaseRowPage } from "@/databaseRowPageApi";
import type { DatabaseRowPageBodyBlock } from "@/databaseRowPageWire.generated";
import type { PageHistoryDatabase } from "@/pageHistoryWire.generated";
import { inlineDatabaseViews } from "@/components/editor/InlineDatabaseBlock";
import { databaseBlockMembers } from "@/lib/nativeDataSourceManagement";
import { lineWithClosedMentions, spansWordsAsRead } from "@/lib/closedMentions";
import { sendContentGraphChange } from "@/lib/contentGraphSend";
import type { PageReactionList } from "@/lib/commentReactions";
import { databaseRowCommentServiceFor } from "@/lib/commentService";
import { pageAnalyticsBounds, type PageAnalyticsRecentViewer } from "@/pageAnalyticsWire.generated";
import type { Session } from "@/types";

/** A post's viewers: how many people viewed it, and the last few, newest first. */
export type FeedPostViewers = { count: number; recent: PageAnalyticsRecentViewer[] };

/** A feed post shows at most this many body blocks before "Open". */
export const FEED_POST_BODY_BLOCKS = 24;
/** A database in a feed post shows at most this many rows; the page shows them all. */
const FEED_POST_DATABASE_ROWS = 8;
/** How many graph pages a post's databases are read from, at most. */
const FEED_POST_GRAPH_READS = 4;

export type FeedPostBody = {
  blocks: DatabaseRowPageBodyBlock[];
  truncated: boolean;
  /** What the reader may do on the post's own page, which may be another thing than on the feed's: write its comments, and change it. */
  canComment: boolean;
  canEdit: boolean;
};

export type FeedPostComments = {
  items: CommentRecord[];
  authors: Record<string, string>;
  nextCursor: string | null;
  /** The post's own reactions, read with its first comments. */
  reactions: PageReactionList;
};

type FeedPostTransport = Pick<typeof api,
  "listDatabaseRowComments" | "getRowPageViews" | "contentGraph">;

function authorNames(profiles: readonly CommentActorProfile[]) {
  return Object.fromEntries(profiles.map((profile) => [profile.userId, profile.displayName]));
}

/**
 * Reads a feed post's body (the row page's first blocks) and its comments.
 * The row page and comment services stay the owners: what is sent from the
 * post goes through `discussion`.
 */
export function createFeedPostService(
  session: Session,
  transport: FeedPostTransport = api,
  readBody: typeof readDatabaseRowPage = readDatabaseRowPage,
) {
  return {
    /** Who reads the feed: their own reactions show in blue. */
    userId: session.user.id,
    /** Their name, by their face beside the comment box. */
    userName: session.user.name || session.user.email,
    /** The rows' own comments and reactions, by row. */
    discussion: databaseRowCommentServiceFor(session, api),

    async readBody(rowId: string, signal: AbortSignal): Promise<FeedPostBody> {
      const snapshot = await readBody(session, rowId, { limit: FEED_POST_BODY_BLOCKS, signal });
      const { accessRole, row } = snapshot, inTrash = Boolean(row.trashedAt || row.sourceInTrash);
      return {
        blocks: snapshot.body, truncated: snapshot.hasMore,
        canComment: !inTrash && accessRole !== "view",
        canEdit: !inTrash && (accessRole === "edit" || accessRole === "full_access"),
      };
    },

    /**
     * The databases in a post's body, by their block, as their tables show
     * them: title, properties and first rows, read from the page's own
     * content (the same the page opens with). One of several sources — its
     * own and those it links, as far as the reader may read them — carries
     * its tabs and each source's table (a post's database of two sources:
     * choosing the second's tab shows its rows and names it by that source).
     */
    async readDatabases(rowId: string, blockIds: readonly string[], signal: AbortSignal): Promise<Map<string, PageHistoryDatabase>> {
      const items: GraphReadItem[] = [];
      let cursor: string | null = null;
      for (let read = 0; read < FEED_POST_GRAPH_READS; read += 1) {
        if (signal.aborted) break;
        const page = await transport.contentGraph(session, rowId, cursor);
        items.push(...page.items);
        if (!page.hasMore || !page.nextCursor) break;
        cursor = page.nextCursor;
      }
      const graph = materializeContentGraph(items);
      const databases = new Map<string, PageHistoryDatabase>();
      const table = (blockId: string, sourceId: string) => {
        const source = graph.dataSources.find((candidate) => candidate.id === sourceId);
        if (!source) return null;
        const rows = graph.rows.filter((row) => row.dataSourceId === sourceId && !row.archivedAt && !row.subitemParentId)
          .sort(compareGraphOrder);
        return {
          blockId, dataSourceId: sourceId, title: source.title, fullPage: false,
          properties: graph.properties.filter((property) => property.dataSourceId === sourceId)
            .map(({ id: propertyId, name, type, config }) => ({ id: propertyId, name, type, config })),
          rows: rows.slice(0, FEED_POST_DATABASE_ROWS).map((row) => ({ id: row.id, values: row.values })),
          hasMoreRows: rows.length > FEED_POST_DATABASE_ROWS,
        } satisfies PageHistoryDatabase;
      };
      for (const id of blockIds) {
        const block = graph.blocks.find((candidate) => candidate.id === id);
        const first = block && table(id, String(block.content.dataSourceId ?? ""));
        if (!block || !first) continue;
        const { own, linked } = databaseBlockMembers(block);
        const sources = [...own.map((sourceId) => table(id, sourceId)),
          ...linked.map((member) => { const read = table(id, member.dataSourceId); return read && { ...read, linked: true }; })]
          .filter((source) => source !== null);
        const views = inlineDatabaseViews(graph, block).views
          .map(({ name, type, dataSourceId }) => ({ name, type, dataSourceId }));
        databases.set(id, { ...first, views, ...(sources.length > 1 ? { sources } : {}) });
      }
      return databases;
    },

    /**
     * Each post's viewers — how many people viewed it and the last few — for
     * the posts whose analytics the member may read; others are left out.
     */
    async readViews(workspaceId: string, rowIds: readonly string[], signal: AbortSignal): Promise<Record<string, FeedPostViewers>> {
      const views: Record<string, FeedPostViewers> = {};
      for (let start = 0; start < rowIds.length; start += pageAnalyticsBounds.batchObservations) {
        const response = await transport.getRowPageViews(
          session, workspaceId, rowIds.slice(start, start + pageAnalyticsBounds.batchObservations), signal,
        );
        for (const row of response.rows) views[row.rowId] = { count: row.uniqueViews, recent: row.recentViewers ?? [] };
      }
      return views;
    },

    async listComments(rowId: string, signal: AbortSignal, cursor?: string): Promise<FeedPostComments> {
      const response = await transport.listDatabaseRowComments(
        session, rowId, { cursor, limit: commentBounds.listPage }, signal,
      );
      return {
        items: response.items,
        authors: authorNames(response.actorProfiles),
        nextCursor: response.hasMore ? response.nextCursor ?? null : null,
        reactions: { pageReactions: response.pageReactions ?? [], pageReactionPlaces: response.pageReactionPlaces },
      };
    },

    /**
     * Opens or shuts a toggle of the post's row page there, as the page's
     * own caret does (content.collapsed): what changed from `known`, its
     * content as last read or written here, the server keeping the rest as
     * it stands (content_graph_block_merge.go). Answers the content written.
     */
    async setToggleCollapsed(rowId: string, block: DatabaseRowPageBodyBlock, known: Record<string, unknown>, collapsed: boolean) {
      const content = { ...known, collapsed };
      await sendContentGraphChange(session, rowId, [{ kind: "upsertBlock", block: {
        id: block.id, parentId: block.parentId, afterId: null, position: block.position,
        type: block.type as GraphBlockType, content, baseContent: known,
      } }]);
      return content;
    },
  };
}

export type FeedPostService = ReturnType<typeof createFeedPostService>;

/** The text of a row page block as its reader reads it (spansWordsAsRead): its rich spans, or its plain text. */
export function feedPostBlockText(block: Pick<DatabaseRowPageBodyBlock, "content">) {
  const content = block.content ?? {};
  return (Array.isArray(content.rich) ? spansWordsAsRead(content.rich) : "")
    || (typeof content.text === "string" ? lineWithClosedMentions(content.text) : "");
}

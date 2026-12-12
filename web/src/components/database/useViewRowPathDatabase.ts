import { useMemo } from "react";
import type { GraphBlock, GraphDataSource, GraphView } from "@/contentGraph";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { databaseBlockMembers, databaseNamingSourceIds } from "@/lib/nativeDataSourceManagement";
import { rowPathDatabaseIn, rowPathDatabaseListed } from "@/lib/rowPathDatabaseHere";
import type { TextSpan } from "@/lib/types";
import type { RowPathDatabase } from "./RowPagePath";

/**
 * The inline database a view's pages name in their path: the database the view
 * is, by its name, while it holds its one source; while it holds several, its
 * own name or its sources' with the page's source under it; and a linked
 * view's, the database it shows the source from, as the workspace's list names
 * it, none while that list doesn't hold it — as the path of a page made from
 * it names it (rowPathDatabaseHere.ts). None for a database open as its own
 * page, or one that can't be opened alone.
 */
export function useViewRowPathDatabase({ block, source, dataSources, views, pageId, displayTitle, ownPage, href }: {
  block: GraphBlock;
  source: GraphDataSource;
  dataSources: readonly GraphDataSource[];
  views: readonly GraphView[];
  /** The page the view is on. */
  pageId: string;
  displayTitle: string;
  ownPage: boolean;
  /** The database opened alone, where it can be. */
  href: string | null | undefined;
}): RowPathDatabase | undefined {
  const listed = useProductPagesSelect((pages) => pages?.inlineDatabases);
  // The database the view is, while it holds its one source: drawn again only as its own name, mark or address change.
  const alone = databaseBlockMembers(block).linked.length === 0 && databaseNamingSourceIds(block).length < 2;
  // Its one source untitled, it goes by its placeholder, drawn whole where the "…" cuts names.
  const unnamed = !source.title?.trim();
  const own = useMemo(() => !alone || ownPage || !href ? undefined : {
    blockId: block.id, title: displayTitle, href, titleSpans: source.titleSpans as TextSpan[] | undefined,
    icon: { icon: source.icon ?? "", iconType: source.iconType ?? "none" }, ...(unnamed ? { unnamed } : {}),
  }, [alone, block.id, displayTitle, href, ownPage, source.icon, source.iconType, source.titleSpans, unnamed]);
  const named = useMemo(() => {
    if (alone || ownPage || !href) return undefined;
    const database = rowPathDatabaseIn({ blocks: [block], dataSources: [...dataSources], views: [...views] }, source.pageId ?? pageId, source.id);
    return database && rowPathDatabaseListed(database, listed);
  }, [alone, block, dataSources, href, listed, ownPage, pageId, source, views]);
  return own ?? named;
}

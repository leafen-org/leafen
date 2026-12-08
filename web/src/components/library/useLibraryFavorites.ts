import { useMemo } from "react";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { favoriteOrderKey, orderFavorites } from "@/components/sidebar/sidebarLayoutModel";

const NO_IDS: readonly string[] = [];

/** The favorites view's rows by ID, and each one's key in the reader's order. */
export type LibraryFavorites = {
  /** The rows the favorites view lists, in the reader's order; none in another view. */
  ids: readonly string[];
  /** Every favorite's key in the order (favoriteOrderKey): a page's ID, a database's "database:" one. */
  keys: readonly string[];
  keyOf(id: string): string;
};

/**
 * The favorites as the library's "즐겨찾기" lists them, as Notion's (seen
 * 2026-12-08 in Chrome): the favorite pages and the databases a page's body
 * holds kept among favorites, each listed by its own ID under the page
 * holding it (libraryRowPage), in the reader's order — the sidebar's
 * (favoriteOrder), so a move here moves it there too. An archived database
 * shows only while "보관된 페이지 포함" is on, as an archived page.
 */
export function useLibraryFavorites({ favoritePageIds, workspaceId, order, shown, withArchived }: {
  favoritePageIds: readonly string[];
  workspaceId: string;
  /** The reader's favorites' order (the sidebar layout's favoriteOrder). */
  order: readonly string[] | undefined;
  /** The favorites view is the one shown. */
  shown: boolean;
  withArchived: boolean;
}): LibraryFavorites {
  const favoriteDatabases = useProductPagesSelect((pages) => pages?.databaseFavorites);
  const listed = useProductPagesSelect((pages) => pages?.inlineDatabases);
  return useMemo(() => {
    const archived = new Set(withArchived ? [] : (listed ?? []).flatMap((database) => (database.archived ? [database.containerId] : [])));
    const databases = new Set((favoriteDatabases ?? []).flatMap((database) => (
      database.favorite && database.workspaceId === workspaceId && !archived.has(database.containerId) ? [database.containerId] : [])));
    const keyOf = (id: string) => (databases.has(id) ? favoriteOrderKey("database", id) : id);
    const all = [...favoritePageIds, ...databases];
    return { ids: shown ? orderFavorites(all, keyOf, order) : NO_IDS, keys: all.map(keyOf), keyOf };
  }, [favoriteDatabases, favoritePageIds, listed, order, shown, withArchived, workspaceId]);
}

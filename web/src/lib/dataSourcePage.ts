import type { GraphDataSource } from "@/contentGraph";
import type { Page } from "@/lib/types";

/**
 * Whether a data source is in the trash as a page's graph reads it: the
 * source itself, its database keeping it there (sourceInTrash), or the page
 * holding it, itself or with a page above it (sourcePageInTrash,
 * content_graph_window.go). A list of databases leaves such a source out, as
 * Notion's do (seen 2026-11-24 twice: an automation's "페이지 편집" list
 * offered neither a source in the trash nor one whose page was there).
 */
export function dataSourceInTrash(source: { sourceInTrash?: boolean; sourcePageInTrash?: boolean }): boolean {
  return source.sourceInTrash === true || source.sourcePageInTrash === true;
}

/**
 * A data source as the database page the views, cells and pickers name: its
 * title and icon, in the trash where it is (dataSourceInTrash). Every such
 * page is made here, so none loses the mark on its way to a list.
 */
export function dataSourcePage(source: GraphDataSource, workspaceId: string, position = 0, more?: Partial<Page>): Page {
  return {
    id: source.id,
    workspaceId,
    parentType: "workspace",
    kind: "database",
    title: source.title,
    icon: source.icon,
    iconType: source.iconType ?? "none",
    inTrash: dataSourceInTrash(source),
    position,
    ...more,
  };
}

// Pages by ID whose databases were named as they were made (nameDatabasePages).
const namedDatabases = new WeakMap<object, readonly Page[]>();

/**
 * Names the database pages a lookup of pages holds as it is made: a view's
 * cells read their rows' pages, which are never databases, over their data
 * sources' pages (useNativePropertyCells), so its databases are those alone,
 * read without going over its rows.
 */
export function nameDatabasePages(pagesById: object, pages: readonly Page[]) {
  namedDatabases.set(pagesById, pages.filter((page) => page.kind === "database"));
}

/**
 * The database pages among pages by ID, kept for them: those named as they
 * were made, else found once among them. A relation's settings offer these;
 * a column's menu of a table of 50,000 rows went over every row's page each
 * time it drew, some 340 of its 310–380 ms on the slower device (CPU ×2).
 */
export function databasePagesIn(pagesById: Readonly<Record<string, Page | undefined>> | undefined): readonly Page[] {
  if (!pagesById) return [];
  let pages = namedDatabases.get(pagesById);
  if (!pages) namedDatabases.set(pagesById, pages = Object.values(pagesById).filter((page): page is Page => page?.kind === "database"));
  return pages;
}

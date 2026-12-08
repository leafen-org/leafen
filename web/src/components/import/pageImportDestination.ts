import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { databaseDrawnAloneOn } from "@/components/editor/inlineDatabaseAlone";
import type { Page } from "@/types";
import type { ImportDestination } from "./ImportDialog";

/**
 * Where a page's own "⋯ › 더 보기 › 가져오기" or "CSV와 병합" imports to.
 * A full database's page, an inline database opened alone and a wiki's root
 * ask first (DatabaseImportQuestion), as Notion's do (seen 2026-12-01 in
 * Chrome, its owner and a guest given edit, two tabs at different times
 * each); any other page takes the files under it, with no question. Their
 * "CSV와 병합", and the question's "여기로 가져오기", merge into their
 * database — a wiki's into its own. An inline database's own menus have no
 * "가져오기", only "CSV와 병합" (useBlockPageMenu), as Notion's.
 *
 * A database drawn alone on the page merges into the source its shown view
 * reads, its other sources offered in the window, as Notion's "여기로
 * 가져오기" of a database of two sources (seen 2026-12-07 in Chrome, two tabs
 * at different times: its "위치 가져오기" named the database and the shown
 * view's source, and listed its sources, that one first).
 */
export function pageImportDestination(page: Page, mode?: "csvMerge", inlineDatabaseOpen = false): ImportDestination {
  const wikiRoot = page.isWiki === true && page.wikiRootId === page.id;
  const drawn = wikiRoot ? null : databaseDrawnAloneOn(page.id);
  // An inline database opened alone goes by its own name (inlineDatabaseShownName), not its page's.
  const title = inlineDatabaseOpen && drawn?.name ? drawn.name : page.title || untitledPageDisplayTitle(page);
  const destination: ImportDestination = { pageId: page.id, title,
    ...(wikiRoot && page.wikiDataSourceId ? { mergeDataSourceId: page.wikiDataSourceId } : {}),
    ...(drawn?.dataSourceId ? { mergeDataSourceId: drawn.dataSourceId, mergeDataSourceIds: drawn.sourceIds, mergeSourceName: drawn.sourceName } : {}) };
  if (mode === "csvMerge") return { ...destination, format: "csv", mergeIntoPage: true };
  return page.kind === "database" || wikiRoot || inlineDatabaseOpen ? { ...destination, askFirst: true } : destination;
}

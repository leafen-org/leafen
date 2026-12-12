import type { Page } from "@/lib/types";
import { inSlices } from "@/lib/afterPress";
import { lookupById } from "@/lib/keptLookup";
import { keepPlaces } from "@/lib/rowsReplaced";
import {
  addRelationTargetIds,
  filterGraphKept,
  filterProperties,
  filterRowPage,
  keepFilterGraphReads,
  type DatabaseFilterGraph,
  type FilterGraphProjection,
} from "./databaseFilterSnapshot";

/**
 * The rows of a database read whole made into their pages, and the pages
 * they name, ahead of what reads them (nativeDatabaseFilterSnapshot,
 * nativeDatabaseHydratedRelationTargetIds), in slices that give the main
 * thread back between them: a row's page opened at its own address reads its
 * database's 100,000 rows as a list of them opens, and making their pages
 * where the list drew held the tab some 1.3 s on a slower device (CPU ×4).
 * Those functions then find them made. False when `wanted` says the read is
 * no longer wanted before the end.
 */
export async function filterGraphInSlices(graph: DatabaseFilterGraph, workspaceId: string, wanted: () => boolean): Promise<boolean> {
  const controller = new AbortController();
  const signal = controller.signal;
  const step = <T>(items: Iterable<T>, each: (item: T, index: number) => void) => inSlices(items, (item, index) => {
    if (!wanted()) controller.abort();
    else each(item, index);
  }, { signal });
  let projection: FilterGraphProjection | undefined;
  if (!filterGraphKept(graph, workspaceId)) {
    const { propertiesByDatabase, titleProperties } = filterProperties(graph.properties);
    const pages = new Array<Page>(graph.rows.length), rowsByDatabase: Record<string, Page[]> = {};
    const places = new Map<string, number>();
    if (!await step(graph.rows, (row, position) => {
      const page = filterRowPage(row, titleProperties.get(row.dataSourceId), workspaceId, position);
      pages[position] = page;
      (rowsByDatabase[row.dataSourceId] ??= []).push(page);
      places.set(page.id, position);
    })) return false;
    // The pages by ID follow the list of them (lib/keptLookup.ts), its places made above.
    keepPlaces(pages, places);
    projection = { pagesById: lookupById(pages), rowsByDatabase, propertiesByDatabase };
  }
  // Each row and the pages its relations name (addRelationTargetIds).
  const relationPropertyIds = new Set(graph.properties.filter(({ type }) => type === "relation").map(({ id }) => id));
  const named = new Set<string>();
  if (!await step(graph.rows, (row) => { named.add(row.id); })) return false;
  if (!await step(graph.rows, (row) => { addRelationTargetIds(row.values, relationPropertyIds, named); })) return false;
  keepFilterGraphReads(graph, workspaceId, { projection, hydrated: named });
  return wanted();
}

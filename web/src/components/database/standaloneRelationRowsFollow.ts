import { LeafenApiError } from "@/apiTransport";
import type { ContentGraph } from "@/contentGraph";
import {
  changesReadWhole,
  collectContentGraphChanges,
  collectExternalGraphChanges,
  withChangedRows,
} from "@/lib/authenticatedContentGraph";
import {
  externalChangesShowOtherSources,
  externalDataSourceIds,
  mergeExternalContentGraph,
  withExternalChanges,
} from "@/lib/externalContentGraph";
import { externalPagesDiffer, pagesMovedOn, readExternalRevisions, type ExternalPage } from "@/lib/externalGraphRevisions";
import { afterOwnWrites } from "@/lib/ownWritesInFlight";
import type { Session } from "@/types";

/**
 * Where a row page's read of its database's page stands: the position of
 * that page's own changes, and of the other pages' it shows rows of (its
 * relations' targets elsewhere), once known.
 */
export type RelationReadMark = { revision: number; external: ExternalPage[] | null };

/**
 * What following a row page's read found: changes to lay over the read as it
 * stands when they are drawn, the page read whole by the server in place of
 * its changes, or that it is read whole again (a source it doesn't hold the
 * rows of came, one went, or the changes can't be asked for as they stand).
 */
export type RelationReadFollow =
  | { kind: "changes"; apply: (graph: ContentGraph) => ContentGraph; mark: RelationReadMark }
  | { kind: "read"; graph: ContentGraph; revision: number }
  | { kind: "whole" }
  | null;

/**
 * Reads what changed since `mark` of the rows a row page's relations offer
 * (useStandaloneRelationRows): its database's page's own changes, and the
 * other pages' it shows rows of, each by the changes alone — as an open page
 * follows them (useContentGraphWrites follow, useExternalGraphRefresh) — so a
 * row renamed on another device shows by its new name in a picker open on a
 * database of 100,000 rows without its rows read again. Its own writes on
 * their way land first: read before, they would read back unchanged.
 */
export async function followRelationRead(
  session: Session,
  pageId: string,
  graph: ContentGraph,
  mark: RelationReadMark,
  current: () => boolean,
): Promise<RelationReadFollow> {
  await afterOwnWrites();
  if (!current()) return null;
  const own = await collectContentGraphChanges(session, pageId, mark.revision, current);
  if (!own || !current()) return null;
  if (own.changes === null) return { kind: "read", graph: own.graph, revision: own.snapshotRevision };
  if (changesReadWhole(graph, own.changes)) return { kind: "whole" };
  const ownChanges = own.changes;
  const steps: ((shown: ContentGraph) => ContentGraph)[] = [(shown) => withChangedRows(shown, ownChanges)];
  let external = mark.external;
  if (externalDataSourceIds(graph, pageId).size > 0) {
    const now = await readExternalRevisions(session, pageId);
    if (!current()) return null;
    if (external && externalPagesDiffer(external, now)) {
      const moved = pagesMovedOn(external, now);
      if (!moved) return { kind: "whole" };
      let read: Awaited<ReturnType<typeof collectExternalGraphChanges>>;
      try {
        read = await collectExternalGraphChanges(session, pageId, moved, current);
      } catch (error) {
        // Refused as asked, it is read whole, not asked the same again at each word.
        if (error instanceof LeafenApiError && error.status === 400) return { kind: "whole" };
        throw error;
      }
      if (!read || !current()) return null;
      if (read.changes === null) {
        const fresh = read.graph;
        steps.push((shown) => mergeExternalContentGraph(shown, fresh, pageId));
      } else if (externalChangesShowOtherSources(graph, read.changes, pageId)) {
        return { kind: "whole" };
      } else {
        const changes = read.changes;
        steps.push((shown) => withExternalChanges(shown, changes, pageId));
      }
    }
    external = now;
  }
  return {
    kind: "changes",
    apply: (shown) => steps.reduce((next, step) => step(next), shown),
    mark: { revision: own.snapshotRevision, external },
  };
}

/** Where the other pages a read shows rows of stand, when it shows any: what its next follow weighs them against. */
export async function externalMarkOf(session: Session, pageId: string, graph: ContentGraph): Promise<ExternalPage[] | null> {
  return externalDataSourceIds(graph, pageId).size > 0 ? readExternalRevisions(session, pageId) : null;
}

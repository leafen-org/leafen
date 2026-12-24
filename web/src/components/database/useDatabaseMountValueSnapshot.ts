import { useMemo } from "react";
import { nativeBoardQueryBounds } from "./boardViewModel";
import {
  databaseFilterGraphIdentity,
  type DatabaseFilterGraph,
  nativeDatabaseFilterSnapshot,
} from "./databaseFilterSnapshot";
import type { PropertyValueReadContext } from "./PropValue";
import { hydratedTargetsOf } from "./relatedPagesAloneGraph";

const boardSchemaReadOwner = Object.freeze({ request: () => false, retire: () => {} });

/**
 * A database block's property values as its filters, charts and the row page
 * opened from it read them: the snapshot of the block's rows and the pages
 * they relate to, and the read context a row's values are shown in, with the
 * relation targets the block has read.
 */
export function useDatabaseMountValueSnapshot(
  filterGraph: DatabaseFilterGraph,
  userId: string | undefined,
  workspaceId: string,
  contextIdentity: string,
) {
  const propertyValueSnapshotIdentity = useMemo(
    () => databaseFilterGraphIdentity({ properties: filterGraph.properties, rows: filterGraph.rows }),
    [filterGraph.properties, filterGraph.rows],
  );
  const propertyValueSnapshot = useMemo(() => nativeDatabaseFilterSnapshot({
    currentUserId: userId ?? "",
    graph: filterGraph,
    snapshotIdentity: propertyValueSnapshotIdentity,
    workspaceId,
  }), [filterGraph, propertyValueSnapshotIdentity, userId, workspaceId]);
  const hydratedRelationTargetIds = useMemo(() => hydratedTargetsOf(filterGraph), [filterGraph]);
  const rowPreviewPropertyValueContext = useMemo<PropertyValueReadContext>(() => ({
    bounds: nativeBoardQueryBounds.formula,
    contextIdentity,
    hydratedRelationTargetIds,
    pagesById: propertyValueSnapshot.pagesById as PropertyValueReadContext["pagesById"],
    propsByDatabaseId: propertyValueSnapshot.propertiesByDatabase as PropertyValueReadContext["propsByDatabaseId"],
    schemaReadOwner: boardSchemaReadOwner,
    snapshotIdentity: propertyValueSnapshot.snapshotIdentity,
    userId,
  }), [contextIdentity, hydratedRelationTargetIds, propertyValueSnapshot, userId]);
  return { propertyValueSnapshot, rowPreviewPropertyValueContext };
}

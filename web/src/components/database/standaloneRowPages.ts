import { useMemo } from "react";
import type { GraphProperty } from "@/contentGraph";
import type { DatabaseRowPageSnapshot } from "@/databaseRowPageWire.generated";
import type { PropertyValueSchemaReadOwner } from "@/lib/propertyValueReadModel";
import type { DbProperty, Page } from "@/lib/types";
import { withClosedDatabases } from "@/lib/closedDatabase";
import { lookupOver } from "@/lib/keptLookup";
import { addRelationTargetIds } from "./databaseFilterSnapshot";
import { galleryPresentationProperty } from "./galleryViewModel";
import { formulaRelatedSources } from "./formulaRelatedSources";
import { idsWith } from "./presentedPages";

/**
 * The pages a row page opened at its own address reads its values with, as a
 * view of its database holds them: the rows its relations name, each a page
 * of the database the read names it in with the values its reader may read
 * there, so what lists a database's pages finds them there as from its view
 * and a rollup or a formula reads through them for a reader the related
 * databases don't open to; those its database's page was read for
 * since (`read`); and the page itself as it is now. A template's page is not
 * one of its database's pages. Each laid over the one before, read through
 * and not copied (lookupOver): copied, a database's 100,000 pages held the tab
 * some 0.2 s (CPU ×4) as its list opened and again at each change of the row.
 */
export function standaloneRowPages(snapshot: DatabaseRowPageSnapshot, row: Page | null, read: Readonly<Record<string, Page>>): Readonly<Record<string, Page>> {
  const pages: Record<string, Page> = {};
  for (const page of snapshot.relatedPages ?? []) {
    pages[page.id] = {
      id: page.id, workspaceId: snapshot.workspaceId, kind: "page", parentType: "database", parentId: page.dataSourceId || undefined,
      title: page.title, icon: page.icon, iconType: (page.iconType || "none") as Page["iconType"], untitledName: page.untitledName, hasContent: page.hasContent,
      inTrash: false, position: 0,
      properties: Object.fromEntries(Object.entries(page.values ?? {}).map(([propertyId, cell]) => [propertyId, cell.value])),
    };
  }
  const below = lookupOver(pages, read);
  // Called, untitled, after its database's default template, as a relation naming it calls it.
  return row && !snapshot.template ? lookupOver(below, { [row.id]: { ...row, untitledName: row.untitledName ?? snapshot.untitledName } }) : below;
}

/**
 * The properties a row page opened at its own address reads its values with,
 * by database: those of the databases its relations lead to, as its read
 * names them for its reader, under those its database's page was read for
 * since (`read`) — a reader whose share is the row page alone has only the
 * former, and without them a formula reading through a relation waited for
 * them and showed nothing, as a rollup summing their values did — and over
 * both those closed to a reader of the row's own database, as its table
 * reads them (lib/closedDatabase.ts).
 */
export function standaloneRelatedProperties(snapshot: DatabaseRowPageSnapshot,
  read: Readonly<Record<string, DbProperty[]>>): Record<string, DbProperty[]> {
  const named = Object.fromEntries(Object.entries(snapshot.relatedProperties ?? {}).map(([dataSourceId, properties]) => [dataSourceId,
    properties.map((property, index) => galleryPresentationProperty({ id: property.id, dataSourceId, type: property.type as GraphProperty["type"],
      name: property.name, position: property.position ?? "", config: property.config ?? {} }, index))]));
  return withClosedDatabases({ ...named, ...read }, snapshot.closedDataSources);
}

/**
 * The pages whose reads have come for a row page's values: those its own
 * relations name and those its database's read names (`read`), the latter
 * itself where it holds the former (idsWith) — not copied at each change.
 */
export function standaloneHydratedIds(snapshot: DatabaseRowPageSnapshot, properties: readonly GraphProperty[], read: ReadonlySet<string>): ReadonlySet<string> {
  const relations = new Set(properties.filter(({ type }) => type === "relation").map(({ id }) => id));
  return idsWith(addRelationTargetIds(snapshot.row.values, relations, new Set()), read);
}

/**
 * What a value drawn as it is (PropValue: a locked page's, one its reader only views, the
 * layout builder's preview) asks of a row page read away from its database, as a rollup's
 * cell asks it where it is edited (PropertyComputedCells): a rollup's databases with
 * their rows and values, and a formula's whose pages it reads; a relation's names come
 * with the row's read. Without it a locked page's rollup read empty where an open one's
 * read its sum.
 */
export function useStandaloneSchemaReadOwner(properties: readonly GraphProperty[],
  related: { load: () => void }): PropertyValueSchemaReadOwner {
  const { load } = related;
  return useMemo(() => {
    const rolledUp = new Set(properties.flatMap((rollup) => {
      const relation = rollup.type === "rollup" ? properties.find(({ id }) => id === rollup.config.rollupRelationPropertyId) : undefined;
      const target = relation?.config.relationDatabaseId ?? relation?.dataSourceId;
      return typeof target === "string" && target ? [target] : [];
    }));
    // And those whose pages a formula reads, as a rollup's (formulaRelatedSources.ts).
    const own = properties.map(galleryPresentationProperty);
    for (const formula of own) if (formula.type === "formula") for (const id of formulaRelatedSources(formula, own)) rolledUp.add(id);
    return Object.freeze({
      request: (databaseIds: readonly (string | undefined)[]) => {
        if (databaseIds.some((id) => id && rolledUp.has(id))) load();
        return false;
      },
      retire: () => {},
    });
  }, [load, properties]);
}

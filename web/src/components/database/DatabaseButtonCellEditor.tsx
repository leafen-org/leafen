import { useMemo, useRef } from "react";
import type { GraphProperty, GraphValueType } from "@/contentGraphWire.generated";
import type { DbProperty, Page } from "@/lib/types";
import { DatabaseButtonAutomationDialog } from "./DatabaseButtonAutomationDialog";

function graphProperty(property: DbProperty): GraphProperty {
  return { id: property.id, dataSourceId: property.databaseId, type: property.type as GraphValueType, name: property.name,
    position: "", config: (property.config ?? {}) as Record<string, unknown> };
}

/**
 * A button cell's own way to its automation: pressed while one of its actions
 * lacks what it needs, the button runs nothing and opens the window its
 * column's "자동화 편집" opens, where that action shows red; what changes
 * there saves onto the property as it does from the column.
 */
export function DatabaseButtonCellEditor({ property, properties, pagesById, readOnly, onSave, onClose }: {
  property: DbProperty;
  properties: DbProperty[];
  pagesById: Record<string, Page>;
  readOnly: boolean;
  onSave(config: DbProperty["config"]): void;
  onClose(): void;
}) {
  const latest = useRef(property);
  latest.current = property;
  // Its own database among the pages read with the table, for the steps that add or edit its pages.
  const pages = useMemo(() => {
    const own = pagesById[property.databaseId];
    return own?.kind === "database" ? [own] : [];
  }, [pagesById, property.databaseId]);
  return <DatabaseButtonAutomationDialog property={graphProperty(property)} current={() => graphProperty(latest.current)}
    properties={properties} pages={pages} readOnly={readOnly} onSave={(next) => onSave(next.config as DbProperty["config"])} onClose={onClose} />;
}

import { useEffect, useMemo, useRef } from "react";
import type { GraphDataSource, GraphProperty, GraphView } from "@/contentGraph";
import type { DbProperty, Page, PropertyConfig } from "@/lib/types";
import { DatabaseButtonActionsEditor } from "./DatabaseButtonActionsEditor";
import { relationTargetConfig, relationTwoWayConfig } from "@/lib/relationPairConfig";
import { nativeBoardQueryBounds } from "./boardViewModel";
import { DatabasePropertyEditScreen } from "./DatabasePropertyEditScreen";
import { DatabasePropertyPhoneEditScreen } from "./DatabasePropertyPhoneEditScreen";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { PropertyTypeConfig } from "./PropertyTypeConfig";
import type { TableRelationCreation } from "./TablePropertyMenu";
import { propertiesAfterDuplicate } from "./rowPropertiesModel";
import { tableConfigAfterDuplicate } from "./tablePropertyMenuModel";
import { confirmPropertyDeletion } from "./confirmPropertyDeletion";
import { inlineDatabasePlaceholderTitle } from "../editor/databaseTitles";
import { plainTitleOf } from "@/lib/closedMentions";
import { dataSourcePage, databasePagesIn } from "@/lib/dataSourcePage";
import { propertyValuesClosed } from "@/lib/propertyAccess";

/** What changing a database's properties needs, where they can be changed. */
export type DatabasePropertyEditing = {
  contextIdentity: string;
  dataSource: GraphDataSource;
  dataSources: readonly GraphDataSource[];
  properties: readonly GraphProperty[];
  snapshotIdentity: string;
  /** The view it is edited from; a database page opened by its address has none. */
  view?: GraphView;
  writable: boolean;
  /** The row pages a formula's editor previews its result for. */
  pagesById?: Record<string, Page>;
  /** The properties of the databases its relations reach, which a rollup's settings list as its target. */
  propertiesByDataSourceId?: Readonly<Record<string, readonly DbProperty[]>>;
  /** Reads the databases its relations reach as a property's menu opens: a row page away from its database holds none till then. */
  readRelated?(): void;
  /** Saves them; what it answers settles as they're saved, for one that waits (the layout builder's apply). */
  onCommitProperties(properties: readonly GraphProperty[]): void | Promise<void>;
  onUpdateView?(view: GraphView): void;
  /** Moves a property to the deleted properties. */
  onDeleteProperty?(propertyId: string): void;
  /** Makes a new relation, to a database the page shows or one found by name. */
  relationCreation?: TableRelationCreation;
};

function dbProperty(property: GraphProperty, index: number): DbProperty {
  return {
    id: property.id,
    databaseId: property.dataSourceId,
    name: property.name,
    type: property.type,
    position: index,
    config: property.config as PropertyConfig,
    sprintManaged: property.sprintManaged,
    // Where its API lists it, which its formulas' editor lists it by (inPublicOrder).
    ...(property.publicOrder !== undefined ? { publicOrder: property.publicOrder } : {}),
    ...propertyValuesClosed(property),
  };
}

function graphProperty(property: DbProperty, current: GraphProperty): GraphProperty {
  return {
    ...current,
    name: property.name,
    type: property.type,
    config: property.config as Record<string, unknown> ?? {},
  };
}

/**
 * One property's settings: the view settings' property list and a database
 * page's property menu open it.
 */
export function DatabasePropertyEditPanel({ property, editing, focusName = false, layoutCard = false, layoutBuilder = false, rowPage = false, rollupForm = false, onClose, onDuplicated }: {
  property: GraphProperty;
  editing: DatabasePropertyEditing;
  /** A rollup's small form alone, as its value opens it ("관계형", "속성", "계산"). */
  rollupForm?: boolean;
  /**
   * A page layout builder's property: no copying or deleting — its card's moves follow in their place, or its menu
   * holds them.
   */
  layoutCard?: boolean;
  /**
   * In the page layout builder, a card's settings or a listed property's: no note under a number's display that every
   * view follows, where a view's column and a page's property menu keep it.
   */
  layoutBuilder?: boolean;
  /** From a database page's property menu, which shows no view's column settings. */
  rowPage?: boolean;
  /** Puts the caret in the name, as the page's "이름 바꾸기" does, or "select" all of a new one's. */
  focusName?: boolean | "select";
  onClose(): void;
  /**
   * After "속성 복제": the view settings it is docked in close, the copy
   * beside its property in the table.
   */
  onDuplicated?(): void;
}) {
  const {
    contextIdentity, dataSource, dataSources, properties, snapshotIdentity, view, writable, pagesById,
    propertiesByDataSourceId, onCommitProperties, onUpdateView, onDeleteProperty,
  } = editing;
  const dbProperties = useMemo(() => properties.map(dbProperty), [properties]);
  const readRelated = editing.readRelated;
  useEffect(() => readRelated?.(), [readRelated]);
  // On a phone they are a sheet of white groups (DatabasePropertyPhoneEditScreen).
  const phone = useSidebarLayout(true).phone;
  // A relation's settings name the database it reaches, on this page or another.
  const pages = useMemo(() => [
    ...dataSources.map((source) => dataSourcePage(source, "", 0, { parentId: null })),
    ...databasePagesIn(pagesById).filter((page) => !dataSources.some(({ id }) => id === page.id)),
  ], [dataSources, pagesById]);

  function updateDbProperty(propertyId: string, patch: Partial<DbProperty>) {
    const currentIndex = properties.findIndex((candidate) => candidate.id === propertyId);
    const current = properties[currentIndex];
    if (!current) return;
    const projected = { ...dbProperty(current, currentIndex), ...patch } as DbProperty;
    onCommitProperties(properties.map((candidate) => candidate.id === propertyId
      ? graphProperty(projected, current)
      : candidate));
  }

  const projected = dbProperty(property, properties.indexOf(property));
  // A button's actions, kept as the document the server runs, edit here as
  // from its column's menu, saved onto the property as it is by then; on a
  // phone in its "자동화 편집" step, "새 작업" as the window's while it has none.
  const live = useRef(properties);
  live.current = properties;
  const typeSettings = property.type === "button" ? (
    <DatabaseButtonActionsEditor key={property.id} property={property} properties={dbProperties} pages={[dataSourcePage(dataSource, "", 0, { parentId: null })]}
      current={() => live.current.find(({ id }) => id === property.id)} newWhenEmpty={phone}
      onSave={(next) => onCommitProperties([next])} />
  ) : (
    <PropertyTypeConfig
      prop={projected}
      snapshot={{
        databases: pages,
        formulaBounds: nativeBoardQueryBounds.formula,
        // Wherever it opens, a rollup reads its related database's properties as the column's menu does.
        propertiesByDatabase: { ...(propertiesByDataSourceId ?? {}), [dataSource.id]: dbProperties },
        snapshotIdentity,
        pagesById,
      }}
      context={{
        contextIdentity,
        ops: {
          loadDatabase: () => {},
          setRelationDatabase: (_context, propertyId, targetDatabaseId) => updateDbProperty(propertyId, {
            config: relationTargetConfig(projected.config ?? {}, dataSource.id, targetDatabaseId),
          }),
          setRelationTwoWay: (_context, propertyId, enabled, reciprocalName) => updateDbProperty(propertyId, {
            config: relationTwoWayConfig(projected.config ?? {}, dataSource.id, enabled, reciprocalName),
          }),
          updateProperty: (_context, propertyId, patch) => updateDbProperty(propertyId, patch),
        },
      }}
      onClose={onClose}
      cellForm={rollupForm}
      viewsNote={!layoutBuilder}
    />
  );
  if (rollupForm) return typeSettings;
  const Screen = phone ? DatabasePropertyPhoneEditScreen : DatabasePropertyEditScreen;
  return (
    <Screen property={property} properties={properties} view={layoutCard || rowPage ? undefined : view} dataSourceId={dataSource.id}
      writable={writable} manageAccess={Boolean(dataSource.manageAccess)} typeSettings={typeSettings} focusName={focusName} popover={rowPage} relationCreation={editing.relationCreation}
      onUpdate={(next) => onCommitProperties([next])}
      onUpdateView={onUpdateView}
      onDuplicate={writable && !layoutCard ? (duplicate) => {
        // The copy comes right after its property, as the column menu places it, the view's
        // columns or, from a page, the page's lines giving a database without one its page order.
        const config = view ? tableConfigAfterDuplicate(view.config, [...properties, duplicate], property.id, duplicate.id) : null;
        onCommitProperties(propertiesAfterDuplicate(properties, property.id, duplicate, rowPage ? undefined : config?.propertyOrder));
        if (view && config && onUpdateView) onUpdateView({ ...view, config });
        onDuplicated?.();
      } : undefined}
      // Asked first, as the column's menu asks.
      onDelete={writable && onDeleteProperty && !layoutCard ? (propertyId) => {
        void confirmPropertyDeletion({
          property: { id: property.id, type: property.type, dataSourceId: dataSource.id, config: property.config },
          database: plainTitleOf(dataSource) || inlineDatabasePlaceholderTitle(),
          relatedDatabase: (id) => dataSources.find((source) => source.id === id)?.title ?? pagesById?.[id]?.title, properties,
        }).then((confirmed) => { if (!confirmed) return; onDeleteProperty(propertyId); onClose(); });
      } : undefined} />
  );
}

"use client";

import { useMemo, useRef } from "react";
import { useCommittedOperationScope } from "../product/useCommittedOperationScope";
import type { GraphDataSource, GraphProperty, GraphRow } from "@/contentGraph";
import type { NativeTableProductAdapter } from "@/lib/nativeTableProductAdapter";
import { uploadDatabaseRowFile } from "@/lib/databaseRowFileUpload";
import { FILE_DROP_BOUNDS } from "../editor/fileDrop";
import { buttonExecutionCanRestart, databaseButtonResultFromWire } from "@/lib/buttonExecution";
import { newId } from "@/lib/ids";
import { dataSourcePage, nameDatabasePages } from "@/lib/dataSourcePage";
import { useOptionalProductToast } from "@/lib/productToast";
import type { TitleValue } from "@/lib/titleMerge";
import type { DbProperty, Page, TextSpan } from "@/lib/types";
import { nativeBoardQueryBounds } from "./boardViewModel";
import { lookupById, lookupList, lookupOver } from "@/lib/keptLookup";
import {
  databaseFilterGraphIdentity,
  nativeDatabaseFilterSnapshot,
  type DatabaseFilterGraph,
} from "./databaseFilterSnapshot";
import { propertiesOwnCopy } from "@/lib/closedDatabase";
import { closedDatabasesOf, hydratedTargetsOf } from "./relatedPagesAloneGraph";
import { graphFilePropertyValue, normalizeFileAttachments } from "./files";
import type { PropertyValueReadContext } from "./PropValue";
import type { PropertyCellEnvironment } from "./propertyCellTypes";
import { valueAsRead } from "./valueAsRead";
import { rowValuesReadOnly } from "./rowValuesLocked";
import { rowPlace } from "@/lib/rowPlaceKept";
import { sayValueNotSaved } from "./valueNotSaved";
import { makeRowFrom, relatedRowStart } from "./useDefaultTemplateRows";
import { useProductPages } from "@/components/product/productPagesContext";
import { selectOptionsAdded } from "@/lib/selectOptionsAdded";
import type { DatabaseRowPageNewOption, DatabaseRowPageValue } from "@/databaseRowPageWire.generated";
import { keepMadeRowValue } from "@/lib/rowValuesTyped";
import { peopleOwnValue } from "./peopleSourceCells";

const propertyCellSchemaReadOwner = Object.freeze({ request: () => false, retire: () => {} });
const NO_ORGANIZATION_PROFILES: PropertyCellEnvironment["snapshot"]["organizationProfiles"] = [];

type CellPages = { dataSources: readonly GraphDataSource[]; workspaceId: string; value: Record<string, Page> };
const cellPages = new WeakMap<object, CellPages>();

/**
 * The rows' pages and the data sources' over them as one lookup, made once
 * for the rows' pages whichever cells ask (a view's and its table's), and
 * reading through the rows' pages when they follow their list
 * (lib/keptLookup.ts): a page of 100,000 rows listed, filtered and paired
 * them anew, some 115 ms each time its graph was read, and twice for each
 * edit that arrived.
 */
function cellPagesById(pages: Readonly<Record<string, Page | undefined>>, dataSources: readonly GraphDataSource[], workspaceId: string) {
  const kept = cellPages.get(pages);
  if (kept?.dataSources === dataSources && kept.workspaceId === workspaceId) return kept.value;
  const sources = sourcePagesById(dataSources, workspaceId);
  const byId = lookupOver(pages, sources) as Record<string, Page>;
  // Its databases are its data sources' (a relation's settings offer them, dataSourcePage.ts).
  nameDatabasePages(byId, lookupList<Page>(sources) ?? Object.values(sources));
  cellPages.set(pages, { dataSources, workspaceId, value: byId });
  return byId;
}

// The data sources' pages, kept for the data sources as read: made again
// with the rows' pages, a relation's and a rollup's cells read their
// databases as changed and each was drawn again for a row made, copied or
// sent to the trash.
const sourcePages = new WeakMap<readonly GraphDataSource[], { workspaceId: string; value: Readonly<Record<string, Page>> }>();

function sourcePagesById(dataSources: readonly GraphDataSource[], workspaceId: string) {
  const kept = sourcePages.get(dataSources);
  if (kept?.workspaceId === workspaceId) return kept.value;
  const value = lookupById(dataSources.map((source, position) => dataSourcePage(source, workspaceId, position)));
  sourcePages.set(dataSources, { workspaceId, value });
  return value;
}

/**
 * What a database view needs to show and edit property cells in place, as a
 * table does: the read context for values and relations and, with a writer,
 * the cell editors' operations, which save through the table writer.
 */
export function useNativePropertyCells({
  adapter,
  contextIdentity,
  currentUserId,
  dataSource,
  dataSources,
  filterGraph,
  pageId,
  properties,
  readOnly = false,
  requestGeneration,
  rows,
  workspaceId,
  addOptionsOnly: optionsOnly = false,
}: {
  adapter?: NativeTableProductAdapter;
  /**
   * The cells only show their values (a locked page's table): they keep their
   * ways, so locking draws no other cells, and write nothing (cellReadOnly.ts).
   */
  readOnly?: boolean;
  /**
   * The rows taking edits are those shared with their reader to edit on their own (editableForMe), the database theirs
   * to read only, as a `readOnly` view's are: a select's options are theirs to add to, each going with the value that
   * picks it, and no more.
   */
  addOptionsOnly?: boolean;
  contextIdentity: string;
  currentUserId?: string;
  dataSource: GraphDataSource;
  dataSources: readonly GraphDataSource[];
  filterGraph: DatabaseFilterGraph;
  pageId: string;
  properties: readonly GraphProperty[];
  requestGeneration: number;
  rows: readonly GraphRow[];
  workspaceId: string;
}) {
  const filterSnapshotIdentity = useMemo(
    () => databaseFilterGraphIdentity({ properties: filterGraph.properties, rows: filterGraph.rows }),
    [filterGraph.properties, filterGraph.rows],
  );
  const filterSnapshot = useMemo(() => nativeDatabaseFilterSnapshot({
    currentUserId: currentUserId ?? "",
    graph: filterGraph,
    snapshotIdentity: filterSnapshotIdentity,
    workspaceId,
  }), [currentUserId, filterGraph, filterSnapshotIdentity, workspaceId]);
  const pagesById = useMemo(() => cellPagesById(filterSnapshot.pagesById, dataSources, workspaceId),
    [dataSources, filterSnapshot.pagesById, workspaceId]);
  const propertiesByDataSourceId = useMemo<Record<string, DbProperty[]>>(() => Object.fromEntries(
    Object.entries(filterSnapshot.propertiesByDatabase).flatMap(([dataSourceId, values]) => (
      values ? [[dataSourceId, propertiesOwnCopy(values)]] : []
    )),
  ), [filterSnapshot.propertiesByDatabase]);
  const hydratedRelationTargetIds = useMemo(() => hydratedTargetsOf(filterGraph), [filterGraph]);
  const relationPagesByDataSourceId = useMemo(() => closedDatabasesOf(filterGraph.alone), [filterGraph.alone]);
  const loadedDataSourceIds = useMemo(
    () => new Set(dataSources.map(({ id }) => id)),
    [dataSources],
  );
  const propertyValueContext = useMemo<PropertyValueReadContext>(() => ({
    bounds: nativeBoardQueryBounds.formula,
    contextIdentity,
    hydratedRelationTargetIds,
    pagesById,
    propsByDatabaseId: propertiesByDataSourceId,
    schemaReadOwner: propertyCellSchemaReadOwner,
    snapshotIdentity: filterSnapshotIdentity,
    userId: currentUserId,
  }), [contextIdentity, currentUserId, filterSnapshotIdentity, hydratedRelationTargetIds, pagesById, propertiesByDataSourceId]);
  const session = useProductPages()?.session;
  const latest = useRef({ adapter, contextIdentity, properties, readOnly, requestGeneration, rows, graphRows: filterGraph.rows, graphProperties: filterGraph.properties, session });
  latest.current = { adapter, contextIdentity, properties, readOnly, requestGeneration, rows, graphRows: filterGraph.rows, graphProperties: filterGraph.properties, session };
  const addOptionsOnly = useMemo(() => optionsOnly || readOnly && rows.some((row) => row.editableForMe), [optionsOnly, readOnly, rows]);
  // The options a cell just added there, going with the value that picks them.
  const newOptions = useRef(new Map<string, DatabaseRowPageNewOption[]>());
  const valueWrites = useRef(new Map<string, symbol>());
  const buttonRuns = useRef(new Map<string, string>());
  // Rows a relation cell just made, named next by what was typed.
  const relatedRows = useRef(new Map<string, GraphRow>());
  // A cell's message (a button that couldn't run) shows as the page's toasts do.
  const toast = useOptionalProductToast();
  const notify = toast?.notify;
  const valueScope = useCommittedOperationScope([contextIdentity, Boolean(adapter)]);
  const cellWays = useMemo<Pick<PropertyCellEnvironment, "context" | "operations"> | undefined>(() => {
    if (!adapter) return undefined;
    const currentGeneration = () => latest.current.requestGeneration;
    /*
     * What is written in a cell is its row's, whether the view still shows
     * the row or not: a number's first digit, a first tag or a first day may
     * take the row out of a filter or to another group, and someone else's
     * edit may as it is typed, while the cell goes on taking what follows
     * (useHeldCellEditor). So a row is found among its database's rows, not
     * the view's, and a value goes however often the rows were read or drawn
     * since its cell was (the row's others are never sent with it). Only a
     * row or a property gone, a property of another type or a table that
     * turned read-only keeps it from being saved, and that is said, what was
     * typed offered to copy: nothing written here is let go unsaid. Whether
     * the person may change the row is the server's to say.
     */
    const rowNow = (rowId: string) => {
      const { graphRows, rows: shown } = latest.current;
      return graphRows[rowPlace(graphRows, rowId)] ?? shown.find((candidate) => candidate.id === rowId);
    };
    // A value typed in (`typed`) is saved once the typing ends (lib/typedWrites.ts), and so is a number, shown a digit at a time all the same:
    // one change a database's automations hear once, not one for each digit.
    const commitValue = (rowId: string, writtenIn: Pick<DbProperty, "id" | "type">, value: unknown, spans?: TextSpan[], typed = false, typedOn?: TitleValue | null) => {
      const current = latest.current, propertyId = writtenIn.id;
      const row = rowNow(rowId);
      const property = current.properties.find((candidate) => candidate.id === propertyId);
      if (!row || property?.type !== writtenIn.type || rowValuesReadOnly(current.readOnly, row, property.type)) return sayValueNotSaved(value, writtenIn.type);
      const canonicalValue = property.type === "files" ? graphFilePropertyValue(value) : value;
      // A page verified without owners is its verifier's, as the server keeps
      // it (a verified page has an owner); the Verification property
      // names its Owner, whose owners read as the page's creator while it
      // defaults to the creator and names no one (valueAsRead).
      const ownerId = property.type === "verification" ? String((property.config as { ownerPropertyId?: unknown } | undefined)?.ownerPropertyId ?? "") : "";
      const ownerProperty = ownerId ? current.properties.find((candidate) => candidate.id === ownerId) : undefined;
      const owners = ownerProperty ? valueAsRead(row, ownerProperty, row.values[ownerId]?.value) : undefined;
      const ownerFill = ownerProperty && currentUserId && (canonicalValue as { state?: unknown } | null)?.state === "verified"
        && (!Array.isArray(owners) || owners.length === 0)
        ? { [ownerId]: { type: "person" as const, value: [currentUserId] } } : {};
      const options = newOptions.current.get(propertyId);
      newOptions.current.delete(propertyId);
      const key = `${rowId}:${propertyId}`, intent = Symbol(key);
      valueWrites.current.set(key, intent);
      // The value alone, the row's others as someone else may have changed them
      // since. That it was saved is said for the cell's latest, while its view shows.
      return adapter.commitRows([{
        ...row,
        values: { [property.id]: { type: property.type, value: canonicalValue, ...(spans?.length ? { spans } : {}) }, ...ownerFill },
      }], () => !valueScope.signal.aborted && valueWrites.current.get(key) === intent, typed || property.type === "number", typedOn,
        options && { [propertyId]: options })
        .finally(() => { if (valueWrites.current.get(key) === intent) valueWrites.current.delete(key); });
    };
    return {
      context: {
        workspaceId,
        pageId,
        dataSourceId: dataSource.id,
        sessionIdentity: contextIdentity,
        generation: requestGeneration,
        currentGeneration,
      },
      operations: {
        addOptionsOnly, relationShownFixed: addOptionsOnly,
        setValue: (rowId, property, value) => commitValue(rowId, property, value),
        setTextValue: (rowId, property, value, _context, spans, typedOn) => commitValue(rowId, property, value, spans, true, typedOn),
        // Among People's own values its About goes another way, unkept (peopleSourceCells.ts).
        keepMadeValue: (rowId, { id: propertyId, type }, value, _context, spans, typedOn) => {
          const current = latest.current, row = rowNow(rowId);
          if (!row || rowValuesReadOnly(current.readOnly, row, type) || peopleOwnValue({ dataSources: [dataSource], properties: [...current.properties] }, row, propertyId)) return;
          keepMadeRowValue({ rowId, propertyId, value: { type, value, ...(spans?.length ? { spans } : {}) } as DatabaseRowPageValue,
            hostPageId: dataSource.pageId || pageId, before: row.values[propertyId], typedOn });
        },
        // A property's settings are worked out from those its cell shows: from others read since, they are not written over them.
        updateProperty: (propertyId, patch, context) => {
          const current = latest.current;
          const property = current.properties.find((candidate) => candidate.id === propertyId);
          if (addOptionsOnly) {
            const added = selectOptionsAdded(property?.config, patch.config);
            if (added.length) newOptions.current.set(propertyId, added);
            return;
          }
          if (!property || current.readOnly || current.requestGeneration !== context.generation) return sayValueNotSaved();
          return adapter.commitProperties([{
            ...property,
            name: patch.name ?? property.name,
            type: patch.type ?? property.type,
            config: patch.config ? { ...patch.config } : property.config,
          }], () => latest.current.requestGeneration === context.generation);
        },
        // A person cell picks from the organization's people.
        searchPlaces: adapter.searchPlaces ? (query,signal) => adapter.searchPlaces!(query,signal) : undefined,
        searchPeople: adapter.searchPeople
          ? (input, options) => adapter.searchPeople!(input, options)
          : async (input) => ({ organization: undefined, query: input.query, limit: input.limit, people: [] }),
        // A files cell uploads through the shared workspace file owner; the
        // cell then saves the uploaded file as a managed files value.
        uploadFile: async (file, row, property, onProgress, options) => {
          const uploaded = await uploadDatabaseRowFile(file, {
            workspaceId, containerPageId: pageId, rowId: row.id, databaseId: dataSource.id, propertyId: property.id,
          }, { onProgress, signal: options.signal });
          return {
            id: uploaded.fileId, fileId: uploaded.fileId, name: uploaded.name, url: uploaded.url,
            type: uploaded.type, contentType: uploaded.type, size: uploaded.size, sha256: uploaded.sha256,
          };
        },
        // A button's run keeps its id while its question waits, so the answer
        // confirms that run; cancelling forgets it.
        buttonPlace: adapter.buttonPlace,
        runButton: async (rowId, propertyId, confirmationToken, options) => {
          if (!adapter.runButton) return null;
          const key = `${rowId}:${propertyId}`;
          const executionId = buttonRuns.current.get(key) ?? newId();
          buttonRuns.current.set(key, executionId);
          try {
          const response = await adapter.runButton(rowId, propertyId, {
            executionId, ...(confirmationToken ? { confirmationToken } : {}), ...(options.cancel ? { cancel: true } : {}),
          }, options.signal);
          if (!response.confirmation) buttonRuns.current.delete(key);
          return databaseButtonResultFromWire(response, executionId);
          } catch (error) {
            if (buttonExecutionCanRestart(error)) buttonRuns.current.delete(key);
            throw error;
          }
        },
        turnButton: async (rowId, propertyId, executionId, input) => {
          if (!adapter.runButton) throw new Error("This view can't run buttons.");
          return (await adapter.runButton(rowId, propertyId, { executionId, ...input })).effects?.left;
        },
        discardButton: (rowId, propertyId) => { buttonRuns.current.delete(`${rowId}:${propertyId}`); },
        loadRelation: () => {},
        setRelation: (rowId, property, relatedRowIds) => commitValue(rowId, property, relatedRowIds),
        // A relation's "새로 만들기" makes a row in the database it relates
        // to, then names it what was typed (PropertyRelationCell.tsx).
        createRelatedRow: async (dataSourceId, options) => {
          const source = dataSources.find((candidate) => candidate.id === dataSourceId);
          const current = () => !options.signal?.aborted;
          if (!source || !current() || latest.current.readOnly) return null;
          const start = relatedRowStart(latest.current.session, source, latest.current.graphProperties, options.fromDefault);
          const row = await makeRowFrom(start, () => adapter.createRow(source, null, null, current, start?.values ?? {}), adapter.fillCreatedRow);
          if (!row) return null;
          relatedRows.current.set(row.id, row);
          const made: Page = { id: row.id, workspaceId, parentType: "database", parentId: source.id, kind: "page", title: "", iconType: "none", position: 0 };
          return made;
        },
        // A row it just made, or one it shows, as a page section's "페이지 이름 바꾸기" renames.
        renameRelatedRow: async (rowId, title) => {
          const row = relatedRows.current.get(rowId) ?? rowNow(rowId);
          relatedRows.current.delete(rowId);
          const titleId = row && Object.keys(row.values).find((id) => row.values[id]?.type === "title");
          if (!row || !titleId || latest.current.readOnly) return sayValueNotSaved(title, "title");
          await adapter.commitRows([{ ...row, values: { [titleId]: { type: "title", value: title } } }], () => !valueScope.signal.aborted);
        },
        discardRelatedRow: async (rowId) => {
          relatedRows.current.delete(rowId);
          if (latest.current.readOnly) return;
          await adapter.deleteRows([rowId], () => !valueScope.signal.aborted);
        },
        notify: (message, kind) => notify?.(message, kind === "info" ? "default" : kind),
        getCurrentFiles: (rowId, propertyId) => normalizeFileAttachments(rowNow(rowId)?.values[propertyId]?.value),
      },
    };
  }, [adapter, addOptionsOnly, contextIdentity, currentUserId, dataSource.id, dataSources, notify, pageId, requestGeneration, valueScope, workspaceId]);
  // The cells' snapshot is made again as rows change, their ways only as the
  // view does, so a cell that reads its own row alone is not drawn again for
  // another row's change (PropertyCell).
  const organizationId = adapter?.organizationId;
  const organization = useMemo(() => organizationId ? { id: organizationId, name: "" } : null, [organizationId]);
  const cellSnapshot = useMemo<PropertyCellEnvironment["snapshot"]>(() => ({
    fileDropBounds: FILE_DROP_BOUNDS,
    formulaBounds: nativeBoardQueryBounds.formula,
    userId: currentUserId,
    organization,
    organizationProfiles: NO_ORGANIZATION_PROFILES,
    pagesById,
    propertiesByDataSourceId,
    hydratedRelationTargetIds,
    loadedDataSourceIds,
    relationPagesByDataSourceId,
  }), [currentUserId, hydratedRelationTargetIds, loadedDataSourceIds, organization, pagesById, propertiesByDataSourceId, relationPagesByDataSourceId]);
  const propertyCellEnvironment = useMemo<PropertyCellEnvironment | undefined>(
    () => cellWays && { snapshot: cellSnapshot, ...cellWays }, [cellSnapshot, cellWays]);
  return { filterSnapshot, propertyCellEnvironment, propertyValueContext };
}

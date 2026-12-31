import { useEffect, useMemo, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { useTranslation } from "react-i18next";
import { distinctPropertyName, type GraphProperty } from "@/contentGraph";
import { useProductPages } from "@/components/product/productPagesContext";
import { newId } from "@/lib/ids";
import { pagesByIdOf } from "@/lib/pageIndex";
import { usePageNames } from "@/lib/pageNames";
import { databaseSourcePlace } from "@/lib/pagePath";
import {
  createRelationPropertyCommand,
  createRelationPropertyOperationOwner,
  filterRelationDatabases,
  prepareRelationDatabases,
  type RelationDatabaseOption,
  type RelationPropertyCommand,
  type RelationPropertyCreationBounds,
} from "@/lib/relationPropertyCreationModel";
import { dataSourceDisplayTitle } from "../editor/databaseTitles";
import { EXISTING_COUNTED, useSourceListLimit } from "./linkableSources";

export type RelationPropertyCreationSnapshot = {
  databases: RelationDatabaseOption[];
  snapshotIdentity: string;
};

export type RelationPropertyCreationContext = {
  bounds: RelationPropertyCreationBounds;
  commit: (command: RelationPropertyCommand, signal: AbortSignal) => Promise<GraphProperty | null>;
  identity: string;
  notifyFailure: () => void;
  // Finds databases on other pages the viewer can read, up to `upTo`
  // searched or not; the snapshot holds the ones this page already shows.
  searchDatabases?: (query: string, signal: AbortSignal, upTo?: number) => Promise<RelationDatabaseOption[]>;
};

/** What a relation is made in and from, wherever it is asked for. */
export type RelationCreationAsk = {
  context: RelationPropertyCreationContext;
  databaseId: string;
  existingProperty?: GraphProperty;
  /** The name typed in the property menu before choosing "관계형". */
  initialName?: string;
  /** The icon picked there, which the relation is made with. */
  initialIcon?: string;
  /** The database the relation is to, already chosen (a layout tab's "새 관계형 추가"). */
  initialTarget?: RelationDatabaseOption;
  onCreated?: (property: GraphProperty) => void;
  snapshot: RelationPropertyCreationSnapshot;
  /** The names its database's properties have, which a new one's is told apart from (proposedName). */
  takenNames?: readonly string[];
};

const relationDatabaseSearchDelay = 150;

/**
 * A relation being made: which database it is to, its name, its limit and its
 * related property, and making it. A computer's window
 * (RelationPropertyCreationDialog) and a touch screen's "새 속성" sheet
 * (PhoneRelationCreation) draw the same one.
 */
export function useRelationCreation({
  context, databaseId, existingProperty, initialName, initialIcon, initialTarget, onCreated, snapshot, takenNames,
}: RelationCreationAsk) {
  const { t } = useTranslation("propertyTypeConfig"), pageNames = usePageNames();
  const [targetDatabaseId, setTargetDatabaseId] = useState<string | null>(initialTarget?.id ?? null);
  const [returnTarget, setReturnTarget] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const { limit: shownCount, more: showMore, reset: showFirst } = useSourceListLimit(search);
  const [propertyName, setPropertyName] = useState(initialTarget ? proposedName(relatedName(initialTarget)) : "");
  const [twoWay, setTwoWay] = useState(false);
  const [reciprocalName, setReciprocalName] = useState("");
  const [limitOne, setLimitOne] = useState(existingProperty?.config?.limit === 1);
  const [busy, setBusy] = useState(false);
  const operationOwner = useRef(createRelationPropertyOperationOwner());
  // What the window makes its relation in. Not the database's snapshot: the
  // relation made shows as a column before the server answers, which changes
  // it, and the window then waited on.
  const currentContext = useRef({ contextIdentity: context.identity, databaseId });
  currentContext.current = { contextIdentity: context.identity, databaseId };

  // What the workspace's search found, and for which search.
  const [found, setFound] = useState<{ search: string; databases: RelationDatabaseOption[] }>({ search: "", databases: [] });
  const foundDatabases = found.databases;
  const pages = useProductPages()?.pages;
  const pagesById = pagesByIdOf(pages ?? []);
  const searchDatabases = context.searchDatabases;
  useEffect(() => {
    if (!searchDatabases) return;
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      searchDatabases(search.trim(), controller.signal, EXISTING_COUNTED)
        .then((databases) => { if (!controller.signal.aborted) setFound({ search: search.trim(), databases }); })
        .catch(() => { if (!controller.signal.aborted) setFound({ search: "", databases: [] }); });
    }, relationDatabaseSearchDelay);
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [search, searchDatabases]);

  const databases = useMemo(() => {
    // The database itself first, then the others this page shows, then the ones found elsewhere, each with where it sits —
    // the page's own named as the server names them, "… / A 및 B" while their database holds several.
    const named = new Map(foundDatabases.map((found) => [found.id, found]));
    const own = [...snapshot.databases].sort((left, right) => Number(right.id === databaseId) - Number(left.id === databaseId))
      .map((database, position) => ({ ...database, sourceTitles: named.get(database.id)?.sourceTitles, databaseTitle: named.get(database.id)?.databaseTitle, position }));
    const known = new Set(own.map(({ id }) => id));
    const chosen = initialTarget && !known.has(initialTarget.id) ? [{ ...initialTarget, position: own.length }] : [];
    if (initialTarget) known.add(initialTarget.id);
    const merged = [
      ...own,
      ...chosen,
      ...foundDatabases.filter(({ id }) => {
        if (known.has(id)) return false;
        known.add(id);
        return true;
      }),
    ].slice(0, context.bounds.maxDatabases);
    return prepareRelationDatabases(
      merged.map((database) => ({ ...database, title: dataSourceDisplayTitle(database, database.sourceTitles?.length ?? 1), // untitled: relationDatabaseSearch
        place: databaseSourcePlace(database.pageId, pagesById, database.sourceTitles, database.databaseTitle) ?? (database.where ? [database.where] : []) })),
      context.bounds,
    );
  }, [context.bounds, databaseId, foundDatabases, initialTarget, pagesById, snapshot.databases]);
  const targetDatabase = targetDatabaseId
    ? databases.find((database) => database.id === targetDatabaseId)
    : undefined;
  const self = targetDatabase?.id === databaseId;
  const filteredDatabases = useMemo(
    () => filterRelationDatabases(databases, search, context.bounds,
      searchDatabases && search.trim() && found.search === search.trim() ? found.databases.map(({ id }) => id) : undefined),
    [context.bounds, databases, found, search, searchDatabases],
  );
  // Five listed before "N개 더 보기" (useSourceListLimit), which counts the rest of the hundred it holds or found and shows twenty more
  // a press, a search the first twenty, the reach kept through searches, each source by its mark (DataSourceMark).
  const listedDatabases = filteredDatabases.slice(0, EXISTING_COUNTED), shownDatabases = listedDatabases.slice(0, shownCount);
  // The related property is named "{database}에 다시 관계됨" on its own database;
  // on another database the server names it after this one.
  const sourceDatabase = databases.find((database) => database.id === databaseId);
  const reciprocalDefault = self && sourceDatabase
    ? t("relatedBackName", { name: pageNames.title(sourceDatabase), copied: true })
    : sourceDatabase ? pageNames.title(sourceDatabase) : "";

  useEffect(() => {
    operationOwner.current.retire();
    setBusy(false);
  }, [context.identity, databaseId]);

  useEffect(() => () => operationOwner.current.retire(), []);

  // A new relation is named after the database it is to, its source's emoji first where it has one; one to its own database is
  // "관계된 {database}".
  function relatedName(target: RelationDatabaseOption) {
    const name = pageNames.title({ title: target.title, kind: "database" });
    if (target.id === databaseId) return t("relatedName", { name, copied: true });
    return target.mark?.iconType === "emoji" ? `${target.mark.icon} ${name}` : name;
  }

  // A new relation's name, told apart from one its database has with " 1", "
  // 2" …, as it shows before it is added and as the server keeps
  // it.
  function proposedName(name: string) {
    return existingProperty ? name : distinctPropertyName(name, new Set(takenNames?.map((taken) => taken.trim())));
  }

  // `back`: by the head's "←", to the database left and the name as it was.
  function chooseTarget(id: string, back = false) {
    const target = databases.find((database) => database.id === id);
    if (!target) return;
    setTargetDatabaseId(id);
    setReturnTarget(null);
    // A new relation keeps the name typed for it.
    if (!back) setPropertyName(existingProperty?.name ?? proposedName(initialName?.trim() || relatedName(target)));
    setTwoWay(false);
    setReciprocalName("");
  }

  // Back to the databases, their search empty and their list from its start, the one left kept for the head's "←" unless the head's
  // own way back came here (`kept` false).
  function returnToTargets(kept = true) {
    setReturnTarget(kept ? targetDatabaseId : null);
    setTargetDatabaseId(null);
    setSearch("");
    showFirst();
  }

  function isCurrentOperation(operation: { isCurrent: () => boolean }) {
    return operation.isCurrent()
      && currentContext.current.contextIdentity === context.identity
      && currentContext.current.databaseId === databaseId;
  }

  async function create() {
    if (!targetDatabase) return;
    const operation = operationOwner.current.begin();
    if (!operation) return;
    const name = propertyName.trim() || initialName?.trim() || relatedName(targetDatabase);
    setBusy(true);
    try {
      const command = createRelationPropertyCommand({
        bounds: context.bounds,
        contextIdentity: context.identity,
        databaseId,
        existingProperty,
        icon: initialIcon,
        limitOne,
        mutationId: newId(),
        name,
        reciprocalName: twoWay ? reciprocalName.trim() || reciprocalDefault : undefined,
        reciprocalPropertyId: twoWay ? newId() : undefined,
        snapshotIdentity: snapshot.snapshotIdentity,
        targetDatabaseId: targetDatabase.id,
        twoWay,
      });
      const property = await context.commit(command, operation.signal);
      if (!isCurrentOperation(operation)) return;
      if (!property) {
        context.notifyFailure();
        return;
      }
      flushSync(() => onCreated?.(property)); // what it opens has the focus before the next key
    } catch {
      if (isCurrentOperation(operation)) context.notifyFailure();
    } finally {
      if (isCurrentOperation(operation)) {
        operation.complete();
        setBusy(false);
      }
    }
  }

  return {
    busy, create,
    search, setSearch, shownDatabases, more: listedDatabases.length - shownDatabases.length, showMore, none: filteredDatabases.length === 0,
    targetDatabase, targetDatabaseId, self, returnTarget, chooseTarget, returnToTargets,
    /** The related database by its name, or "이 데이터베이스". */
    targetName: !targetDatabase ? "" : self ? t("thisDatabaseSuffix") : pageNames.title(targetDatabase),
    nameOf: (database: RelationDatabaseOption) => pageNames.title(database),
    propertyName, setPropertyName, limitOne, setLimitOne, twoWay, setTwoWay, reciprocalName, setReciprocalName, reciprocalDefault,
  };
}

/** A relation being made, as its window and its sheet draw it. */
export type RelationCreation = ReturnType<typeof useRelationCreation>;

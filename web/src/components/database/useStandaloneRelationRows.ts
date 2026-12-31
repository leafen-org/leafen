import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { ContentGraph, GraphRow } from "@/contentGraph";
import { collectAuthenticatedContentGraph, collectContentGraphStructure } from "@/lib/authenticatedContentGraph";
import { sendContentGraphChange } from "@/lib/contentGraphSend";
import { chosenTimeZone } from "@/lib/dateReminders";
import { newId } from "@/lib/ids";
import { rowAsShown, rowPlaceAsWritten } from "@/lib/rowPlaceKept";
import { dataSourcePage } from "@/lib/dataSourcePage";
import { graphPositionBetween } from "@/lib/nativeBoardProductAdapter";
import type { DbProperty, Page } from "@/lib/types";
import type { Session } from "@/types";
import { lookupOver } from "@/lib/keptLookup";
import { spliceItems } from "@/lib/rowsReplaced";
import { nativeDatabaseFilterSnapshot, nativeDatabaseHydratedRelationTargetIds } from "./databaseFilterSnapshot";
import { filterGraphInSlices } from "./databaseFilterSnapshotInSlices";
import { onRowChanged } from "@/lib/rowChangeWords";
import { onWindowReturn } from "@/lib/windowReturn";
import { externalMarkOf, followRelationRead, type RelationReadMark } from "./standaloneRelationRowsFollow";

const NOTHING_READ = Object.freeze({ pagesById: {}, propertiesByDataSourceId: {}, dataSourceIds: [] as string[], hydratedIds: new Set<string>() as ReadonlySet<string> });

/**
 * What a relation's picker offers on a row page away from its database: its
 * database page's read, asked for when a picker first opens; a row page holds
 * only its own row. The databases its relations reach are read as the page
 * shows them, without their rows (loadSources): a page section offers "새 페이지
 * 추가하기" into its database however the page was opened. A read of 100,000
 * rows is made into their pages in slices before it shows (filterGraphInSlices),
 * and what reads it reads through them without copying them (lookupOver).
 * Read, it follows what changes there on another device, a tab or the API —
 * a row renamed shows by its new name in a picker open, and in the next one —
 * by the changes alone, as the room of the row's page tells of them and as
 * the window comes back (standaloneRelationRowsFollow.ts): read once and
 * kept, its rows stood as first read until the page was opened again.
 */
export function useStandaloneRelationRows(session: Session, containerPageId: string | undefined, workspaceId: string | undefined, rowId: string) {
  // Each read is the page's it was made for, another page's left unused.
  const [held, setHeld] = useState<{ pageId: string; graph: ContentGraph } | null>(null);
  const [heldSources, setHeldSources] = useState<{ pageId: string; graph: ContentGraph } | null>(null);
  const graph = held && held.pageId === containerPageId ? held.graph : null;
  const sources = heldSources && heldSources.pageId === containerPageId ? heldSources.graph : null;
  const reading = useRef<{ pageId: string; read: Promise<ContentGraph | null> } | null>(null);
  const sourcesStarted = useRef<string | null>(null);
  const graphNow = useRef(graph);
  graphNow.current = graph;
  // Where the read stands, which what follows it reads the changes after.
  const marked = useRef<{ pageId: string; mark: RelationReadMark } | null>(null);
  // A read the server gave whole, drawn once made into its pages, marked where it stands.
  const take = useCallback(async (pageId: string, current: () => boolean, got: { graph: ContentGraph; revision: number }) => {
    if (!current() || workspaceId && !await filterGraphInSlices(got.graph, workspaceId, current)) return null;
    graphNow.current = got.graph;
    setHeld({ pageId, graph: got.graph });
    const mark = { revision: got.revision, external: null };
    marked.current = { pageId, mark };
    void externalMarkOf(session, pageId, got.graph).then((external) => {
      if (external && current() && marked.current?.mark === mark) marked.current = { pageId, mark: { ...mark, external } };
    }, () => undefined);
    return got.graph;
  }, [session, workspaceId]);
  // The whole read, once for the page, which what makes a row waits on.
  const read = useCallback(() => {
    if (!containerPageId) return Promise.resolve(null);
    if (reading.current?.pageId === containerPageId) return reading.current.read;
    const pageId = containerPageId;
    // Held before it starts: the read asks whether it is still wanted from its first window.
    const entry: { pageId: string; read: Promise<ContentGraph | null> } = { pageId, read: Promise.resolve(null) };
    reading.current = entry;
    const current = () => reading.current === entry;
    entry.read = collectAuthenticatedContentGraph(session, pageId, null, current).then((got) => (
      got ? take(pageId, current, { graph: got.graph, revision: got.snapshotRevision }) : null
    ), () => {
      if (current()) reading.current = null;
      return null;
    });
    return entry.read;
  }, [containerPageId, session, take]);
  // Once read, it follows the changes there: a word from the room of the row's
  // page that rows it reads changed, or the window back after a while.
  useEffect(() => {
    if (!containerPageId) return;
    const pageId = containerPageId;
    let stopped = false, running = false, again = false;
    const follow = async () => {
      const entry = reading.current, shown = graphNow.current, mark = marked.current;
      if (stopped || entry?.pageId !== pageId || !shown || mark?.pageId !== pageId) return;
      if (running) { again = true; return; }
      running = true;
      again = false;
      const current = () => !stopped && reading.current === entry;
      try {
        const found = await followRelationRead(session, pageId, shown, mark.mark, current);
        if (!found || !current()) return;
        if (found.kind === "whole") {
          reading.current = null;
          void read();
        } else if (found.kind === "read") {
          await take(pageId, current, found);
        } else {
          marked.current = { pageId, mark: found.mark };
          const before = graphNow.current ?? shown, next = found.apply(before);
          if (next !== before) {
            graphNow.current = next;
            setHeld({ pageId, graph: next });
          }
        }
      } catch {
        // The next word, or the window back, asks again.
      } finally {
        running = false;
        if (again && !stopped) void follow();
      }
    };
    const stopWords = onRowChanged(rowId, () => void follow());
    const stopReturn = onWindowReturn(() => void follow());
    return () => { stopped = true; stopWords(); stopReturn(); };
  }, [containerPageId, read, rowId, session, take]);
  const load = useCallback(() => { void read(); }, [read]);
  const loadSources = useCallback(() => {
    if (!containerPageId || sourcesStarted.current === containerPageId) return;
    const pageId = containerPageId;
    sourcesStarted.current = pageId;
    void collectContentGraphStructure(session, pageId, () => sourcesStarted.current === pageId).then(
      (got) => { if (got && sourcesStarted.current === pageId) setHeldSources({ pageId, graph: got.graph }); },
      () => { if (sourcesStarted.current === pageId) sourcesStarted.current = null; },
    );
  }, [containerPageId, session]);
  // The whole read made anew after a change here, one still on its way from before it left out.
  const readAgain = useCallback(() => {
    reading.current = null;
    return read();
  }, [read]);
  // The databases those reads name, for who asks where one is, read then if neither came.
  const findSources = useCallback(async () => {
    const known = graphNow.current ?? sources;
    if (known || !containerPageId) return known?.dataSources ?? [];
    return (await collectContentGraphStructure(session, containerPageId).catch(() => null))?.graph.dataSources ?? [];
  }, [containerPageId, session, sources]);
  // Before the whole read, the databases alone, named as pages; their rows count as unread.
  const sourcePages = useMemo(() => !sources || !workspaceId ? null : Object.fromEntries(sources.dataSources.map((source, position): [string, Page] => [source.id,
    dataSourcePage(source, workspaceId, position)])), [sources, workspaceId]);
  const rows = useMemo(() => {
    if (!graph || !workspaceId) return sourcePages ? { ...NOTHING_READ, pagesById: sourcePages } : NOTHING_READ;
    const filter = nativeDatabaseFilterSnapshot({ currentUserId: session.user.id, graph, snapshotIdentity: `standalone-relations:${containerPageId}`, workspaceId });
    const sources = Object.fromEntries(graph.dataSources.map((source, position): [string, Page] => [source.id, dataSourcePage(source, workspaceId, position)]));
    return {
      // Its rows' pages and its databases', read through, not copied: 100,000 copied held the tab ~0.3 s (CPU ×4).
      pagesById: lookupOver(filter.pagesById as Readonly<Record<string, Page>>, sources),
      propertiesByDataSourceId: Object.fromEntries(Object.entries(filter.propertiesByDatabase).flatMap(([id, values]) => (
        values ? [[id, [...values]]] : []))) as Record<string, DbProperty[]>,
      dataSourceIds: graph.dataSources.map(({ id }) => id),
      hydratedIds: nativeDatabaseHydratedRelationTargetIds(graph),
    };
  }, [containerPageId, graph, session.user.id, sourcePages, workspaceId]);
  // A relation's "새로 만들기" makes a row in the database it relates to, then
  // names it what was typed (PropertyRelationCell.tsx).
  const write = useCallback(async (row: GraphRow, fromDefault = false) => {
    const current = graphNow.current;
    const source = current?.dataSources.find(({ id }) => id === row.dataSourceId);
    if (!source) return false;
    // Kept for a server out of reach, it waits to be sent, as a change made in its database does.
    await sendContentGraphChange(session, source.pageId ?? containerPageId ?? "", [{ kind: "upsertRow", row }],
      fromDefault ? { rowTemplates: [{ rowId: row.id, timeZone: chosenTimeZone() }] } : {});
    // The name typed follows at once, before this draws again, over the values the row read has.
    const rows = graphNow.current?.rows ?? [], at = rows.findIndex(({ id }) => id === row.id), read = rows[at];
    const shown = rowAsShown(read ? { ...read, ...row, values: { ...read.values, ...row.values } } : row);
    // Last, as made from the rows before, whose pages are kept for the others (lib/rowsReplaced.ts).
    const next = graphNow.current && { ...graphNow.current, rows: spliceItems(rows, at < 0 ? [] : [at], [[rows.length - (at < 0 ? 0 : 1), shown]]) };
    graphNow.current = next;
    if (next && containerPageId) setHeld({ pageId: containerPageId, graph: next });
    return true;
  }, [containerPageId, session]);
  // Made last among the rows at the top, from its database's default template as relatedRowStart has it.
  const createRow = useCallback(async (dataSourceId: string, fromDefault = false): Promise<Page | null> => {
    const current = graphNow.current ?? await read();
    const title = current?.properties.find((property) => property.dataSourceId === dataSourceId && property.type === "title");
    if (!current || !title || !workspaceId) return null;
    const last = current.rows.filter((row) => row.dataSourceId === dataSourceId && !row.subitemParentId).at(-1);
    const given = { [title.id]: { type: "title", value: "" } } as GraphRow["values"];
    const row: GraphRow = {
      id: newId(), dataSourceId, subitemParentId: null, position: graphPositionBetween(last?.position, undefined),
      values: given,
    };
    if (!await write(row, fromDefault || Boolean(current.dataSources.find(({ id }) => id === dataSourceId)?.sprintStatusPropertyId))) return null;
    return { id: row.id, workspaceId, parentType: "database", parentId: dataSourceId, kind: "page", title: "", iconType: "none", position: 0 };
  }, [read, workspaceId, write]);
  const renameRow = useCallback(async (rowId: string, title: string) => {
    const current = graphNow.current;
    const row = current?.rows.find(({ id }) => id === rowId);
    const titleId = row && current?.properties.find((property) => property.dataSourceId === row.dataSourceId && property.type === "title")?.id;
    // Its name alone, where it stands now: the row's other values and its
    // place, as read here, would write back over what was changed since.
    if (row && titleId && current) await write(rowPlaceAsWritten(current, { ...row, values: { [titleId]: { type: "title", value: title } } }));
  }, [write]);
  // A row just made, taken back: out of the read at once, then out of its database.
  const discardRow = useCallback(async (rowId: string) => {
    const current = graphNow.current;
    const at = current ? current.rows.findIndex(({ id }) => id === rowId) : -1, row = current?.rows[at];
    const source = row && current?.dataSources.find(({ id }) => id === row.dataSourceId);
    if (!current || !source) return;
    const next = { ...current, rows: spliceItems(current.rows, [at], []) };
    graphNow.current = next;
    if (containerPageId) setHeld({ pageId: containerPageId, graph: next });
    await sendContentGraphChange(session, source.pageId ?? containerPageId ?? "", [{ kind: "deleteRow", rowDeletion: { id: rowId } }]);
  }, [containerPageId, session]);
  return { ...rows, load, loadSources, findSources, readAgain, createRow, renameRow, discardRow };
}

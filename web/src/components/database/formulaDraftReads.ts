import { createContext, useContext, useEffect, useMemo, useState } from "react";
import type { ContentGraph, GraphDataSource } from "@/contentGraph";
import { collectAuthenticatedContentGraph } from "@/lib/authenticatedContentGraph";
import { databaseClosed } from "@/lib/closedDatabase";
import { lookupOver } from "@/lib/keptLookup";
import type { DbProperty, Page } from "@/lib/types";
import type { Session } from "@/types";
import { computedWaits, databasesReadBy } from "./computedReach";
import { nativeDatabaseFilterSnapshot } from "./databaseFilterSnapshot";
import type { RollupBounds } from "./rollupPolicy";

type Read = { pagesById: Readonly<Record<string, Page>>; propsByDb: Readonly<Record<string, DbProperty[]>> };

/** Reads what a database's own page holds: its rows, and those of every database its properties read. Null where it can't be. */
export const RelatedDatabaseReadContext = createContext<((dataSourceId: string) => Promise<Read | null>) | null>(null);

/** That reader, for a page holding `dataSources`, or finding them once a formula asks (a row's own page). */
export function useRelatedDatabaseRead(session: Session | null, dataSources: readonly GraphDataSource[] | (() => Promise<readonly GraphDataSource[]>),
  pageId: string, workspaceId: string) {
  return useMemo(() => !session ? null : async (dataSourceId: string): Promise<Read | null> => {
    const source = (typeof dataSources === "function" ? await dataSources() : dataSources).find(({ id }) => id === dataSourceId);
    if (!source) return null;
    const got = await collectAuthenticatedContentGraph(session, source.pageId || pageId, null).catch(() => null);
    return got && readOf(got.graph, session.user.id, workspaceId);
  }, [dataSources, pageId, session, workspaceId]);
}

function readOf(graph: ContentGraph, currentUserId: string, workspaceId: string): Read {
  const { pagesById, propertiesByDatabase } = nativeDatabaseFilterSnapshot({ currentUserId, graph, snapshotIdentity: "formula-draft", workspaceId });
  return { pagesById: pagesById as Read["pagesById"], propsByDb: propertiesByDatabase as Read["propsByDb"] };
}

const NOTHING: Readonly<Record<string, Page>> = {};

/**
 * What a formula being written is previewed with: the pages and properties
 * at hand and, where it reads a database they hold nothing of (another
 * database's rollup, say), what the page of the database leading there
 * holds, asked for as the formula first names it. `waits` till that comes:
 * worked out without it the preview gave 0, as though the formula were wrong.
 */
export function useFormulaDraftReads({ draft, row, pagesById, propsByDb, bounds }: {
  draft: DbProperty; row: Page | null | undefined; pagesById: Record<string, Page>; propsByDb?: Record<string, DbProperty[]>; bounds: RollupBounds;
}) {
  const readDatabase = useContext(RelatedDatabaseReadContext);
  const [reads, setReads] = useState<Readonly<Record<string, Read | null>>>({});
  const held = useMemo(() => {
    const came = Object.values(reads).filter((read) => read !== null);
    // What is at hand goes over what was read, as it follows the page.
    return came.length ? {
      pagesById: came.reduce<Readonly<Record<string, Page>>>((under, read) => lookupOver(read.pagesById, under), NOTHING),
      propsByDb: Object.assign({}, ...came.map((read) => read.propsByDb)) as Record<string, DbProperty[]>,
    } : null;
  }, [reads]);
  const pages = useMemo(() => held ? lookupOver(held.pagesById, pagesById) as Record<string, Page> : pagesById, [held, pagesById]);
  const properties = useMemo(() => held ? { ...held.propsByDb, ...propsByDb } : propsByDb, [held, propsByDb]);
  const missing = useMemo(() => !readDatabase || !properties ? [] : [...databasesReadBy(draft, properties)]
    .filter(([id, through]) => !properties[id]?.length && !databaseClosed(properties, id) && reads[through] !== null && !reads[through]),
  [draft, properties, readDatabase, reads]);
  const asking = [...new Set(missing.map(([, through]) => through))].join("\u0000");
  useEffect(() => {
    if (!readDatabase || !asking) return undefined;
    let left = false;
    for (const through of asking.split("\u0000")) void readDatabase(through).then((read) => { if (!left) setReads((now) => ({ ...now, [through]: read })); });
    return () => { left = true; };
  }, [asking, readDatabase]);
  const coming = useMemo(() => new Set(missing.map(([id]) => id)), [missing]);
  return { pagesById: pages, propsByDb: properties, waits: Boolean(row && properties && computedWaits(row, draft, properties, coming, bounds)) };
}

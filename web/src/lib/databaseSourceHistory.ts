import type { ContentGraph, GraphBlock } from "@/contentGraph";

/**
 * Which kinds of data source a database has held, as its block's content
 * keeps it. The server writes it and holds a database to it
 * (internal/app/database_source_history.go): one that holds, or held, two or
 * more sources of its own takes no new view of another database's, and one
 * that shows, or showed, another's takes no more of its own. A change made
 * here shows it as the server will write it (sourceHistoryAfter), so what the
 * database offers next follows at once.
 */
type DatabaseSourceHistory = {
  /** The block it is of; a copy of the block has none of `own`. */
  of: string;
  several?: boolean;
  linked?: boolean;
  /** The sources that were its own once it showed another's: they may come back to it. */
  own?: string[];
};

type Members = { own: readonly string[]; linked: readonly { dataSourceId: string }[] };

function keptHistory(block: GraphBlock): DatabaseSourceHistory {
  const kept = block.content.sourceHistory as Partial<DatabaseSourceHistory> | undefined;
  if (!kept || typeof kept !== "object") return { of: block.id };
  const own = kept.of === block.id && Array.isArray(kept.own) ? kept.own.filter((id): id is string => typeof id === "string") : [];
  return { of: block.id, ...(kept.several === true ? { several: true } : {}), ...(kept.linked === true ? { linked: true } : {}), ...(own.length ? { own } : {}) };
}

/** What the block has held up to now, given the sources it shows. */
function historyNow(block: GraphBlock, members: Members): DatabaseSourceHistory {
  const kept = keptHistory(block);
  const linked = kept.linked === true || members.linked.length > 0;
  return {
    of: block.id, several: kept.several === true || members.own.length > 1, linked,
    own: linked ? [...new Set([...kept.own ?? [], ...members.own])] : [],
  };
}

/** What the block keeps once it shows `after` in place of `before`; undefined where its sources tell it as they stand. */
export function sourceHistoryAfter(block: GraphBlock, before: Members, after: Members): DatabaseSourceHistory | undefined {
  const past = historyNow(block, before);
  const several = past.several === true || after.own.length > 1, linked = past.linked === true || after.linked.length > 0;
  const own = linked ? [...new Set([...past.own ?? [], ...before.own, ...after.own])] : [];
  if (!several && (!linked || own.length === 0)) return undefined;
  return { of: block.id, ...(several ? { several } : {}), ...(linked ? { linked } : {}), ...(own.length ? { own } : {}) };
}

/** Whether the database takes a new view of another database's source: not once it held several of its own. */
export function databaseTakesLinkedSources(block: GraphBlock, members: Members) {
  return historyNow(block, members).several !== true;
}

/** Whether the database takes another source of its own: not once it showed another database's. */
export function databaseTakesOwnSources(block: GraphBlock, members: Members) {
  return historyNow(block, members).linked !== true;
}

/** The empty source of its own a linked view was made with, which went as it linked another's: the one it may take back. */
export function databaseSourceLeft(block: GraphBlock, members: Members, graph: Pick<ContentGraph, "dataSources">): string | undefined {
  return (historyNow(block, members).own ?? []).filter((id) => !graph.dataSources.some((source) => source.id === id)).at(-1);
}

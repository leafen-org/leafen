"use client";

import { useEffect, useRef, useState, type MutableRefObject } from "react";
import type { DatabaseDependencyGraphEdge } from "@/databaseQueryWire.generated";
import type { DbProperty, DbView, Page } from "@/lib/types";
import { useCommittedOperationScope } from "../product/useCommittedOperationScope";
import { timelineDependencyEdits, type TimelineLinkEdit } from "./timelineDependencyEdits";
import { projectTimelineDependencyPairs } from "./timelineInteractionModel";
import { timelineRelationEdges } from "./timelineViewValues";
import type { TimelineViewOperationContext, TimelineViewOperations, TimelineViewSnapshot } from "./TimelineView";

type Run = <Result>(requestKey: string, perform: (context: TimelineViewOperationContext) => Promise<Result>,
  publish?: (result: Result, context: TimelineViewOperationContext) => void, write?: boolean) => Promise<void>;

/** What a link read is for: the links of these bars, as this snapshot has them; and its signal, which goes as either changes. */
export type TimelineLinkScope = { identity: string; signal: AbortSignal };

type Edge = DatabaseDependencyGraphEdge;
type LinksWindow = {
  /** What the links are of — the person's view of the database and its links' binding — whose change starts them anew. */
  of: string;
  /** The bars and the snapshot the read under way is for. */
  identity: string;
  /** The links shown: the last whole read's, with this device's own edits over it. */
  edges: Edge[];
  /** The read under way: its pages so far, whether more come and from where. */
  read: Edge[]; hasMore: boolean; nextCursor: string | null;
};
/** A link drawn or taken away here, and once the server took it, how many reads had begun then. */
type LocalEdit = TimelineLinkEdit & { settled?: number };

const sameLink = (edge: Edge, successor: string, predecessor: string) => edge.successorRowId === successor && edge.predecessorRowId === predecessor;

/**
 * A timeline's dependency links, the one place they are read, kept and
 * changed: the links shown, the links drawn between its bars
 * (`positionedIds`), and a link drawn or taken away
 * (timelineDependencyEdits). Where the server keeps no links of the
 * database (no binding revision, a page shown to the public) its relation
 * back to itself draws them.
 *
 * As a row changes here or elsewhere — a bar moved, a value typed — the bars
 * and the snapshot change, and the links are read again for them, page by
 * page; the links shown stay drawn meanwhile and the whole read takes their
 * place, so a line the change doesn't touch stays put and one another device
 * drew or took away comes or goes (2026-12-05: every line went for the read's
 * round trip, 66 ms to 94 ms here, on each change; Notion's stay through a
 * bar dragged or a date changed elsewhere, seen twice). A link drawn or taken
 * away here shows at once and stays so over any read begun before the server
 * took it. Only another database, another binding revision or another person
 * starts them anew. A read is for the bars and the snapshot it was asked with
 * (`scope`, which TimelineView's operations read), and goes as either changes.
 */
export function useTimelineLinks({ snapshot, operations, run, scope, properties, view, items, positionedIds, readOnly }: {
  snapshot: Pick<TimelineViewSnapshot, "contextIdentity" | "dataSource" | "dependencySnapshotIdentity" | "dependencyEdges" | "dependencyHasMore"
    | "dependencyNextCursor" | "dependencyPropertyId" | "dependencyRevision">;
  operations: Pick<TimelineViewOperations, "loadMoreDependencies" | "createDependency" | "deleteDependency">;
  run: Run;
  scope: MutableRefObject<TimelineLinkScope>;
  properties: readonly DbProperty[];
  view: DbView;
  items: readonly { row: Page }[];
  positionedIds: readonly string[];
  readOnly: boolean;
}) {
  // Only a relation back to this database links its rows as earlier and
  // later work; one to another database's pages can't.
  const relationProperties = properties.filter((property) => property.type === "relation" && property.config?.relationDatabaseId === snapshot.dataSource.id);
  const dependencyProperty = relationProperties.find((property) => property.id === (snapshot.dependencyPropertyId ?? view.config?.dependencyProperty));
  // A view may hide its dependencies, as Notion's "보기에서 종속성 숨기기" (seen 2026-10-11).
  const shown = view.config?.timelineHideDependencies !== true;
  const serverLinks = !!dependencyProperty && snapshot.dependencyRevision > 0;
  const of = `${snapshot.contextIdentity}:${snapshot.dataSource.id}:${snapshot.dependencyRevision}:${dependencyProperty?.id ?? ""}`;
  const visibleIdentity = `${snapshot.dependencySnapshotIdentity}:${positionedIds.join("\u0000")}`;
  // Its own edits, and how many reads have begun (each read's first page).
  const edits = useRef(new Map<object, LocalEdit>());
  const reads = useRef(0), began = useRef(0);
  // A read begun at `at` with this device's edits over it: one the server took before that read began is in it already.
  const withEdits = (read: Edge[], at: number) => {
    let edges = read;
    for (const [key, edit] of edits.current) {
      if (edit.settled !== undefined && at > edit.settled) { edits.current.delete(key); continue; }
      if (edit.remove) edges = edges.filter((edge) => !sameLink(edge, ...edit.remove!));
      if (edit.add && !edges.some((edge) => sameLink(edge, edit.add!.successorRowId, edit.add!.predecessorRowId))) edges = [...edges, edit.add];
    }
    return edges;
  };
  const reading = (current: Edge[]): LinksWindow => {
    const hasMore = snapshot.dependencyHasMore && positionedIds.length > 0, from = [...snapshot.dependencyEdges];
    return { of, identity: visibleIdentity, edges: hasMore ? current : withEdits(from, reads.current), read: from, hasMore, nextCursor: snapshot.dependencyNextCursor };
  };
  const [linksWindow, setLinksWindow] = useState<LinksWindow>(() => reading([]));
  const controller = useCommittedOperationScope([visibleIdentity]);
  scope.current = { identity: visibleIdentity, signal: controller.signal };
  // Read again as the bars or the snapshot change, set as it is drawn: set
  // after, it drew the whole timeline a second time — twice inside a new
  // row's press (2026-11-15: ~20 ms each at CPU ×2).
  if (linksWindow.of !== of) {
    edits.current.clear();
    setLinksWindow(reading([]));
  } else if (linksWindow.identity !== visibleIdentity) setLinksWindow(reading(linksWindow.edges));
  useEffect(() => {
    if (!linksWindow.hasMore || linksWindow.identity !== visibleIdentity) return;
    if (linksWindow.nextCursor === null) began.current = ++reads.current;
    const at = began.current;
    void run("dependency:continuation", (context) => operations.loadMoreDependencies(linksWindow.nextCursor, positionedIds, context), (page) => {
      if (page.dependencySnapshotIdentity !== visibleIdentity) return;
      setLinksWindow((current) => {
        if (current.identity !== visibleIdentity) return current;
        const read = [...current.read, ...page.edges];
        return page.hasMore ? { ...current, read, hasMore: true, nextCursor: page.nextCursor }
          : { ...current, edges: withEdits(read, at), read: [], hasMore: false, nextCursor: null };
      });
    });
  }, [visibleIdentity, linksWindow.hasMore, linksWindow.identity, linksWindow.nextCursor, operations, positionedIds]);
  const fallbackEdges = serverLinks || !dependencyProperty ? [] : timelineRelationEdges(items, dependencyProperty);
  const pairs = shown ? projectTimelineDependencyPairs({ edges: serverLinks ? linksWindow.edges : fallbackEdges, positionedRowIds: positionedIds }) : [];
  // Its links drawn and taken away (timelineDependencyEdits), each kept over the reads begun before the server took it.
  const linkEdits = timelineDependencyEdits({ readOnly, pairs, edges: linksWindow.edges, revision: snapshot.dependencyRevision,
    setWindow: setLinksWindow, run, operations, noted: (edit, settled) => {
      const kept: LocalEdit = { ...edit }, key = {};
      edits.current.set(key, kept);
      void settled.then((took) => { if (took) kept.settled = reads.current; else edits.current.delete(key); });
    } });
  return { pairs, edits: linkEdits, serverLinksShown: serverLinks && shown };
}

import type { DatabaseDependencyGraphEdge } from "@/databaseQueryWire.generated";
import { newId } from "@/lib/ids";
import type { TimelineViewOperationContext, TimelineViewOperations } from "./TimelineView";

type LinksWindow = { edges: DatabaseDependencyGraphEdge[] };
/** A link drawn here (`add`), or the links between two rows taken away (`remove`: successor, predecessor). */
export type TimelineLinkEdit = { add?: DatabaseDependencyGraphEdge; remove?: [string, string] };
type Run = <Result>(requestKey: string, perform: (context: TimelineViewOperationContext) => Promise<Result>,
  publish?: (result: Result, context: TimelineViewOperationContext) => void, write?: boolean) => Promise<void>;

/**
 * Drawing a timeline's dependency link and taking one away, for one who may
 * change the timeline. Both show at once and the server is told after, as
 * every press does: a link drawn joins the timeline's links as it is dropped,
 * under the ID it is sent with, and goes again should the server refuse it;
 * a link taken away (its line's ✕, TimelineDependencyArrows) leaves them,
 * every link between the two rows by its ID, and comes back if refused.
 * Each shows in the row's Blocked by too and is a step of the page's ⌘Z
 * (nativeTimelineProductAdapter saveLink).
 * Each is told (`noted`) as it shows, with whether the server took it.
 */
export function timelineDependencyEdits<Window extends LinksWindow>({ readOnly, pairs, edges, revision, setWindow, run, operations, noted }: {
  readOnly: boolean;
  /** The links drawn, each [successor, predecessor]. */
  pairs: readonly (readonly [string, string])[];
  edges: readonly DatabaseDependencyGraphEdge[];
  revision: number;
  setWindow(update: (current: Window) => Window): void;
  run: Run;
  operations: Pick<TimelineViewOperations, "createDependency" | "deleteDependency">;
  noted?(edit: TimelineLinkEdit, settled: Promise<boolean>): void;
}) {
  const settling = (edit: TimelineLinkEdit) => {
    let settle: (took: boolean) => void = () => {};
    noted?.(edit, new Promise<boolean>((resolve) => { settle = resolve; }));
    return (took: boolean) => settle(took);
  };
  const between = (successor: string, predecessor: string) => (edge: DatabaseDependencyGraphEdge) =>
    edge.successorRowId === successor && edge.predecessorRowId === predecessor;
  return {
    create(successor: string, predecessor: string) {
      if (readOnly || pairs.some(([currentSuccessor, currentPredecessor]) => currentSuccessor === successor && currentPredecessor === predecessor)) return;
      const id = newId(), edge = { id, predecessorRowId: predecessor, successorRowId: successor };
      setWindow((current) => ({ ...current, edges: [...current.edges, edge] }));
      const settle = settling({ add: edge });
      // A write, so a second link drawn onto the same bar while the first is
      // still out goes too; refused or failed, it leaves whatever the timeline
      // shows by then.
      void run(`dependency:create:${successor}:${predecessor}`, async (context) => {
        let kept = false;
        try {
          kept = await operations.createDependency(successor, predecessor, revision, context, id);
        } finally {
          settle(kept);
          if (!kept) setWindow((current) => ({ ...current, edges: current.edges.filter((edge) => edge.id !== id) }));
        }
        return kept;
      }, undefined, true).finally(() => settle(false));
    },
    remove(successor: string, predecessor: string) {
      const deleteDependency = operations.deleteDependency;
      const taken = edges.filter(between(successor, predecessor));
      // None while the link is known by its row's Blocked by alone, given back a moment before.
      const ids = taken.flatMap((edge) => edge.id ? [edge.id] : []);
      if (readOnly || !deleteDependency || !pairs.some(([later, earlier]) => later === successor && earlier === predecessor)) return;
      setWindow((current) => ({ ...current, edges: current.edges.filter((edge) => !between(successor, predecessor)(edge)) }));
      const settle = settling({ remove: [successor, predecessor] });
      void run(`dependency:delete:${successor}:${predecessor}`, async (context) => {
        let kept = false;
        try {
          kept = await deleteDependency(ids, revision, context, successor, predecessor);
        } finally {
          settle(kept);
        }
        return kept;
      }, (kept) => {
        if (!kept) setWindow((current) => ({ ...current, edges: [...current.edges.filter((edge) => !between(successor, predecessor)(edge)), ...taken] }));
      }).finally(() => settle(false));
    },
  };
}

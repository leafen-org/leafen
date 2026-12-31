import type { NativeGraphMutation, NativeMetadataMutation, NativePageCreation } from "./nativePageMutationOutbox";

/*
 * The kinds of page change written down on this device beside the outbox store
 * (nativePageMutationLeaving.ts) — as it is made, as its page goes, or past a
 * store it can't have — and how each goes to the store and to the server: a
 * page's structure change, its settings change, and a page made here, which
 * the changes made in it come after. A page made here goes so too: written
 * only into the store, a step that waits for the page's thread, a browser
 * killed at once after "새 페이지" left nothing of the page, and the changes
 * made in it then went with nothing to go into.
 */

export type LeavingPageChange =
  | { kind: "graph"; input: NativeGraphMutation }
  | { kind: "metadata"; input: NativeMetadataMutation }
  | { kind: "creation"; input: NativePageCreation };
// One there was no room for in localStorage, kept in IndexedDB (nativeLeavingOverflow.ts): its place, written when and
// by which tab (leavingKeptElsewhere.ts); `tab`, as the change's.
export type ElsewhereLeavingChange = { kind: "elsewhere"; mutationId: string; pageId?: string; at: number; by?: string; tab?: string };

/** What the page's outbox store takes a change written down as a page went into. */
export interface LeavingChangesStore {
  keepGraph(input: NativeGraphMutation): Promise<unknown>;
  keepMetadata(input: NativeMetadataMutation): Promise<unknown>;
  keepPageCreation(input: NativePageCreation): Promise<unknown>;
  replay(): Promise<unknown>;
}

/** How each kind is sent to the server. */
export interface LeavingChangeSends {
  sendGraph(input: NativeGraphMutation, signal?: AbortSignal): Promise<unknown>;
  sendMetadata(input: NativeMetadataMutation, signal?: AbortSignal): Promise<unknown>;
  sendPageCreation(input: NativePageCreation, signal?: AbortSignal): Promise<unknown>;
}

export function sendLeavingChange(change: LeavingPageChange, sends: LeavingChangeSends, signal?: AbortSignal): Promise<unknown> {
  if (change.kind === "graph") return sends.sendGraph(change.input, signal);
  return change.kind === "metadata" ? sends.sendMetadata(change.input, signal) : sends.sendPageCreation(change.input, signal);
}

export function keepLeavingChange(change: LeavingPageChange, store: LeavingChangesStore): Promise<unknown> {
  if (change.kind === "graph") return store.keepGraph(change.input);
  return change.kind === "metadata" ? store.keepMetadata(change.input) : store.keepPageCreation(change.input);
}

/** The change as the store would keep it, and the name it would have there: what the lane says of one refused (refusedElsewhere.ts). */
export function leavingChangeAsKept({ kind, input }: LeavingPageChange): { entryKey: string; written: unknown } {
  const [name, keptAs] = kind === "graph" ? ["native-graph", "content_graph_mutation"]
    : kind === "metadata" ? ["native-metadata", "page_metadata"] : ["native-page-create", "page_create"];
  return { entryKey: `${name}:${input.mutationId}`, written: { ...input, kind: keptAs } };
}

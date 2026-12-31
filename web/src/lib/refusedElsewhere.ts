import { LeafenApiError } from "@/apiErrors";
import { errorField } from "./errorField";
import type { NativeLaneAnswers } from "./nativeLaneKeeping";
import type { NativeGraphLaneEvent, NativeGraphMutation } from "./nativePageLaneEntries";

// The tabs of a browser send what the device keeps in turns, whichever of
// them made it (nativePageMutationOutbox.ts), and the turn's tab alone hears
// what the server answers. What the server took it tells the others
// (leavingSendsOnce.ts); a refusal it told nobody, and the tab whose change it
// was saw only that the change no longer waited, and took it for saved: a
// row's value went from its page without a word, a row stayed drawn where the
// server had refused to put it, and a form's next save was measured from one
// the server never had. So a turn that drops a change the server refused for
// good tells the other tabs of it, as it was kept and why it was refused, and
// the tab that holds it hears that as its own lane's word of it. It tells them
// before the store lets the change go — one that finds it gone first takes it
// for saved — and none lays it over what it reads from then on, kept there
// still or not (nativePageMutationKeptReads.ts).

type Refused = Extract<NativeGraphLaneEvent, { kind: "rejected" }>;
type Told = Pick<Refused, "error" | "pageId" | "settings" | "written"> & { entryKey: string };

// What a refusal carries beside its message (apiErrors.ts): an error crosses to another tab without its own fields.
const CARRIED = ["code", "status", "reference", "retryAfter", "reason", "causeKey", "targetId", "fields", "keeping"] as const;

let channel: BroadcastChannel | null | undefined;
const listeners = new Set<(refused: Told) => void>();

// Its own channel: on the answers' one a page of an earlier release reads any change named there as taken.
function refusalsChannel() {
  if (channel !== undefined) return channel;
  channel = typeof BroadcastChannel === "function" ? new BroadcastChannel("leafen:change-refusals") : null;
  channel?.addEventListener("message", (event: MessageEvent) => {
    const told = event.data as (Omit<Told, "error"> & { error: Record<string, unknown> }) | null;
    if (typeof told?.entryKey !== "string" || typeof told.pageId !== "string" || !told.error) return;
    const refused = { ...told, error: errorOf(told.error) };
    for (const listener of [...listeners]) listener(refused);
  });
  // Outside a browser (a script running this module) the channel keeps no process alive.
  (channel as { unref?: () => void } | null)?.unref?.();
  return channel;
}

function carriedOf(error: unknown) {
  const carried: Record<string, unknown> = { message: String(errorField(error, "message") ?? "") };
  for (const name of CARRIED) if (errorField(error, name) !== undefined) carried[name] = errorField(error, name);
  return carried;
}

function errorOf({ code, status, reference, ...rest }: Record<string, unknown>): Error {
  return Object.assign(typeof status === "number" ? new LeafenApiError(String(code ?? ""), status, String(reference ?? ""), "") : new Error(), rest);
}

/** Tells the browser's other tabs of a kept change this tab's turn dropped, the server having refused it. */
export function tellRefused({ elsewhere, entryKey, error, pageId, settings, written }: Refused): void {
  if (elsewhere || !entryKey) return;
  try {
    refusalsChannel()?.postMessage({ entryKey, error: carriedOf(error), pageId, ...(settings ? { settings } : {}), written });
  } catch {
    // One that can't be told: the tab holding it shows what the server holds as it reads again.
  }
}

const rowListeners = new Map<string, Set<() => void>>();

/**
 * Tells the open pages of the rows a refused change was of, kept on this
 * device with its writer gone: a lock or an archive pressed while the server
 * was out of reach, which the page shows until it is read again.
 */
export function tellRowsRefused({ written }: Pick<Refused, "written">): void {
  const { rowMove, rowTrash, rowValues } = (written ?? {}) as Partial<NativeGraphMutation>;
  for (const rowId of [...rowTrash?.rowIds ?? [], rowValues?.rowId, rowMove?.rowId]) {
    for (const listener of rowId ? [...rowListeners.get(rowId) ?? []] : []) listener();
  }
}

/** Hears such a refusal of a row's; returns the stop. */
export function onRowRefused(rowId: string, listener: () => void): () => void {
  const listeners = rowListeners.get(rowId) ?? new Set();
  rowListeners.set(rowId, listeners.add(listener));
  return () => {
    listeners.delete(listener);
    if (!listeners.size && rowListeners.get(rowId) === listeners) rowListeners.delete(rowId);
  };
}

/** Hears each kept change another tab's turn dropped, the server having refused it; returns the stop. */
export function onRefusedElsewhere(listener: (refused: Told) => void): () => void {
  refusalsChannel();
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

/**
 * Hears the refusals other tabs met of the changes this tab holds, and tells
 * its lane of each as a turn of its own would: a graph change answered, and
 * the refusal, but to a writer still waiting for its turn, which hears it
 * there (`answers`). `holds` knows this tab's graph changes and pages made;
 * its settings changes and texts kept for the server are marked as they are
 * kept (`waitsHere`). One another tab holds is read back where its page shows.
 */
export function hearRefusedElsewhere({ answers, holds, onGraphLane }: {
  answers: NativeLaneAnswers;
  holds(kind: unknown, pageId: string, mutationId: string): boolean;
  onGraphLane(event: NativeGraphLaneEvent): void;
}) {
  const waiting = new Set<string>();
  const stop = onRefusedElsewhere(({ entryKey, error, pageId, settings, written }) => {
    if (answers.answered(entryKey)) return;
    const awaited = answers.refuse(entryKey, error), mutationId = String(errorField(written, "mutationId") ?? "");
    const kind = errorField(written, "kind");
    // Not this tab's, but it may show what the change made (useRowsKeptMadeShown.ts): the page shown is read again.
    if (!waiting.delete(mutationId) && !awaited && !holds(kind, pageId, mutationId)) return onGraphLane({ kind: "merged", pageId });
    if (kind === "content_graph_mutation") onGraphLane({ kind: "answered", mutationId, pageId, refused: true, error, elsewhere: true });
    if (!awaited) onGraphLane({ kind: "rejected", elsewhere: true, error, pageId, ...(settings ? { settings } : {}), written });
  });
  return {
    stop,
    /** Marks a change that stays kept here as this tab's, once what it was handed in for settles. */
    async waitsHere<Delivery extends { state: string }>({ mutationId }: { mutationId: string }, delivered: Promise<Delivery>): Promise<Delivery> {
      const delivery = await delivered;
      if (delivery.state === "kept" || delivery.state === "deferred") waiting.add(mutationId);
      return delivery;
    },
  };
}

import { useEffect, useRef } from "react";
import { collaborationStatusMessage, type CollaborationState } from "@/lib/collaborationStatus";
import type { ProductStatusSink } from "@/lib/productStatus";

/**
 * What the drawn page's room says. Losing the connection is the sync badge's
 * to say; a local storage or recovery failure is an error to read, and its
 * recovery a notice. The room back after it went away — the server back —
 * sends what the outbox kept. A page's first sync is no coming back: what
 * was kept goes with the start's own turn (useNativeSyncStatus.ts) and with
 * the server answering again, and a turn more as the page opened only read
 * this device's store a second time (2026-12-09: a page opened from its
 * address read the outbox, the old changes and the page copies twice).
 */
export function useOpenBodyStatus({ announce, drawnPageId, flushPending, state }: {
  announce: ProductStatusSink;
  drawnPageId: string | null;
  flushPending(): Promise<void>;
  state: CollaborationState;
}) {
  const room = useRef({ pageId: null as string | null, synced: false, lost: false });
  useEffect(() => {
    if (!drawnPageId) return;
    if (room.current.pageId !== drawnPageId) room.current = { pageId: drawnPageId, synced: false, lost: false };
    if (state.status === "storage-error" || state.status === "recovery-error") {
      announce(collaborationStatusMessage(state) ?? "", "error");
    } else if (state.status === "storage-recovered") {
      announce(collaborationStatusMessage(state) ?? "", "default");
    }
    if (state.status === "synced") {
      if (room.current.lost) void flushPending().catch(() => undefined);
      room.current.synced = true;
      room.current.lost = false;
    } else if (room.current.synced && (state.status === "disconnected" || state.status === "connecting")) {
      room.current.lost = true;
    }
    // Only a change of the room's state or of the page drawn is heard here.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [state.diagnosticReference, state.status, drawnPageId]);
}

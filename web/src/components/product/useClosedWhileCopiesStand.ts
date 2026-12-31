import { useCallback, useEffect, useState, useSyncExternalStore } from "react";
import { onServerRestored, onServerWentOn, serverWasRestored } from "@/lib/dataEpoch";
import { readPageSinceEpochChange } from "@/lib/dataEpochChange";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { useAccessRevision } from "@/lib/workspaceChangeCheck";
import type { Session } from "@/types";

// The pages the server let the person read as its data is now, by the history that is in.
const openSince = new Set<string>();

/**
 * Whether the page on screen was taken away from its reader while this
 * device's copies stand: once a backup was restored, the screens show their
 * copies and read none of them again until the person answers what becomes of
 * them (lib/readsKeptHere.ts), so a page whose sharing was taken away after
 * the restore went on showing, for as long as the question waited. The server
 * is asked of the open page alone, as it opens and as the person's access
 * changes. One the data as restored doesn't have, or doesn't let them read,
 * stands as before: they may have written there after the backup. The copies
 * stay where they are: what the person wrote in a page taken away is still
 * named by the question, and copied or saved from it (ServerRestoredDialog),
 * and a page opened to them again shows as it was. A database opened alone is
 * asked of by its own ID: shared on its own, it is open while its page isn't.
 */
export function useClosedWhileCopiesStand(session: Session, openPageId: string | null, databaseId?: string | null): boolean {
  const pageId = openPageId && (databaseId || openPageId);
  const userId = session.user.id;
  const follow = useCallback((changed: () => void) => {
    const stops = [onServerRestored(userId, changed), onServerWentOn(userId, changed)];
    return () => stops.forEach((stop) => stop());
  }, [userId]);
  const copiesStand = useSyncExternalStore(follow, () => serverWasRestored(userId), () => false);
  const accessRevision = useAccessRevision();
  const [closed, setClosed] = useState<string | null>(null);
  useEffect(() => {
    if (!copiesStand || !pageId) return undefined;
    const controller = new AbortController();
    let stopWaiting: (() => void) | undefined;
    const ask = () => {
      stopWaiting?.();
      stopWaiting = undefined;
      void readPageSinceEpochChange(session, pageId, controller.signal).then(({ epoch, page }) => {
        if (controller.signal.aborted) return;
        const here = `${epoch}/${userId}/${pageId}`;
        if (page === "open") openSince.add(here);
        setClosed(page === "taken" || page === "closed" && openSince.has(here) ? pageId : null);
      }, () => {
        if (!controller.signal.aborted) stopWaiting = retryWhenServerMayAnswer(ask);
      });
    };
    ask();
    return () => { controller.abort(); stopWaiting?.(); };
  }, [accessRevision, copiesStand, pageId, session, userId]);
  return copiesStand && closed !== null && closed === pageId;
}

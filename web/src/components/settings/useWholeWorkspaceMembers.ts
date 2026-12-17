import { useEffect, useRef, useState } from "react";

import {
  listAllWorkspaceMembers,
  type WorkspaceMemberDirectorySnapshot,
} from "@/lib/workspaceMemberDirectoryTransport";
import type { Session } from "@/types";
import type { WorkspaceMemberDirectoryItem } from "@/workspaceMembershipWire.generated";

/** How long a read that failed waits before it is made again, longer each time up to the most. */
const READ_AGAIN = 1_000;
const READ_AGAIN_MOST = 15_000;

/**
 * Every member of the workspace, for what needs them all — the groups tab's
 * names and choices, the add window's "already here", the imported people's
 * choices: the people read's own list when it holds everyone, else read
 * whole only once something asks (`wanted`), and again as the people are
 * read again, the list before kept meanwhile. A read that fails is made
 * again while something still asks. The members tab itself never waits for
 * it. Null until in hand.
 */
export function useWholeWorkspaceMembers({ session, workspaceId, snapshot, wanted }: {
  session: Session;
  workspaceId: string;
  snapshot: WorkspaceMemberDirectorySnapshot | null;
  wanted: boolean;
}): WorkspaceMemberDirectoryItem[] | null {
  const inHand = snapshot && !snapshot.membersNext ? snapshot.members : null;
  const revision = snapshot?.authorityRevision ?? -1;
  const [read, setRead] = useState<{ place: string; key: string; members: WorkspaceMemberDirectoryItem[] } | null>(null);
  const place = `${session.user.id}\u0000${workspaceId}`;
  const key = `${place}\u0000${revision}`;
  const needed = Boolean(snapshot) && !inHand && wanted;
  // The reads that failed in a row, each made again after a wait.
  const [failures, setFailures] = useState(0);
  const readKey = useRef("");
  readKey.current = read?.key ?? "";
  useEffect(() => {
    // Read once for each reading of the people, however often it is asked for.
    if (!needed || readKey.current === key) return;
    const controller = new AbortController();
    let again = 0;
    const identity = { sessionIdentity: session.user.id, userId: session.user.id, workspaceId, requestGeneration: 1 };
    void listAllWorkspaceMembers({
      session, sessionIdentity: session.user.id, workspaceId, requestGeneration: 1, signal: controller.signal,
      current: () => identity,
    }).then((whole) => {
      if (controller.signal.aborted) return;
      setRead({ place, key, members: whole.members });
      setFailures(0);
    }, () => {
      if (controller.signal.aborted) return;
      again = window.setTimeout(() => setFailures((count) => count + 1), Math.min(READ_AGAIN * 2 ** failures, READ_AGAIN_MOST));
    });
    return () => {
      window.clearTimeout(again);
      controller.abort();
    };
  }, [failures, key, needed, place, session, workspaceId]);
  if (inHand) return inHand;
  // Read again after a change, the list before it is kept meanwhile.
  return read && read.place === place ? read.members : null;
}

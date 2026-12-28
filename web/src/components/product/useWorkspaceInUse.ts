import { useEffect } from "react";

import { rememberWorkspace } from "@/lib/landingWorkspace";
import { useQuickSearchWorkspace } from "@/lib/quickSearchPlace";
import { isQuickSearchWindow } from "@/lib/quickSearchWindow";
import type { Workspace } from "@/types";
import { tellTab } from "../../../../shared-web/src/tabState";

/**
 * The workspace shown is the one the person uses: this browser opens with it
 * the next time (landingWorkspace.ts), and in the app's window the tab says
 * it of its page, for the command search to look there. That search's own
 * window opens the person no workspace: it goes to the one they are in.
 */
export function useWorkspaceInUse({ refresh, select, userId, workspaceId, workspaces }: {
  /** Reads the list again and answers its workspaces. */
  refresh: () => Promise<readonly Workspace[]>;
  select: (workspaceId: string) => void;
  userId: string;
  workspaceId: string | null;
  workspaces: readonly Workspace[];
}): void {
  useEffect(() => {
    if (!workspaceId || isQuickSearchWindow()) return;
    rememberWorkspace(userId, workspaceId);
    tellTab({ workspace: workspaceId });
  }, [userId, workspaceId]);
  useQuickSearchWorkspace(workspaceId, async (wanted) => {
    const listed = (list: readonly Workspace[]) => list.some(({ id }) => id === wanted);
    // One made or joined a moment ago isn't in the list here yet.
    if (!listed(workspaces) && !listed(await refresh().catch(() => []))) return false;
    select(wanted);
    return true;
  });
}

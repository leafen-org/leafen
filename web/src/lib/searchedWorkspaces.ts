import type { Workspace } from "@/types";

/**
 * Whether the person reaches more than one workspace their search window
 * searches (components/search/searchScope.ts) — an app's own workspace aside —
 * as the start-up read says: the window's globe and the preferences' switch
 * that turns it, and the settings search's row for that switch, are theirs
 * alone.
 */
let several = false;

export function noteSearchedWorkspaces(workspaces: readonly Pick<Workspace, "appInstallId">[] = []) {
  several = workspaces.filter((workspace) => !workspace.appInstallId).length > 1;
}

export function searchReachesSeveralWorkspaces() {
  return several;
}

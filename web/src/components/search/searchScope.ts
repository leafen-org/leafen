import { useCallback, useEffect, useMemo, useState } from "react";
import type { Session, Workspace } from "@/types";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { saveSearchAllWorkspaces, useDisplayPreferences } from "@/lib/displayPreferences";
import { createNativeTeamspaceBrowser } from "@/lib/nativeTeamspaceBrowser";
import { currentKeptTeamspaces, keepTeamspaces, readKeptTeamspaces, readTeamspacesShared, readWorkspaceTeamspaces } from "@/lib/workspaceTeamspaces";
import type { SearchFilters } from "./searchFilterModel";

/**
 * Where the search window searches: every workspace the person reaches, or
 * the one open. The globe at the window's top turns it, as the preview's
 * button beside it turns the preview, on — every workspace — until the person
 * turns it off; their account keeps the choice on every device, whether or
 * not the window keeps its filters (lib/displayPreferences.ts — the switch
 * under 내 설정 › 검색 changes it too). This is a difference from Notion,
 * whose search keeps to the workspace open and has no such button: a person
 * with one workspace sees neither the button nor any workspace's name. A
 * teamspace or a page chosen to search within is in the workspace open, so it
 * keeps the search there, the globe staying on and saying so. The server
 * searches the workspaces side by side and answers once
 * (workspace_search_everywhere.go).
 */
export type SearchScope = {
  /** The person reaches more than one workspace: the globe shows, and rows of the others name theirs. */
  several: boolean;
  /** The globe is on: the person searches every workspace. */
  all: boolean;
  /** The globe is on, but a teamspace or a page chosen keeps the search to the workspace open. */
  narrowed: boolean;
  /** The server is asked to search every workspace. */
  everywhere: boolean;
  /** The workspaces searched other than the one open. */
  others: ReadonlySet<string>;
  /** The other workspaces' names, which their rows' place lines start with. */
  names: ReadonlyMap<string, string>;
  /** The other workspaces' teamspaces as this device last read them, the place of a page at a teamspace's top. */
  teamspaces: readonly { id: string; name: string }[];
  /** Names the scope in a search's key, so a change of it searches again. */
  key: string;
  /** The globe pressed: shown at once, the account keeping it after. */
  toggle: () => void;
};

const NONE: readonly Workspace[] = [];

export function useSearchScope(session: Session, workspace: Workspace, filters: SearchFilters): SearchScope {
  const listed = useProductPagesSelect((product) => product?.workspaces) ?? NONE;
  const { searchAllWorkspaces } = useDisplayPreferences();
  // The workspaces the person's list shows, an app's own aside, as the server searches them (personSearchWorkspaces).
  const reached = useMemo(() => listed.filter((item) => !item.appInstallId && item.id !== workspace.id), [listed, workspace.id]);
  const several = reached.length > 0;
  const all = several && searchAllWorkspaces;
  const narrowed = all && (filters.teamspaces.length > 0 || filters.inPages.length > 0);
  const everywhere = all && !narrowed;
  const others = useMemo(() => new Set(everywhere ? reached.map((item) => item.id) : []), [everywhere, reached]);
  const names = useMemo(() => new Map(reached.map((item) => [item.id, item.name] as const)), [reached]);
  // A page at the top of another workspace's teamspace is placed by its teamspace, as the open one's: their teamspaces as this
  // device last read them, read where it hasn't or the workspace's have changed since, as its sidebar reads them (a guest reads none).
  const [teamspacesRead, setTeamspacesRead] = useState(0);
  useEffect(() => {
    const revision = (item: Workspace) => item.permissionCursor ?? item.teamspaceRevision;
    const kept = (item: Workspace) => revision(item) === undefined ? readKeptTeamspaces(session.user.id, item.id)
      : currentKeptTeamspaces(session.user.id, item.id, revision(item));
    const unread = everywhere ? reached.filter((item) => !item.guest && !kept(item)) : [];
    if (!unread.length) return;
    let current = true;
    void Promise.all(unread.map(async (item) => {
      const context = { generation: 1, session, workspaceId: item.id };
      const read = await readTeamspacesShared(`${session.user.id}\u0000${item.id}\u0000${revision(item)}`,
        () => readWorkspaceTeamspaces(createNativeTeamspaceBrowser({ getContext: () => context }))).catch(() => null);
      if (read) keepTeamspaces(session.user.id, item.id, read);
    })).then(() => { if (current) setTeamspacesRead((count) => count + 1); });
    return () => { current = false; };
  }, [everywhere, reached, session]);
  const teamspaces = useMemo(() => everywhere ? reached.flatMap((item) => readKeptTeamspaces(session.user.id, item.id)?.teamspaces ?? []) : [],
    // Read again once the others' teamspaces are.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [everywhere, reached, session.user.id, teamspacesRead]);
  const toggle = useCallback(() => {
    void saveSearchAllWorkspaces(session, !searchAllWorkspaces).catch(() => undefined);
  }, [searchAllWorkspaces, session]);
  return { several, all, narrowed, everywhere, others, names, teamspaces, key: everywhere ? "\u0000everywhere" : "", toggle };
}

/** The search's filter parameters with its scope: every workspace, where it searches them. */
export function searchScopeParams(params: Record<string, string>, scope: Pick<SearchScope, "everywhere">) {
  return scope.everywhere ? { ...params, everywhere: "true" } : params;
}

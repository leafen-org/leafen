import { useCallback, useEffect, useRef, useState } from "react";
import { PAGES_PATH, replaceRoute } from "@/lib/router";
import { notePageWorkspace, workspaceOfPage } from "@/lib/workspaceLeaving";
import type { Page, Workspace } from "@/types";

/**
 * Leaving a workspace this tab deleted, or that the person left in it: the
 * remaining workspace's home takes the address, and an address of the deleted
 * one (the back button's) says the workspace was deleted rather than offering
 * to ask for a page nobody has (2026-10-16: the deleted page's address stayed,
 * with "page not found" and a request for access). The home of one the person
 * is no longer in — left here or in another window, or taken out of it by
 * someone else while it was open — says that; a page in it is another's still,
 * and can be asked for.
 */
export function useDeletedWorkspaces({ pages, workspaces, leave }: {
  pages: readonly Page[];
  workspaces: readonly Workspace[];
  /** Reads the list again and closes what showed the workspace gone. */
  leave: () => Promise<void>;
}) {
  // The list drops a workspace as soon as its deletion starts, so what was
  // in it is kept from before: each page's workspace (lib/workspaceLeaving.ts)
  // and each workspace's name.
  const workspaceNames = useRef(new Map<string, string>());
  useEffect(() => {
    for (const page of pages) notePageWorkspace(page.id, page.workspaceId);
  }, [pages]);
  useEffect(() => {
    for (const workspace of workspaces) workspaceNames.current.set(workspace.id, workspace.name);
  }, [workspaces]);
  const [deleted, setDeleted] = useState<ReadonlyMap<string, string>>(() => new Map());

  // From the list without the workspace to the address moved off it, its
  // address shows the home it moves to: said there for that one frame, "you
  // are no longer in it" read as a refusal of what was just done.
  const [leaving, setLeaving] = useState(false);
  const leaveForHome = useCallback(async () => {
    setLeaving(true);
    try {
      await leave();
      replaceRoute(PAGES_PATH);
    } finally {
      setLeaving(false);
    }
  }, [leave]);

  const leaveDeleted = useCallback(async (workspaceId: string) => {
    setDeleted((current) => new Map(current).set(workspaceId, workspaceNames.current.get(workspaceId) ?? ""));
    await leaveForHome();
  }, [leaveForHome]);

  /** The deleted workspace's name for a page that was in it, or for its Home's own address (/p/ and its ID), or undefined. */
  const deletedWorkspaceName = useCallback((pageId: string | null) => {
    const workspaceId = pageId ? workspaceOfPage(pageId) ?? (deleted.has(pageId) ? pageId : undefined) : undefined;
    return workspaceId === undefined ? undefined : deleted.get(workspaceId);
  }, [deleted]);

  /** The name of a workspace the person was in as this tab showed it and is no longer, for its Home's own address, or undefined. */
  const leftWorkspaceName = (pageId: string | null) => {
    if (!pageId || deleted.has(pageId) || workspaces.some((workspace) => workspace.id === pageId)) return undefined;
    return workspaceNames.current.get(pageId);
  };

  return {
    leaveDeleted,
    /** The person left the workspace shown: the list is read before the address moves, as the pages' start is the home of the one shown, the one left until then. */
    leaveLeft: leaveForHome,
    leaving, deletedWorkspaceName, leftWorkspaceName,
  };
}

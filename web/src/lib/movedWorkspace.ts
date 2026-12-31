import { useSyncExternalStore } from "react";
import { i18next } from "@/i18n";
import { pageHref } from "@/lib/navigation";
import { openMovedServer } from "@/lib/profileSwitch";
import { routeInfoFromPath } from "@/lib/router";
import type { Workspace } from "@/types";
import { appToastStack } from "./productToast";
import { announceAccessChange } from "./workspaceChangeCheck";

/**
 * A workspace moving or moved to another server takes no changes here
 * (the server's workspace_moved_answer.go). Its row in the workspace list says
 * so, read again as the server's change socket tells of it: the band over the
 * workspace says it from there, and every way to make something in it asks
 * `refusedAsMoved` first, one rule at the few places everything made passes.
 * Before, a new page opened as ever, and some seconds later it was said to be
 * deleted, what was written in it gone.
 */
export type WorkspaceStanding = { state: "sending" | "moved"; movedTo: string };

const standings = new Map<string, WorkspaceStanding>();

/** What a workspace's row says of its move, or null for one that stays. */
export function workspaceStandingOf(workspace: Pick<Workspace, "moveState" | "movedTo"> | null | undefined): WorkspaceStanding | null {
  return workspace?.moveState ? { state: workspace.moveState, movedTo: workspace.movedTo ?? "" } : null;
}

const listeners = new Set<() => void>();
const follow = (listener: () => void) => {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
};

/**
 * Notes the workspaces' standing as the list on screen says it. One changed —
 * a move begun, ended or called back — is told to the open pages at once, and
 * they ask what the person may do on them now.
 */
export function noteWorkspaceStandings(workspaces: readonly Workspace[]): void {
  const before = new Map(standings);
  standings.clear();
  for (const workspace of workspaces) {
    const standing = workspaceStandingOf(workspace);
    if (standing) standings.set(workspace.id, standing);
  }
  if (before.size === standings.size && [...standings].every(([id, { state }]) => before.get(id)?.state === state)) return;
  for (const listener of [...listeners]) listener();
  announceAccessChange();
}

/** The new server's address, where there is one to open. */
export function movedAddress(standing: WorkspaceStanding | null): string {
  return standing?.state === "moved" && /^https?:\/\//u.test(standing.movedTo) ? standing.movedTo : "";
}

// What a page's address says of how it is shown: the view, and the page opened over it and in what.
const SHOWN_BY = ["v", "p", "pm"];

/**
 * Where the page on screen is on the new server: moved, a page keeps its ID,
 * and its views and the pages in it theirs. Its front page from anywhere else.
 */
export function movedPlace(): string {
  const route = routeInfoFromPath(window.location.pathname);
  if (route.kind !== "page") return "";
  const here = new URLSearchParams(window.location.search);
  return pageHref(route.pageId, new URLSearchParams(SHOWN_BY.flatMap((name) => here.has(name) ? [[name, here.get(name) ?? ""]] : [])));
}

/** Opens a moved workspace's new server at the page on screen. */
export function openMovedWorkspace(address: string): void {
  openMovedServer(address, movedPlace());
}

/** What the band over a moved workspace says, and why a change in it is refused: where it is now, spelled out. */
export function movedWords(standing: WorkspaceStanding): string {
  const address = movedAddress(standing);
  return standing.state !== "moved" ? i18next.t("app:serverMoved.workspaceSending")
    : address ? i18next.t("app:serverMoved.workspaceAt", { address }) : i18next.t("app:serverMoved.workspace");
}

/** Whether the workspace takes no changes here. */
export function movedNow(workspaceId: string | null | undefined): boolean {
  return Boolean(workspaceId && standings.has(workspaceId));
}

/** Where the workspace's move stands, followed; "" for one that stays. */
export function useMoveStanding(workspaceId: string | null | undefined): WorkspaceStanding["state"] | "" {
  return useSyncExternalStore(follow, () => (workspaceId ? standings.get(workspaceId)?.state : undefined) ?? "", () => "");
}

/** Whether nothing can be made in the workspace here, which this then says, with its new server to open. */
export function refusedAsMoved(workspaceId: string | null | undefined): boolean {
  const standing = workspaceId ? standings.get(workspaceId) : undefined;
  if (!standing) return false;
  const address = movedAddress(standing);
  appToastStack()?.notify(movedWords(standing), "error",
    address ? { label: i18next.t("app:serverMoved.open"), onClick: () => openMovedWorkspace(address) } : undefined);
  return true;
}

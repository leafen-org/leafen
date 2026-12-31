import type { Workspace } from "@/types";

// A guest manages nothing of a workspace.
export function canManageNativeWorkspace(workspace: Pick<Workspace, "role" | "guest">): boolean {
  return workspace.role !== "member" && workspace.guest !== true;
}

// Its owners make a workspace's groups, and so do its members but the
// restricted, each keeping the ones they made.
export function canMakeNativeWorkspaceGroups(workspace: Pick<Workspace, "role" | "guest" | "restricted" | "moveState">): boolean {
  return canManageNativeWorkspace(workspace) || workspace.guest !== true && workspace.restricted !== true && !workspace.moveState;
}

// A restricted member ("제한된 멤버") makes no teamspace; the
// others may unless the workspace keeps it to its owner, or moved to another
// server, or is on its way there.
export function canCreateNativeTeamspace(workspace: Pick<Workspace, "role" | "guest" | "restricted" | "moveState">, ownersOnlyCreate: boolean | undefined): boolean {
  return workspace.restricted !== true && !workspace.moveState && (!ownersOnlyCreate || canManageNativeWorkspace(workspace));
}

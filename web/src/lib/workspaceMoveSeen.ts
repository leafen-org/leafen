import type { WorkspaceMoveOut } from "@/workspaceMoveApi";

/**
 * A workspace's move as its settings last read it, told to the band over the
 * workspace (ServerMovedNotice), which reads it only as the workspace opens
 * and the window comes back: once its owner says the workspace is used here
 * again, the band doesn't go on saying that nothing can be changed.
 */
type Seen = (workspaceId: string, move: WorkspaceMoveOut) => void;

const listeners = new Set<Seen>();

export function onWorkspaceMoveSeen(listener: Seen): () => void {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

export function workspaceMoveSeen(workspaceId: string, move: WorkspaceMoveOut): void {
  for (const listener of listeners) listener(workspaceId, move);
}

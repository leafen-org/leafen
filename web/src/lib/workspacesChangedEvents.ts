// A workspace of the person's changed elsewhere — its name or icon, or where
// its move to another server stands: begun, waiting, ended, called back, by
// another window or their agent —, which the workspace's change socket tells
// of (useWorkspaceChangeFollow.ts), or may have while this screen heard
// nothing. The list is read again there; an open settings part that draws
// more of one than the list says reads it again too (WorkspaceMoveSetting.tsx).

const WORKSPACES_CHANGED_EVENT = "leafen:workspaces-changed";

export function announceWorkspacesChanged() {
  if (typeof window === "undefined") return;
  window.dispatchEvent(new Event(WORKSPACES_CHANGED_EVENT));
}

export function onWorkspacesChanged(listener: () => void): () => void {
  if (typeof window === "undefined") return () => {};
  window.addEventListener(WORKSPACES_CHANGED_EVENT, listener);
  return () => window.removeEventListener(WORKSPACES_CHANGED_EVENT, listener);
}

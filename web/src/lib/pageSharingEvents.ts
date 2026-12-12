import { useSyncExternalStore } from "react";

// A page's sharing changed elsewhere — by an agent, in another tab or on
// another device — while the workspace is open: its change socket says so
// (useWorkspaceChangeFollow.ts; page_sharing_follow.go), and what shows a
// page's sharing reads it again: an open share window
// (pageShareEvents.ts useShareReadAgain) and the published pages in settings
// (PublicPagesSection.tsx), so an open share window follows within a second.
// It says only that some page's sharing there changed.
// (2026-11-29: a teamspace's role on a page changed through the API, or its
// web link turned on, left the open share window as it was until it was
// opened again.)

let revision = 0;
const listeners = new Set<() => void>();

/** Says a page's sharing in the open workspace changed elsewhere. */
export function announcePageSharingChanged() {
  revision += 1;
  for (const listener of listeners) listener();
}

const followPageSharing = (listener: () => void) => {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
};

/** A count that moves each time a page's sharing changed elsewhere. */
export function usePageSharingRevision(): number {
  return useSyncExternalStore(followPageSharing, () => revision, () => 0);
}

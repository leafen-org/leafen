// Whether the server takes changes moved — a paired primary paused, cut off
// from its backup place, or going on again; its data moved to the server that
// took it over — which the workspace's change socket tells of
// (useWorkspaceChangeFollow.ts): the band over the screens reads it again at
// once rather than at its next look (ServerMovedNotice.tsx).

const SERVER_STANDING_CHANGED_EVENT = "leafen:server-standing-changed";

export function announceServerStandingChanged() {
  if (typeof window === "undefined") return;
  window.dispatchEvent(new Event(SERVER_STANDING_CHANGED_EVENT));
}

export function onServerStandingChanged(listener: () => void): () => void {
  if (typeof window === "undefined") return () => {};
  window.addEventListener(SERVER_STANDING_CHANGED_EVENT, listener);
  return () => window.removeEventListener(SERVER_STANDING_CHANGED_EVENT, listener);
}

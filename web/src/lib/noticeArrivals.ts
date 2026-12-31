// A new notice for the person reaches an open screen through its waiting
// workspace check (useWorkspaceChangeFollow, workspace_page_list_wait.go):
// the inbox's badge and an open inbox read again at once. A notice the badge
// learns of another way — a comment on the open page, the app coming back,
// its half-minute ask — reaches an open inbox as the badge's count changing
// (2026-10-26: a notice that came while the tab was hidden showed in the badge
// and not in the open inbox; 2026-10-27: a withdrawn mention left the badge
// and stayed in the open inbox).

const NOTICE_ARRIVAL_EVENT = "leafen:notice-arrival";
const UNREAD_CHANGE_EVENT = "leafen:inbox-unread-change";

function announce(name: string, workspaceId: string) {
  if (typeof window === "undefined") return;
  window.dispatchEvent(new CustomEvent<string>(name, { detail: workspaceId }));
}

function follow(name: string, listener: (workspaceId: string) => void): () => void {
  if (typeof window === "undefined") return () => {};
  const handle = (event: Event) => {
    const detail = (event as CustomEvent<string>).detail;
    if (typeof detail === "string") listener(detail);
  };
  window.addEventListener(name, handle);
  return () => window.removeEventListener(name, handle);
}

/** Tells the inbox readers a notice came for the person in a workspace. */
export function announceNoticeArrival(workspaceId: string) {
  announce(NOTICE_ARRIVAL_EVENT, workspaceId);
}

/** Follows the notices that come for the person, by their workspace. */
export function onNoticeArrival(listener: (workspaceId: string) => void): () => void {
  return follow(NOTICE_ARRIVAL_EVENT, listener);
}

/** Tells an open inbox the badge found another unread count than it had. */
export function announceUnreadCountChange(workspaceId: string) {
  announce(UNREAD_CHANGE_EVENT, workspaceId);
}

/** Follows the badge's count changing, by workspace. */
export function onUnreadCountChange(listener: (workspaceId: string) => void): () => void {
  return follow(UNREAD_CHANGE_EVENT, listener);
}

const OWN_UNREAD_CHANGE_EVENT = "leafen:inbox-own-unread-change";

/** What the person's own hand in the inbox did to its unread count: by how many it changed, or that none is left. */
export type OwnUnreadChange = { workspaceId: string; by: number | "none" };

/**
 * Tells the badge what the person just did to a line of the open inbox — read,
 * put back to unread, archived — as the line shows it, its write already held
 * as on its way (ownWritesInFlight.ts), so the count and the line change in
 * one go (2026-12-28: the badge followed its line two seconds later).
 */
export function announceOwnUnreadChange(change: OwnUnreadChange) {
  if (typeof window === "undefined") return;
  window.dispatchEvent(new CustomEvent<OwnUnreadChange>(OWN_UNREAD_CHANGE_EVENT, { detail: change }));
}

/** Follows what the person's own hand in the inbox does to its unread count. */
export function onOwnUnreadChange(listener: (change: OwnUnreadChange) => void): () => void {
  if (typeof window === "undefined") return () => {};
  const handle = (event: Event) => listener((event as CustomEvent<OwnUnreadChange>).detail);
  window.addEventListener(OWN_UNREAD_CHANGE_EVENT, handle);
  return () => window.removeEventListener(OWN_UNREAD_CHANGE_EVENT, handle);
}

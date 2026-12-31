import { useSyncExternalStore } from "react";
import type { PageGuestLink } from "@/accessRequestWire.generated";
import { api } from "@/api";
import type { Session } from "@/types";

// The guest invite links as a list outside their pages' share windows has
// them (page_guest_links_listed.go): read whole, window after window, since
// one left out lets people in unseen till it expires.

let revision = 0;
const listeners = new Set<() => void>();
const follow = (listener: () => void) => {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
};

/** A count that moves each time a link is turned off here, for the lists that show it. */
export const useGuestLinksRevision = () => useSyncExternalStore(follow, () => revision, () => 0);

/** Every link of the workspace the person may turn off, newest first. */
export async function readWorkspaceGuestLinks(session: Session, workspaceId: string, signal?: AbortSignal): Promise<PageGuestLink[]> {
  const links: PageGuestLink[] = [];
  let cursor = "";
  do {
    const list = await api.listWorkspacePageGuestLinks(session, workspaceId, signal, cursor);
    links.push(...list.links.filter((link) => !links.some((read) => read.id === link.id)));
    cursor = list.nextCursor ?? "";
  } while (cursor);
  return links;
}

/** Turns one off: no one gets in by it after, and those already in stay. */
export async function turnOffGuestLink(session: Session, linkId: string) {
  await api.revokePageGuestLink(session, linkId);
  revision += 1;
  for (const listener of listeners) listener();
}

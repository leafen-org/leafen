import { request } from "@/apiTransport";
import { newId } from "@/lib/ids";
import type { PublicMutationPrincipalType } from "@/publicMutationWire.generated";
import type { Session } from "@/types";
import { databaseShareSubject, publicMutationService } from "./publicMutationService";

/**
 * A page the shared page links to that someone just invited can't open, which the sharer may share; a linked view's
 * database inside a page is listed alone, its `page` the page it is in, and shared alone (database_share_window.go).
 */
export type ShareLinkedClosedPage = { id: string; title: string; icon: string; iconType: string; kind: string; page?: string };

/** Whom a share went to, as the window chose them. */
export type ShareLinkedPrincipal = { principalType: PublicMutationPrincipalType; principalId: string };

const shareable = (principal: ShareLinkedPrincipal) => principal.principalType === "user" || principal.principalType === "email";

/**
 * The pages page `pageId` links to that one of the people it was just shared
 * with can't open and the sharer may share (the server's
 * page_share_linked_closed.go); none for a share to a group or the workspace.
 */
export async function readShareLinkedClosed(session: Session, pageId: string, principals: readonly ShareLinkedPrincipal[], signal?: AbortSignal) {
  const asked = principals.filter(shareable);
  if (!asked.length) return [];
  const query = asked.map((principal) => `principal=${encodeURIComponent(`${principal.principalType}:${principal.principalId}`)}`).join("&");
  const answer = await request<{ pages: ShareLinkedClosedPage[] }>(`/pages/${encodeURIComponent(pageId)}/share-linked-closed?${query}`,
    { signal }, session);
  return answer.pages ?? [];
}

/**
 * Lets each of the people read each page, one share after another on each
 * page's own sharing, as its share window would add them; resolves how many
 * shares were refused.
 */
export async function shareLinkedPagesToRead(session: Session, pages: readonly ShareLinkedClosedPage[], principals: readonly ShareLinkedPrincipal[]) {
  let refused = 0;
  const controller = new AbortController();
  for (const page of pages) {
    for (const principal of principals.filter(shareable)) {
      try {
        const subject = page.page ? databaseShareSubject(page.page, page.id) : page.id;
        const { state } = await publicMutationService.state(session, subject, controller.signal);
        await publicMutationService.mutate(session, subject, {
          requestId: newId(), expectedRevision: state.revision, action: "grant_permission",
          principalType: principal.principalType, principalId: principal.principalId, role: "view",
        }, controller.signal);
      } catch {
        refused += 1;
      }
    }
  }
  return refused;
}

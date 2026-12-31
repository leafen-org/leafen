import { PUBLIC_CONTENT_CHANGED_EVENT } from "@/components/page/pageShareEvents";
import { publicMutationActions } from "@/publicMutationWire.generated";
import type { Session } from "@/types";
import { newId } from "./ids";
import { databaseShareSubject, publicMutationService } from "./publicMutationService";

/** Takes a page, or its database shown alone, off the web: its site down, or its web link off. */
export async function takeOffWeb(session: Session, page: { pageId: string; databaseId?: string }, which: "site" | "link") {
  const signal = new AbortController().signal;
  const subject = page.databaseId ? databaseShareSubject(page.pageId, page.databaseId) : page.pageId;
  const { state } = await publicMutationService.state(session, subject, signal);
  await publicMutationService.mutate(session, subject, which === "site"
    ? { requestId: newId(), expectedRevision: state.revision, action: publicMutationActions.unpublishSite }
    : { requestId: newId(), expectedRevision: state.revision, action: publicMutationActions.setWebSharing, enabled: false }, signal);
  window.dispatchEvent(new Event(PUBLIC_CONTENT_CHANGED_EVENT));
}

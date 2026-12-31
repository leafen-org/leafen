import { useEffect, useState } from "react";
import { publishingOffIn, type TurnedOff } from "@/lib/pageTurnedOff";
import { publicMutationService } from "@/lib/publicMutationService";
import type { Session } from "@/types";

/**
 * What keeps the form's page off the web — its organization's DLP policy
 * ("Block public web sharing") or its sharing security's switch, or its
 * teamspace's — as the page's share window reads it: null while it may go
 * there. A web form is then refused and not served, so "양식 공유" says so as
 * the page's share window does, and offers the web no more. Null until the
 * answer comes, and where it can't be read: the server refuses the change
 * anyway.
 */
export function useFormPublishingOff(session: Session | null, pageId: string) {
  const [off, setOff] = useState<TurnedOff>(null);
  useEffect(() => {
    if (!session || !pageId) return;
    const controller = new AbortController();
    publicMutationService.summary(session, pageId, controller.signal)
      .then(({ state }) => { if (!controller.signal.aborted) setOff(publishingOffIn(state)); })
      .catch(() => undefined);
    return () => controller.abort();
  }, [session, pageId]);
  return off;
}

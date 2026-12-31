import { useEffect, useRef, type MutableRefObject } from "react";
import * as Y from "yjs";
import { listYgoRecoveryLocalEdits } from "@/offline";
import type { Session } from "@/types";
import { onPageTextCopied, tellPageTextGone } from "./pageGoneNotice";
import type { RefusedEditsHeard } from "./refusedTextLetGo";
import { serverLacks } from "./serverTextLacks";

/**
 * Tells of what was written on a page as its workspace left for another
 * server and reached neither: typed away from the server, or on a line too
 * slow for the moment the workspace went on taking what was on its way (the
 * server's workspace_move_gather.go). The page showed it like the rest, for
 * good, under a band that said only that the workspace had moved. It stays on
 * the page and in the page's copy here until it is copied, told of each time
 * the page opens; copied, the page shows what the server holds. An edit with
 * no line of theirs to copy — words taken out — is let go at once, and said.
 */
export function useMovedTextTold(input: {
  session: Session | null;
  pageId: string | null;
  document: Y.Doc | null;
  /** The page's workspace moved to another server. */
  moved: boolean;
  onRefusedEdits: MutableRefObject<RefusedEditsHeard | undefined>;
  /** Lets the copy here go: the page opens again from the server's. */
  letGo: () => void;
}) {
  const { session, pageId, document, moved, onRefusedEdits } = input;
  const letGo = useRef(input.letGo);
  letGo.current = input.letGo;
  useEffect(() => {
    if (!moved || !session || !pageId || !document) return;
    let stopped = false;
    void (async () => {
      const unsent = (await listYgoRecoveryLocalEdits(session.user.id, { unsent: true, pageId }))[0]?.updates ?? [];
      // Moved, it stores nothing more: what it lacks now it lacks for good.
      if (stopped || !unsent.length || !await serverLacks(session, pageId, Y.mergeUpdates(unsent)) || stopped) return;
      if (await tellPageTextGone(session, pageId, "moved") || stopped) return;
      onRefusedEdits.current?.(document);
      letGo.current();
    })().catch(() => {
      // Told as the page opens again.
    });
    const stopCopied = onPageTextCopied(pageId, () => letGo.current());
    return () => {
      stopped = true;
      stopCopied();
    };
  }, [moved, document, session, pageId, onRefusedEdits]);
}

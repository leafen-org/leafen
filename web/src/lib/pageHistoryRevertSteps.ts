import { noteChangeStep } from "@/components/editor/pageChangeSteps";
import type { PageHistoryRevertResponse } from "@/pageHistoryWire.generated";
import type { Session } from "@/types";
import { revertPageHistoryChanges } from "./pageHistoryService";

/**
 * A revert as one step of its page's history: ⌘Z undoes it, ⌘⇧Z makes it
 * again, and what the notice's "실행 취소" does is that ⌘Z. Undone, what it
 * undid comes back as it was and what someone changed since stays, which
 * `told` hears of. Gives what the notice's button presses.
 */
export function notePageHistoryRevert(session: Session, pageId: string, versionId: string, result: PageHistoryRevertResponse,
  { told, failed }: { told: (result: PageHistoryRevertResponse, forward: boolean) => void; failed: (caught: unknown) => void }) {
  let last = result.receipt;
  const step = async (forward: boolean) => {
    try {
      const flipped = await revertPageHistoryChanges(session, pageId, versionId, { baseRevision: last.revision, undoes: last.requestId });
      last = flipped.receipt;
      told(flipped, forward);
      return true;
    } catch (caught) {
      failed(caught);
      return false;
    }
  };
  const taken = noteChangeStep(pageId, Promise.resolve(true), step);
  return () => {
    taken?.drop(true);
    return step(false);
  };
}

import type { Session } from "@/types";
import { keepWrittenDownPageTexts, pageTextOnItsWay } from "./pageTextLeaving";
import { afterKeptChangesWent } from "./pageTextBehindKeptChanges";

// How long after text named wasn't whole yet it is looked at again, till it is taken or its name is (pageTextOnItsWay).
const LOOK_AGAIN_MS = 3_000;
const lookingAgain = new Set<string>();

/**
 * What tabs of this browser gone left of their pages' text — written down as
 * they went (pageTextLeaving.ts) — goes on where what they left of the pages'
 * blocks goes (nativePageMutationBrowser.ts takeLeft): into each page's copy
 * here, and from there to the server, behind the page's changes kept here.
 * A page open in a tab here takes it through its room (collaboration.ts);
 * the others go in the background (keptPageTextSend.ts). Before, only
 * opening the page again here took it, and everyone else saw its new lines
 * empty meanwhile.
 */
export async function takeLeftPageText(session: Session): Promise<void> {
  const userId = session.user.id, pages = await keepWrittenDownPageTexts(userId);
  if (pageTextOnItsWay(userId) && !lookingAgain.has(userId)) {
    lookingAgain.add(userId);
    setTimeout(() => {
      lookingAgain.delete(userId);
      void takeLeftPageText(session).catch(() => undefined);
    }, LOOK_AGAIN_MS);
  }
  for (const pageId of pages) {
    void afterKeptChangesWent(pageId)
      .then(() => import("./keptPageTextSend"))
      .then(({ sendKeptPageText }) => sendKeptPageText(session))
      .catch(() => undefined);
  }
}

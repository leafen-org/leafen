import * as Y from "yjs";
import type { Session } from "@/types";
import type { PutsWordsBack } from "./blockChangesRefused";
import { refusedWordsOrigin } from "./blockTextEditing";
import { sendKeptPageText } from "./keptPageTextSend";
import { keptChangeRefusedMessage } from "./nativePageMutationFailure";
import { pageInsideRefusalWords } from "./pagesKeptFromTrash";
import { pageTextShown } from "./pageTextStored";
import { appToastStack } from "./productToast";
import { base64Bytes } from "./serverTextLacks";
import { appendYgoRecoveryUpdate } from "./ygoRecoveryLog";

/**
 * Puts back the words a refused change of a page's blocks took, by the text
 * kept with that change (NativeGraphMutation): what it wrote and what takes
 * that back, as one, since neither says anything without the other. In the
 * page where it is open here, or else in its copy on this device, which goes
 * to the server as any text left there does. What the change wrote goes there
 * from that copy in any case, so the lines stood emptied for everyone once
 * the person had left the page, or closed it, within the change's wait. The
 * page left, it says why the lines are there again (`refusal`).
 */
export async function putRefusedWordsBack(session: Session, ...[pageId, { typing, words, wordsBack }, refusal]: Parameters<PutsWordsBack>): Promise<void> {
  if (refusal) appToastStack()?.notify(pageInsideRefusalWords(refusal.error, pageId, refusal.operations) || keptChangeRefusedMessage(refusal.error), "error");
  const update = Y.mergeUpdates([typing, words, wordsBack].flatMap((part) => part ? [base64Bytes(part)] : [])), shown = pageTextShown(pageId), userId = session.user.id;
  if (shown?.principalId === userId) {
    Y.applyUpdate(shown.document, update, refusedWordsOrigin);
    return;
  }
  await appendYgoRecoveryUpdate(userId, pageId, update, true, [...Y.parseUpdateMeta(update).from.keys()]);
  sendKeptPageText(session);
}

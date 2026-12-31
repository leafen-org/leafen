import type { NativePageMutationBrowser } from "./nativePageMutationBrowser";
import type { Session } from "@/types";

// The copies whose pages this account can't be asked about, as they stood
// (user, page, the copy's next sequence): not asked about again till changed.
const unaskedCopies = new Set<string>();

/**
 * How many changes the window keeps of the account that the server may not
 * have and may still take — the outbox's changes, page changes from before
 * it, database templates' changes, files put in a page that it didn't refuse,
 * and page text not seen taken — which
 * "웹으로 열기" waits for (components/serviceChooser/useOpenOnWeb.ts). A copy
 * the server won't take as it stands — its sending let it go untaken, or its
 * page is one this account no longer opens — holds nothing: it stays here,
 * as a sign-out finds it, and isn't counted.
 */
export async function unsentHere(session: Session, outbox: Pick<NativePageMutationBrowser<unknown>, "readPendingCount">): Promise<{ waiting: number }> {
  const kept = await outbox.readPendingCount();
  if (kept > 0) return { waiting: kept };
  const [{ countLegacyPageMutations }, { keepWrittenDownPageTexts }, { listYgoRecoveryLocalEdits, listYgoRecoveryUnsentPages }, { pageCopyStanding },
    { copyNotTaken }, { countKeptTemplateDrafts }, { countFilesToSend }] = await Promise.all([import("./nativePageMutationLegacy"), import("./pageTextLeaving"), import("./ygoRecoveryLog"),
    import("./deviceSignOutData"), import("./keptPageTextSend"), import("./templateDraftsKept"), import("./filesToSendStore")]);
  const userId = session.user.id;
  let waiting = await countLegacyPageMutations() + await countKeptTemplateDrafts(userId) + await countFilesToSend(userId, { waiting: true });
  // Text written down as a page went is counted with its page's copy.
  await keepWrittenDownPageTexts(userId);
  for (const page of await listYgoRecoveryUnsentPages(userId)) {
    const copy = JSON.stringify([userId, page.pageId, page.through]);
    if (copyNotTaken(userId, page.pageId, page.through) || unaskedCopies.has(copy)) continue;
    const [edits] = await listYgoRecoveryLocalEdits(userId, { unsent: true, pageId: page.pageId });
    if (!edits || edits.updates.length === 0) continue;
    const standing = await pageCopyStanding(session, edits);
    if (standing === "unasked") unaskedCopies.add(copy);
    else if (standing === "unsent") waiting += 1;
  }
  return { waiting };
}

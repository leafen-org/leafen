import type { Session } from "@/types";
import { keptDatabaseStartRefusal } from "./databaseStartRefusal";
import { sayGraphChangeRefusal } from "./graphChangeRefusal";
import type { NativeGraphLaneEvent } from "./nativePageLaneEntries";
import { keptChangeHeldOffReason, keptChangeRefusalSink, keptChangeRefusedMessage } from "./nativePageMutationFailure";
import { movedAwayRefusal } from "./pageBusy";
import { pageGoneAnswer, tellChangeOfMovedPage, tellRefusedChangeGone } from "./pageGoneNotice";
import { leaveRefusedPageMadeHere, madeInMovedWorkspace } from "./pageMadeHereRefused";
import type { ProductStatusSink } from "./productStatus";
import { appToastStack } from "./productToast";
import { noteRefusedBlocks } from "./ygoRecoveryRefusedBlocks";
import { sayWithWrittenWords, wordsTypedIn } from "./writtenWordsCopy";

/**
 * Says a kept change the server refused once it could be reached, on the page
 * shown or not, as the outbox dropped it (2026-11-13: one whose page was gone
 * stayed silent): a lock's refusal, or a stuck move's, is said with what it
 * let go (useLockRefusedKeptNotice), one a later change elsewhere overtook until
 * closed (keptChangeRefusalSink), and one of a page gone, or closed to the
 * person, with what they wrote there (pageGoneNotice.ts). Words typed in any
 * of them — a title, a row's — go from the screen with it, and are offered to
 * copy: a row's text typed while away, its item in the trash meanwhile, was
 * said to be removed and was nowhere to be found.
 */
export function sayKeptChangeRefused(session: Session, event: Extract<NativeGraphLaneEvent, { kind: "rejected" }>, shown: boolean, say: ProductStatusSink): void {
  const { error, pageId } = event;
  // A page made here that the server refused leads back to where it was opened from, as one refused at once does.
  if ((event.written as { kind?: unknown } | undefined)?.kind === "page_create") leaveRefusedPageMadeHere(pageId, error);
  // Its workspace moved to another server: told with what was written, and nothing of it is said to be deleted.
  const made = madeInMovedWorkspace(pageId);
  if (made || movedAwayRefusal(error)) return void tellChangeOfMovedPage(session, pageId, event.written, made);
  noteRefusedBlocks(session.user.id, event);
  // A page's database start is said once, as that, by its sender where one is left (databaseStartRefusal.ts).
  const start = event.settings ? null : keptDatabaseStartRefusal(pageId, event.written, error);
  if (start) say(start, "error");
  if (start !== null) return;
  const sayRefused = () => {
    const words = wordsTypedIn(event.written);
    const sink: ProductStatusSink = words.size && appToastStack() ? (message) => { if (message) sayWithWrittenWords(message, words); }
      : keptChangeRefusalSink(say, error);
    if (!shown) sink(keptChangeRefusedMessage(error), "error");
    else if (!keptChangeHeldOffReason(error, event.written)) sayGraphChangeRefusal(sink, error, [], false, pageId);
  };
  if (pageGoneAnswer(error)) void tellRefusedChangeGone(session, event).catch(() => false).then((told) => { if (!told) sayRefused(); });
  else sayRefused();
}

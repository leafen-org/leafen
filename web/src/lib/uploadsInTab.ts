import { i18next } from "@/i18n";
import { tellTab } from "../../../shared-web/src/tabState";
import { waitingNoteText } from "./pendingChoice";
import { serverAway } from "./serverAnswers";

// The files going up from this tab that closing it would lose: the browser
// asks before it does, and the app's window is told. One this device keeps
// till the server has it (filesToSendStore.ts) is none of them.

const leaving = new Set<object>();
let asking = false;

function askBeforeLeaving(event: BeforeUnloadEvent) {
  event.preventDefault();
  event.returnValue = "";
}

/** Says whether closing the tab would lose what `upload` stands for. */
export function uploadLeavesWithTab(upload: object, leaves: boolean): void {
  if (leaves) leaving.add(upload);
  else leaving.delete(upload);
  const ask = leaving.size > 0;
  if (ask === asking) return;
  asking = ask;
  tellTab({ uploading: ask });
  if (ask) window.addEventListener("beforeunload", askBeforeLeaving);
  else window.removeEventListener("beforeunload", askBeforeLeaving);
}

/**
 * What an upload the server hasn't answered for a while says, one in this tab
 * alone (a table's file, a cover, a comment's): with no server to be had, that
 * it goes up once there is one, and that closing the tab first loses it.
 */
export function uploadInTabWaitsText(): string {
  return serverAway() ? i18next.t("blockItem:uploadLostIfClosed") : waitingNoteText();
}

import { i18next } from "@/i18n";
import { loadSession } from "./authSessionStore";
import { triggerBrowserFileDownload } from "./browserFileDownload";
import { forgetFileToSend, readFileToSend } from "./filesToSendStore";
import { appToastStack } from "./productToast";
import { joinSentences } from "./sentenceGap";

// The files kept on this device that the server took none of and no screen
// says so of: the page they were put in is gone for the person, or they were
// put in a page left since. Told of together, with a button that downloads
// them; they stay here till then, and the next start tells of them again.

type Told = { id: string; name: string; /** Why, in words; "page" for a page gone or closed to the person. */ why: string };

const told = new Map<string, Told>();
let ofUser = "";
let shown = "";
let timer: ReturnType<typeof setTimeout> | undefined;
// Several refused in one turn come a round trip apart.
const SETTLE_MS = 800;
const REVOKE_AFTER_MS = 60_000;
const takenListeners = new Set<(id: string) => void>();

/** Tells of a file kept here that the server didn't take. */
export function tellKeptFile(userId: string, file: Told): void {
  if (ofUser !== userId) told.clear();
  ofUser = userId;
  told.set(file.id, file);
  clearTimeout(timer);
  timer = setTimeout(tell, SETTLE_MS);
}

/** Hears of each file taken from this device through the notice. */
export function onKeptFileTaken(listener: (id: string) => void): () => void {
  takenListeners.add(listener);
  return () => { takenListeners.delete(listener); };
}

function tell() {
  const stack = appToastStack(), files = [...told.values()];
  if (shown) stack?.dismissMessage(shown);
  shown = "";
  if (!stack || !files.length || loadSession()?.user.id !== ofUser) return;
  const { name, why } = files[0], count = files.length;
  shown = joinSentences([
    files.every((file) => file.why === "page") ? i18next.t(count > 1 ? "syncStatusBadge:pageGoneFiles" : "syncStatusBadge:pageGoneFile", { count, name })
      : count > 1 ? i18next.t("syncStatusBadge:filesNotUploaded", { count }) : why,
    i18next.t(files.every((file) => file.why === "page") || count > 1 ? "syncStatusBadge:filesKeptHere" : "syncStatusBadge:fileKeptHere", { count, name }),
  ]);
  stack.notify(shown, "error", { label: i18next.t("syncStatusBadge:downloadKeptFile"), autoDismissMs: null, onClick: () => { void take(ofUser); } });
}

async function take(userId: string) {
  shown = "";
  for (const file of [...told.values()]) {
    const bytes = await readFileToSend(userId, file.id).catch(() => null);
    if (!bytes) continue;
    // Only one the person has goes from here.
    if (await triggerBrowserFileDownload(new Blob(bytes), file.name, { revokeAfterMs: REVOKE_AFTER_MS }) !== "saved") continue;
    told.delete(file.id);
    await forgetFileToSend(userId, file.id).catch(() => undefined);
    for (const listener of [...takenListeners]) listener(file.id);
  }
}

// The cells entered in a workbook and what was typed while an editor opened its file wait on this device for that
// file's next opening here (enteredCells.ts, typedAhead.ts), which has them go in and saves them. A browser about to go on
// from its server's earlier address, where nothing kept there can be reached any more, opens each such file for it: its
// editor, out of sight, one at a time, till nothing of the file's waits or it has had its time. What stays even so — a
// file the person can't change any more, one open in another tab — is said to be there (shared-web sendsFirst.ts).
import { sendsFirstHere } from "@leafen/shared-web/sendsFirstHere";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { filesWithCells } from "./enteredCells";
import { editorAddress, homeOf } from "./kinds";
import { filesTypedAhead } from "./typedAhead";

/** How long an editor has to open a file and save what goes in. */
const HAS_MS = 90_000;
const LOOK_EVERY_MS = 1_000;

const waiting = async (user: string) => new Set([...await filesWithCells(user), ...await filesTypedAhead(user)]);
const wait = (ms: number) => new Promise<void>((next) => { window.setTimeout(next, ms); });

async function opens(user: string, fileId: string): Promise<void> {
  const facts = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}?supportsAllDrives=true&fields=mimeType`).catch(() => null);
  const kind = facts?.ok ? homeOf(((await facts.json()) as { mimeType?: string }).mimeType ?? "") : null;
  if (!kind) return;
  const frame = document.createElement("iframe");
  frame.src = editorAddress(kind, fileId);
  frame.title = "";
  frame.tabIndex = -1;
  frame.inert = true;
  frame.setAttribute("aria-hidden", "true");
  // Out of sight, not undisplayed: an editor that isn't displayed doesn't open.
  frame.style.cssText = "position:fixed;left:-2000px;top:0;width:1000px;height:700px;border:0;visibility:hidden";
  document.body.append(frame);
  for (let has = 0; has < HAS_MS && (await waiting(user)).has(fileId); has += LOOK_EVERY_MS) await wait(LOOK_EVERY_MS);
  frame.remove();
}

const opened = new Set<string>();
let opening = false;

/**
 * Opens the files that something waits for here, each once a page: asked as the browser is about to leave the server's
 * earlier address, by the office's page that keeps `here` open itself. An editor out of sight opens no other.
 */
export async function opensWhatWaits(user: string, here = ""): Promise<void> {
  if (opening || !sendsFirstHere() || (here && window.parent !== window)) return;
  opening = true;
  try {
    for (const fileId of await waiting(user)) {
      if (fileId === here || opened.has(fileId)) continue;
      opened.add(fileId);
      await opens(user, fileId);
    }
  } finally {
    opening = false;
  }
}

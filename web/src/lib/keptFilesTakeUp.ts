import type { Session } from "@/types";
import { countFilesToSend, keepFilesAgain } from "./filesToSendStore";
import { logProductError } from "./safeErrorLog";

/**
 * Takes up again the files this device keeps for the server
 * (filesToSendStore.ts), as the app starts and as another tab keeps one. What
 * does it comes only where there are some.
 */
export async function takeUpKeptFiles(session: Session): Promise<void> {
  keepFilesAgain(session.user.id);
  try {
    if (!await countFilesToSend(session.user.id)) return;
    const { takeUpKeptBlockFiles } = await import("@/components/editor/keptBlockFilesTakeUp");
    await takeUpKeptBlockFiles(session);
  } catch (error) {
    // Kept still: the next start takes them up.
    logProductError("warn", "file-drop.upload", error);
  }
}

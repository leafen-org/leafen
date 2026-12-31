import { api } from "@/api";
import { within } from "../../../shared-web/src/withinTime";
import type { Session } from "@/types";
import { listFilesToSend, type KeptFile } from "./filesToSendStore";

// How long a server that doesn't answer is waited for: the blocks are empty ones again a day later without it.
const TOLD_IN_MS = 2_000;
const READ_IN_MS = 1_000;
const TOLD_AT_ONCE = 4;

type Waiting = { to: string; pageId: string; blockId: string; out?: boolean };

/**
 * Tells the server that the files put in a page and still on this device
 * (filesToSendStore.ts) aren't coming, as the person lets go of them here — a
 * sign-out, or the server's data taken anew —, so that everyone else sees an
 * empty block and not one that waits for a file nobody has. `read` settles once
 * the files are read here, and may be taken off.
 */
export function tellFilesNotComing(session: Session): { read: Promise<unknown>; told: Promise<unknown> } {
  const read = within(listFilesToSend<Waiting>(session.user.id), READ_IN_MS, "The files put in a page weren't read in time.")
    .catch((): KeptFile<Waiting>[] => []);
  const tell = async () => {
    const waiting = (await read).filter(({ about }) => about.to === "block" && !about.out);
    for (let at = 0; at < waiting.length; at += TOLD_AT_ONCE) {
      await Promise.all(waiting.slice(at, at + TOLD_AT_ONCE)
        .map(({ id, about }) => api.letGoOfComingFile(session, about.pageId, about.blockId, id).catch(() => undefined)));
    }
  };
  return { read, told: within(tell(), TOLD_IN_MS, "The server wasn't told in time of the files that aren't coming.").catch(() => undefined) };
}

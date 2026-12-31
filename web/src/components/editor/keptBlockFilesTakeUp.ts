import { fileToSendIsHere, forgetFileToSend, listFilesToSend, readFileToSend, type KeptFile } from "@/lib/filesToSendStore";
import { logProductError } from "@/lib/safeErrorLog";
import type { Session } from "@/types";
import { fileSending } from "./blockFileSending";
import { blockUploadJob, dropBlockJob, publishJob, runBlockJob, updateJob, type BlockUploadJob } from "./blockUploadJobs";
import { hold, release, type KeptBlockFile } from "./keptBlockFiles";

// How long a file the server has without a block is counted on to be there
// still: it lets go of one a day after it came.
const UP_COUNTS_MS = 20 * 60 * 60 * 1000;

// The kept files this tab shows on their way, sent by it or by another tab.
const followed = new Set<string>();

/**
 * Takes up again the files this device keeps for blocks that the server hasn't
 * been seen to have: each shows on its way in its block at once, server or
 * none, and goes up once the server answers and no other tab sends it.
 */
export async function takeUpKeptBlockFiles(session: Session): Promise<void> {
  const files = await listFilesToSend<KeptBlockFile>(session.user.id);
  for (const file of files) if (file.about.to === "block") follow(session, file, files);
}

/** Why the server takes the file at no time; one refused for now (no room there, a page closed to the person) is asked for again as the app starts. */
const lasting = ({ refused }: KeptBlockFile) => refused && !refused.retryable ? refused : undefined;

function follow(session: Session, file: KeptFile<KeptBlockFile>, all: readonly KeptFile<KeptBlockFile>[]) {
  const { id, about } = file, userId = session.user.id, { blockId, name } = about;
  if (followed.has(id)) return;
  const here = blockUploadJob(blockId);
  if (here?.id === id) return;
  // Another file was put in the block since, here or before this tab: it stands.
  if ((here && here.at > file.at) || all.some((other) => other !== file && other.about.blockId === blockId && other.at > file.at)) {
    void hold(id).then(() => forgetFileToSend(userId, id)).catch(() => undefined).finally(() => release(id));
    return;
  }
  // One this tab shows still, refused or on its way, that another tab put this one in the place of since.
  dropBlockJob(blockId);
  followed.add(id);
  const controller = new AbortController();
  let reading: Promise<File | null> | null = null;
  const read = () => reading ??= readFileToSend(userId, id).then((bytes) => {
    const whole = bytes && new File(bytes, name, { type: about.type });
    const shown = blockUploadJob(blockId);
    if (whole && shown?.id === id) publishJob(blockId, { ...shown, file: whole });
    return whole;
  }).catch((error: unknown) => {
    logProductError("warn", "file-drop.upload", error);
    return null;
  });
  const job: BlockUploadJob = {
    id, at: file.at, read, size: file.size, controller, progress: { phase: "preparing", percent: 0, fileName: name },
    pageId: about.pageId, workspaceId: about.workspaceId, sessionToken: session.token, session,
    blockType: about.blockType, source: about.source, cut: about.cut, out: about.out, lasting: true, keeping: "kept",
    ...fileSending(about.blockType, blockId, name, file.size), ...lasting(about),
  };
  publishJob(blockId, job);
  if (lasting(about)) return;
  void hold(id, controller.signal).then(async (ours) => {
    if (!ours) return;
    // Sent meanwhile by the tab that had it, or refused there: as this device says now.
    const now = await fileToSendIsHere(userId, id) ? (await listFilesToSend<KeptBlockFile>(userId)).find((one) => one.id === id) : undefined;
    const refused = now?.about.refused?.error === about.refused?.error ? undefined : now?.about.refused;
    if (!now || refused) {
      release(id);
      if (refused) updateJob(blockId, controller, refused);
      else if (blockUploadJob(blockId)?.controller === controller) publishJob(blockId, null);
      return;
    }
    const up = now.about.up && Date.now() - now.about.up.at < UP_COUNTS_MS ? now.about.up.file : undefined;
    if (up) updateJob(blockId, controller, { uploaded: up });
    await runBlockJob(blockId, job, true);
  }).catch((error: unknown) => logProductError("warn", "file-drop.upload", error)).finally(() => followed.delete(id));
}

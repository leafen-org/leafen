import { playsElsewhere } from "../../../../shared-web/src/forPlayer";
import { useSyncExternalStore } from "react";
import { api } from "@/api";
import type { GraphBlock } from "@/contentGraph";
import { fileTransferBounds } from "@/fileTransferWire.generated";
import { errorField } from "@/lib/errorField";
import type { FileKeeping } from "@/lib/filesToSendStore";
import { newId } from "@/lib/ids";
import { isServerUnreachable } from "@/lib/serverReach";
import { serverAway } from "@/lib/serverAnswers";
import { loadSession } from "@/lib/authSessionStore";
import { onKeptFileTaken } from "@/lib/keptFileNotice";
import { isPageBusyRefusal } from "@/lib/pageBusy";
import type { UploadedWorkspaceFile } from "@/lib/storage";
import { uploadLeavesWithTab } from "@/lib/uploadsInTab";
import type { Session } from "@/types";
import { keepUploadedFile } from "./mediaBlockUrl";
import type { BlockUploadProgress } from "./fileDrop";
import type { BroughtFile } from "./pastedFileCopies";
import * as kept from "./keptBlockFiles";

// The files on their way to a page's blocks, in this tab. Each belongs to the
// tab, not to what shows its block: going to another page leaves it on its way,
// and the block takes it when the page shows it again, or on the server when no
// screen does. One that lasts is kept on this device as well
// (keptBlockFiles.ts), where it goes on from once this tab is gone.

/**
 * A change that comes after an earlier one of the page's history: one ⌘Z
 * with the step it gave back before while that is the latest, a step of its
 * own otherwise; it gives back the step it went in (the editor's `follow`).
 */
export type FollowLater = (change: () => void, step: unknown) => unknown;

/**
 * The files one drop or paste brought: as each finishes uploading its block
 * takes it in the same step as the others, so one ⌘Z takes them all back
 * to empty file blocks and the next takes the blocks away (three files
 * dropped at once alike).
 */
export type BlockFileBatch = { follow: FollowLater; step: unknown };

/** What a picture's crop changes of how its block shows it, `undefined` for what it drops. */
export type CutPictureSize = Partial<GraphBlock["content"]>;

/** A file on its way to a block. */
export type BlockUploadJob = {
  /** Names the file wherever it is spoken of: kept on this device, and in the block that waits for it (comingFile). */
  id: string;
  /** When it was put in (ms): of two put in one block, here and in another tab, the later stands. */
  at: number;
  /** The file sent; none for a file another workspace's block brings, which the server copies (bringBlockFile), nor for one taken up again from this device till `read`. */
  file?: File;
  /** Reads the file from this device, as it is shown or its turn comes. */
  read?: () => Promise<File | null>;
  size: number;
  brought?: BroughtFile;
  progress: BlockUploadProgress;
  controller: AbortController;
  /** Where it was started, and what the block held then: a later change there wins. */
  pageId: string;
  workspaceId: string;
  sessionToken: string | undefined;
  /** The sign-in it went up with, which puts it in the block when no screen takes it. */
  session?: Session;
  blockType: string;
  source: string;
  uploaded?: UploadedWorkspaceFile;
  /** The drop or paste it came with, whose files are taken in one step. */
  batch?: BlockFileBatch;
  /** The block's own picture, cut: the size that leaves it (croppedPictureSize). */
  cut?: CutPictureSize;
  error?: string;
  /** The refusal can pass later (a storage limit, an unreachable server), unlike a file too large or unsafe. */
  retryable?: boolean;
  /** On its way long enough for its block to say so to everyone (useTellComingFile). */
  lasting?: boolean;
  /** Its block was taken out here by who put it in: nobody waits for the file, unless the block comes back. */
  out?: boolean;
  /** Whether this device keeps it till the server has it; with "full" or "none" it goes with this tab. */
  keeping?: FileKeeping;
  /** Sends or copies its file, telling how far it is. */
  send: (running: BlockUploadJob, onProgress: (next: Omit<BlockUploadProgress, "fileName">) => void) => Promise<UploadedWorkspaceFile>;
  /** What it says once that failed. */
  failed: (failure: unknown) => { error: string; retryable: boolean };
};

const jobs = new Map<string, BlockUploadJob>();
const jobListeners = new Set<() => void>();
// Each job's file being kept on this device, or kept.
const keepings = new WeakMap<AbortController, Promise<FileKeeping>>();
// The files their blocks took, by the ID they went by: a copy made of a block that waited still, in another page or in
// one opened later, takes its file from here.
const ended = new Map<string, BlockUploadJob>();
// The blocks a screen of this tab shows, each by how often: what is said of a file is said there.
const blocksShown = new Map<string, number>();
// How long a finished upload waits for a screen showing its block to take it.
const UNTAKEN_UPLOAD_MS = 1_500;
// What the server answers, with a 409, of a block that holds another file or link by now (page_file_attach.go).
const BLOCK_TAKEN_CODE = "LEAFEN_FILE_SAVE_INVALID";
// How soon a block that isn't on the server yet is asked for again.
const PLACE_AGAIN_MS = 3_000;
// How long a file is on its way before it is kept here and its block says so: most are up by then.
const LASTING_MS = 1_000;

export const blockUploadJob = (blockId: string) => jobs.get(blockId) ?? null;

export function publishJob(blockId: string, job: BlockUploadJob | null) {
  if (job) jobs.set(blockId, job);
  else jobs.delete(blockId);
  jobListeners.forEach((listener) => listener());
  // Closing the tab would lose a file still on its way that this device doesn't keep.
  uploadLeavesWithTab(jobs, [...jobs.values()].some((one) => blockUploadRunning(one) && one.keeping !== "kept"));
}

/** Changes a job while it is still the block's; whether it was. */
export function updateJob(blockId: string, controller: AbortController, next: Partial<BlockUploadJob>): boolean {
  const job = jobs.get(blockId);
  if (job?.controller !== controller) return false;
  publishJob(blockId, { ...job, ...next });
  return true;
}

/** A job still sending its file. */
export function blockUploadRunning(job: BlockUploadJob | null) {
  return Boolean(job && !job.uploaded && !job.error);
}

/** The file on its way to a block: its own, or the one a copy of a waiting block waits for as well (comingFile). */
export function useBlockUploadJob(blockId: string, comingId = "") {
  return useSyncExternalStore((listener) => {
    jobListeners.add(listener);
    return () => { jobListeners.delete(listener); };
  }, () => jobs.get(blockId) ?? (comingId ? jobOf(comingId) ?? ended.get(comingId) ?? null : null));
}

onKeptFileTaken((id) => {
  for (const [blockId, job] of [...jobs]) if (job.id === id) publishJob(blockId, null);
});

function jobOf(id: string): BlockUploadJob | null {
  for (const job of jobs.values()) if (job.id === id) return job;
  return null;
}

// However many files a drop brings, they upload a few at a time in the
// order their blocks appear; the others wait their turn.
const BLOCK_UPLOADS_AT_ONCE = 3;
let blockUploadsRunning = 0;
const blockUploadsWaiting: Array<() => void> = [];

/** Waits for a turn to upload; the function it gives back ends the turn. */
function blockUploadTurn(signal: AbortSignal): Promise<() => void> {
  return new Promise((resolve) => {
    const begin = () => {
      blockUploadsRunning += 1;
      let ended = false;
      resolve(() => {
        if (ended) return;
        ended = true;
        blockUploadsRunning -= 1;
        blockUploadsWaiting.shift()?.();
      });
    };
    if (blockUploadsRunning < BLOCK_UPLOADS_AT_ONCE) {
      begin();
      return;
    }
    blockUploadsWaiting.push(begin);
    signal.addEventListener("abort", () => {
      const waiting = blockUploadsWaiting.indexOf(begin);
      if (waiting < 0) return;
      blockUploadsWaiting.splice(waiting, 1);
      resolve(() => {});
    }, { once: true });
  });
}

/** Whether the tab is still signed in as who put the file in, whose sign-in may have been renewed meanwhile. */
const theirSession = (job: BlockUploadJob) => {
  const now = loadSession();
  return now && now.user.id === job.session?.user.id ? now : null;
};

/**
 * Notes that a screen shows the block, till the returned function is called.
 * `put` says whether the person put it there or took it out here, asked only
 * of a block a file is on its way to.
 */
export function noteBlockShown(blockId: string, put: () => "in" | "out" | null): () => void {
  blocksShown.set(blockId, (blocksShown.get(blockId) ?? 0) + 1);
  // Back by an Undo here; one a change still waiting draws again, as the app starts, may be taken out by the next.
  if (jobs.get(blockId)?.out && put() === "in") noteOut(blockId, false);
  return () => {
    const left = (blocksShown.get(blockId) ?? 1) - 1;
    if (left > 0) blocksShown.set(blockId, left);
    else blocksShown.delete(blockId);
    if (jobs.has(blockId) && put() === "out") noteOut(blockId, true);
  };
}

function noteOut(blockId: string, out: boolean) {
  const job = jobs.get(blockId);
  if (!job || Boolean(job.out) === out || !updateJob(blockId, job.controller, { out })) return;
  kept.noteOut(jobs.get(blockId)!, blockId);
}

/** Lets go of the file on its way to a block, here and on this device: another takes its place, or nobody wants it. */
export function dropBlockJob(blockId: string) {
  const job = jobs.get(blockId);
  if (!job) return;
  job.controller.abort();
  publishJob(blockId, null);
  kept.letGoOf(job);
}

/**
 * Puts a file on its way to a block, sent or copied by `send`; the block takes
 * it when it is there. With `turn`, it waits its turn beside the others.
 */
export function startBlockJob(blockId: string, { fileName, ...what }: Omit<BlockUploadJob, "id" | "at" | "controller" | "progress" | "size"> & { fileName: string },
  { turn = false } = {}) {
  dropBlockJob(blockId);
  const job: BlockUploadJob = {
    ...what, id: newId(), at: Date.now(), size: what.file?.size ?? 0,
    controller: new AbortController(), progress: { phase: "preparing", percent: 0, fileName },
  };
  publishJob(blockId, job);
  if (job.file) {
    watchLasting(blockId, job);
    // Looked at now, a film or a sound goes to its player the moment its block takes it (keepUploadedFile).
    void playsElsewhere(job.file).catch(() => undefined);
  }
  void runBlockJob(blockId, job, turn);
}

/** Sends again, as it was, a file the server refused. */
export async function sendBlockJobAgain(blockId: string) {
  const before = jobs.get(blockId);
  if (!before?.error) return;
  const controller = new AbortController();
  const job: BlockUploadJob = { ...before, controller, error: undefined, retryable: undefined, progress: { phase: "preparing", percent: 0, fileName: before.progress.fileName } };
  publishJob(blockId, job);
  if (job.keeping === "kept" && !await kept.hold(job.id, controller.signal)) return;
  await runBlockJob(blockId, job, false);
}

/** Runs a job on: to the server, then to its block, or to what it says of its refusal. */
export async function runBlockJob(blockId: string, { controller, send, failed, progress: { fileName } }: BlockUploadJob, turn: boolean) {
  const endTurn = turn ? await blockUploadTurn(controller.signal) : () => {};
  try {
    const running = jobs.get(blockId);
    if (running?.controller !== controller) return;
    const uploaded = running.uploaded ?? await send(running, (progress) => {
      updateJob(blockId, controller, { progress: { ...progress, fileName } });
      // A large file is kept once the server stops answering for it, not twice over while it goes.
      if (progress.waiting) void keep(blockId, controller);
    });
    if (!updateJob(blockId, controller, { uploaded })) return;
    if (!running.uploaded) kept.noteUp(jobs.get(blockId)!, blockId, uploaded);
    // No screen showing the block took it — the person went to another
    // page — so it goes in the block on the server, where it was sent for
    // (2026-11-07: it waited for the page to show again, and a tab read
    // again meanwhile left the block empty for good).
    window.setTimeout(() => void placeOnServer(blockId, controller), UNTAKEN_UPLOAD_MS);
  } catch (failure) {
    if (controller.signal.aborted) return;
    const job = jobs.get(blockId);
    if (job?.controller !== controller) return;
    // Someone else signed in meanwhile: it waits here for who put it in, whose it is to send.
    if (job.session && !theirSession(job)) {
      publishJob(blockId, null);
      return kept.release(job.id);
    }
    const status = Number(errorField(failure, "status") ?? 0);
    if ((status === 403 || status === 404) && job.session && await kept.whatIsGone(theirSession(job)!, job.pageId) === "page") {
      return pageGone(blockId, controller);
    }
    const said = failed(failure);
    if (!updateJob(blockId, controller, said)) return;
    // Refused for now, it stays here to be sent again, kept or not before.
    if (said.retryable) await keep(blockId, controller);
    const refused = jobs.get(blockId);
    if (refused?.controller === controller) kept.noteRefused(refused, blockId, said, blocksShown.has(blockId) && !refused.source.trim());
  } finally {
    endTurn();
  }
}

/** Keeps the job's file on this device, once. */
async function keep(blockId: string, controller: AbortController): Promise<void> {
  const job = jobs.get(blockId);
  if (job?.controller !== controller || job.uploaded || !job.file || job.keeping || !job.session) return;
  let keeping = keepings.get(controller);
  if (!keeping) keepings.set(controller, keeping = kept.keep(job, blockId));
  updateJob(blockId, controller, { keeping: await keeping });
}

/** Its page takes nothing of this person's any more, or its block holds another's by now (`taken`): the file is told of, and stays here for them (keptBlockFiles.ts). */
async function pageGone(blockId: string, controller: AbortController, taken = false) {
  await keep(blockId, controller);
  const job = jobs.get(blockId);
  if (job?.controller !== controller) return;
  publishJob(blockId, null);
  kept.notePageGone(job, blockId, taken);
}

// A file the server hasn't soon after it was put in is kept here, and its
// block says it is coming; at once with no server to send it to. A large one,
// on its way in parts, is kept as they stop being answered (runBlockJob).
function watchLasting(blockId: string, { controller, size }: BlockUploadJob) {
  // One no server takes is refused at once.
  if (size > fileTransferBounds.maxFileBytes) return;
  const away = serverAway() || navigator.onLine === false;
  const lasts = () => {
    if (!blockUploadRunning(jobs.get(blockId) ?? null) || !updateJob(blockId, controller, { lasting: true })) return;
    if (away || size <= fileTransferBounds.directBytes || serverAway()) void keep(blockId, controller);
  };
  if (away) lasts();
  else window.setTimeout(lasts, LASTING_MS);
}

/** The job is over, its block holding the file or needing it no more; `here`, a screen of this tab having put it there. */
export function endBlockJob(blockId: string, job: BlockUploadJob, here = false) {
  if (job.lasting && job.uploaded) ended.set(job.id, { ...job, file: undefined, read: undefined, batch: undefined });
  if (jobs.get(blockId)?.controller === job.controller) publishJob(blockId, null);
  kept.letGoOf(job, here && !job.source.trim() ? blockId : "");
}

/** The block holds another file or link by now, which stays: one kept here is told of, not let go of unsaid. */
export function endTakenJob(blockId: string, job: BlockUploadJob) {
  if (job.keeping === "kept" && !job.out) void pageGone(blockId, job.controller, true);
  else endBlockJob(blockId, job);
}

async function placeOnServer(blockId: string, controller: AbortController): Promise<void> {
  const job = jobs.get(blockId);
  if (job?.controller !== controller || !job.uploaded || job.source.trim()) return;
  const session = theirSession(job);
  if (!session) return;
  const { uploaded, file } = job;
  try {
    await api.attachPageBlockFile(session, job.pageId, blockId, uploaded.fileId, job.lasting ? job.id : undefined);
    if (file) keepUploadedFile(uploaded.fileId, file);
    return endBlockJob(blockId, job);
  } catch (error) {
    if (jobs.get(blockId)?.controller !== controller) return;
    const status = Number(errorField(error, "status") ?? 0);
    if (status === 409 && errorField(error, "code") === BLOCK_TAKEN_CODE) return endTakenJob(blockId, jobs.get(blockId)!);
    // Any other 409 says that the page, or what it is in, is in the trash.
    const gone = status === 409 ? "page" : status === 403 || status === 404 ? await kept.whatIsGone(session, job.pageId) : null;
    if (isServerUnreachable(error) || status >= 500 || isPageBusyRefusal(error) || gone === "nothing") {
      window.setTimeout(() => void placeOnServer(blockId, controller), PLACE_AGAIN_MS);
    } else if (gone === "page") {
      void pageGone(blockId, controller);
    } else if (job.keeping === "kept" && !jobs.get(blockId)?.out) {
      // Its block never came, or went by someone else's hand: the file is told of, and stays.
      void pageGone(blockId, controller);
    } else {
      // The block was taken out: its file goes with it, but for this tab, where ⌘⇧Z may bring the block back.
      kept.letGoOf(job);
    }
  }
}

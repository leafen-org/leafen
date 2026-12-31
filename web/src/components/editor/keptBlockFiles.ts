import { api } from "@/api";
import { request } from "@/apiTransport";
import { i18next } from "@/i18n";
import type { PageActionAccess } from "@/workspaceMembershipWire.generated";
import { loadSession } from "@/lib/authSessionStore";
import { errorField } from "@/lib/errorField";
import { forgetFileToSend, keepFileToSend, noteFileToSend, type FileKeeping } from "@/lib/filesToSendStore";
import { tellKeptFile } from "@/lib/keptFileNotice";
import { afterKeptChangesWent, pagesWhoseTextWaits } from "@/lib/pageTextBehindKeptChanges";
import { pageNotYetMade } from "@/lib/pagesNotYetMade";
import { isServerUnreachable } from "@/lib/serverReach";
import type { UploadedWorkspaceFile } from "@/lib/storage";
import type { Session } from "@/types";
import type { BlockUploadJob, CutPictureSize } from "./blockUploadJobs";

// A file on its way to a block, kept on this device till the block has it
// (lib/filesToSendStore.ts): what it was put in for, beside its bytes, so that
// it goes on from here once the tab it was put in is gone
// (takeUpKeptBlockFiles). One tab sends it, the one that holds its lock: the
// tab it was put in, and once that one is gone the next. It is asked for under
// one request, so the server takes it once whichever tab sent it.

/** What is kept of a file put in a block. */
export type KeptBlockFile = {
  to: "block";
  pageId: string;
  workspaceId: string;
  blockId: string;
  blockType: string;
  source: string;
  name: string;
  type: string;
  cut?: CutPictureSize;
  /** Its block was taken out here by who put it in: nobody waits for the file. */
  out?: boolean;
  /** On the server since (ms), not in its block yet. */
  up?: { at: number; file: UploadedWorkspaceFile };
  /** Why the server didn't take it. */
  refused?: { error: string; retryable: boolean };
};

function aboutOf(job: BlockUploadJob, blockId: string): KeptBlockFile {
  return {
    to: "block", pageId: job.pageId, workspaceId: job.workspaceId, blockId, blockType: job.blockType, source: job.source,
    name: job.file?.name || job.progress.fileName, type: job.file?.type ?? "", ...(job.cut ? { cut: job.cut } : {}), ...(job.out ? { out: true } : {}),
  };
}

// The files this tab sends, each by the lock it holds, and what lets go of it.
const held = new Map<string, () => void>();
// Those over before they were kept whole.
const over = new Set<string>();
const beingKept = new Set<string>();

/** Waits till no other tab sends the file; false once `signal` aborts. A browser with no such lock goes at once: the server takes it once all the same. */
export function hold(id: string, signal?: AbortSignal): Promise<boolean> {
  if (held.has(id)) return Promise.resolve(true);
  if (!navigator.locks) {
    held.set(id, () => {});
    return Promise.resolve(true);
  }
  return new Promise((resolve) => {
    void navigator.locks.request(`leafen-file-to-send:${id}`, signal ? { signal } : {}, () => new Promise<void>((letGo) => {
      held.set(id, letGo);
      resolve(true);
    })).catch(() => resolve(false));
  });
}

/** Lets another tab send the file. */
export function release(id: string) {
  held.get(id)?.();
  held.delete(id);
}

/** Keeps a job's file on this device, and says whether it could. */
export async function keep(job: BlockUploadJob, blockId: string): Promise<FileKeeping> {
  const userId = job.session?.user.id;
  if (!job.file || !userId) return "none";
  beingKept.add(job.id);
  await hold(job.id);
  const keeping = over.has(job.id) ? "none" : await keepFileToSend(userId, job.id, aboutOf(job, blockId), job.file, job.at);
  beingKept.delete(job.id);
  if (over.delete(job.id)) await forgetFileToSend(userId, job.id).catch(() => undefined);
  else if (keeping === "kept") return keeping;
  release(job.id);
  return keeping;
}

/**
 * The file is where it belongs, or nobody wants it any more: it goes from this
 * device once no change of its page waits here. With `takenBy`, the block a
 * screen here put it in, the server first puts it in the others that wait for
 * it (copies made of the block meanwhile, on pages no screen shows).
 */
export function letGoOf(job: BlockUploadJob, takenBy = "") {
  const userId = job.session?.user.id;
  // Being kept still: it goes once it is (keep).
  if (beingKept.has(job.id)) over.add(job.id);
  if (!userId || beingKept.has(job.id) || (job.keeping !== "kept" && !held.has(job.id))) return;
  void (job.uploaded ? afterKeptChangesWent(job.pageId) : Promise.resolve())
    .then(() => takenBy && job.keeping === "kept" ? fillTheOthers(job, takenBy) : undefined)
    .then(() => forgetFileToSend(userId, job.id)).catch(() => undefined).finally(() => release(job.id));
}

/** Throws where the server couldn't be asked: the file stays then, and the next start asks. */
async function fillTheOthers(job: BlockUploadJob, blockId: string) {
  const session = loadSession();
  if (!job.uploaded || !session || session.user.id !== job.session?.user.id) return;
  await api.attachPageBlockFile(session, job.pageId, blockId, job.uploaded.fileId, job.id).catch((error: unknown) => {
    if (isServerUnreachable(error) || Number(errorField(error, "status") ?? 0) >= 500) throw error;
  });
}

function note(job: BlockUploadJob, about: KeptBlockFile, refused = false) {
  if (job.keeping !== "kept" || !job.session) return Promise.resolve();
  return noteFileToSend(job.session.user.id, job.id, about, refused).catch(() => undefined);
}

/** The server has the file, not in its block yet: it isn't sent again from here for a while. */
export function noteUp(job: BlockUploadJob, blockId: string, file: UploadedWorkspaceFile) {
  void note(job, { ...aboutOf(job, blockId), up: { at: Date.now(), file } });
}

/** The file's block was taken out here, or came back. */
export function noteOut(job: BlockUploadJob, blockId: string) {
  if (!job.error) void note(job, aboutOf(job, blockId));
}

/** The server didn't take the file: it stays here, and says why where its block shows it, or in a notice where none does (`shown`). */
export function noteRefused(job: BlockUploadJob, blockId: string, refused: { error: string; retryable: boolean }, shown: boolean) {
  void note(job, { ...aboutOf(job, blockId), refused }, true).then(() => {
    if (job.keeping === "kept" && !shown) tellKeptFile(job.session!.user.id, { id: job.id, name: job.progress.fileName, why: refused.error });
    release(job.id);
  });
}

/** The file's page or block was deleted, takes nothing of this person's any more, or holds another file (`taken`): the file stays here for them to take. */
export function notePageGone(job: BlockUploadJob, blockId: string, taken: boolean) {
  const name = job.progress.fileName;
  void note(job, aboutOf(job, blockId), true).then(() => {
    if (job.keeping === "kept") tellKeptFile(job.session!.user.id, { id: job.id, name, why: taken ? i18next.t("syncStatusBadge:placeTakenFile", { name }) : "page" });
    release(job.id);
  });
}

/**
 * What isn't there, the server having said that a block or its page isn't:
 * "page", deleted or taking nothing of this person's; "block", taken out of
 * its page; or "nothing" as yet, what was made here still on its way, or no
 * answer to be had.
 */
export async function whatIsGone(session: Session, pageId: string): Promise<"page" | "block" | "nothing"> {
  if (await pageNotYetMade(pageId)) return "nothing";
  const waiting = await pagesWhoseTextWaits().catch(() => "every" as const);
  if (waiting === "every" || waiting.has(pageId)) return "nothing";
  return request<PageActionAccess>(`/pages/${encodeURIComponent(pageId)}?accessOnly=1`, {}, session).then(
    (access) => access.canEdit !== false ? "block" : access.busy ? "nothing" : "page",
    (error) => errorField(error, "status") === 403 || errorField(error, "status") === 404 ? "page" : "nothing",
  );
}

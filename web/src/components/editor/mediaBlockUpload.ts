import { useEffect, useRef, useState } from "react";
import type { ContentGraph, GraphBlock } from "@/contentGraph";
import { triggerBrowserFileDownload } from "@/lib/browserFileDownload";
import type { UploadedWorkspaceFile } from "@/lib/storage";
import { fileTypedByName } from "@/lib/videoFiles";
import { blockItemText } from "./blockItemLabels";
import {
  blockUploadErrorMessage,
  fileBlockType,
  insertedFileBlockType,
  uploadBlockType,
  type DroppedFileBlockType,
} from "./fileDrop";
import { fileSending } from "./blockFileSending";
import {
  blockUploadJob, blockUploadRunning, dropBlockJob, endBlockJob, endTakenJob, noteBlockShown, sendBlockJobAgain, startBlockJob, useBlockUploadJob,
  type BlockFileBatch, type BlockUploadJob, type CutPictureSize, type FollowLater,
} from "./blockUploadJobs";
import { comingFile, tellsNoFile } from "./comingFile";
import { newBlocksBeside } from "./columnLayoutModel";
import { editorBlockChildren } from "./editorBlockIndex";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { blockPutHere } from "./localGraphChanges";
import { keepUploadedFile } from "./mediaBlockUrl";
import { copyFileToPage, takeBroughtFile, type BroughtFile } from "./pastedFileCopies";
import { nativeEditorScope, nativeEditorScopeKey } from "./nativeEditorUndoScopes";
import { replacedPictureSize } from "./frameKeptWidth";

export { blockUploadRunning, useBlockUploadJob, type FollowLater } from "./blockUploadJobs";

// An image, video, audio, PDF or file block holds an uploaded file as its
// managed content (file ID, name, size, type and digest). Files dropped or
// pasted into the editor first become empty blocks of their type; each new
// block takes its file from here and uploads it with its own progress
// (blockUploadJobs.ts).

const pendingBlockFiles = new Map<string, { file: File; batch?: BlockFileBatch }>();

function queueBlockFile(blockId: string, file: File, batch?: BlockFileBatch) {
  pendingBlockFiles.set(blockId, { file, batch });
}

/** Whether the block still holds what it did as the file was put in: a later change to it wins. */
export const sameSource = (block: GraphBlock, job: BlockUploadJob) => (
  block.type === job.blockType && String(block.content.fileId ?? block.content.url ?? "") === job.source);

/**
 * The block takes its finished file wherever it is shown next, and only if
 * nothing changed it meanwhile; so do the copies made of it while it waited.
 * One that can't be written to here is the server's to fill (placeOnServer).
 */
export function useTakeFinishedBlockUpload(adapter: NativeEditorGraphAdapter, block: GraphBlock, job: BlockUploadJob | null) {
  const uploaded = job?.uploaded;
  useEffect(() => {
    if (!job || !uploaded || adapter.readOnly || adapter.workspaceId !== job.workspaceId || adapter.session?.user.id !== job.session?.user.id) return;
    const target = adapter.graph.blocks.find((candidate) => candidate.id === block.id);
    if (!target) return;
    const waiting = [target, ...adapter.graph.blocks.filter((other) => other.id !== target.id && comingFile(other)?.id === job.id)]
      .filter((one) => sameSource(one, job));
    if (waiting.length) {
      if (job.file) keepUploadedFile(uploaded.fileId, job.file);
      // That it was coming is no step of the page's: ⌘Z after leaves an empty block, not one still waiting.
      const empty = waiting.map((one) => tellsNoFile(adapter, one));
      let taken = false;
      const take = () => { taken = true; adapter.replaceBlocks(empty.map((one) => ({ ...one, content: managedMediaContent(uploaded, one, job) }))); };
      if (job.batch) job.batch.step = job.batch.follow(take, job.batch.step) ?? job.batch.step;
      // An editor gone meanwhile takes it all the same, as a step of its own.
      if (!taken) take();
    }
    if (blockUploadJob(block.id)?.id !== job.id) return;
    if (waiting.length || target.content.fileId === uploaded.fileId) endBlockJob(block.id, job, true);
    // Another's is there by now: a copy may wait for this one still (placeOnServer), but where it was to replace what the block held.
    else if (job.source.trim() || !job.session) endTakenJob(block.id, job);
    // The file is taken once, whichever draw of the page sees it first.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [uploaded, block.id]);
}

/**
 * Says in the block, for everyone who has the page, that a file is on its way
 * to it (comingFile), once it has been for a while, and no more once it isn't:
 * they saw an empty block to fill, till the file was up.
 */
export function useTellComingFile(adapter: NativeEditorGraphAdapter, block: GraphBlock, job: BlockUploadJob | null) {
  const id = job?.id ?? "", failed = Boolean(job?.error), coming = Boolean(job?.lasting) && !job?.out && blockUploadRunning(job) && !job?.source.trim();
  const latest = useRef(adapter);
  latest.current = adapter;
  // Taken out by this person, not refused with its page or taken out by someone else: then their file is told of.
  useEffect(() => noteBlockShown(block.id, () => blockPutHere(latest.current.collaborationDocument, block.id)), [block.id]);
  useEffect(() => {
    if (!job || adapter.readOnly || adapter.signal.aborted || (!coming && !failed)) return;
    const live = adapter.graph.blocks.find((candidate) => candidate.id === block.id);
    if (!live) return;
    if (failed && comingFile(live)?.id === id) tellsNoFile(adapter, live);
    if (coming && sameSource(live, job) && comingFile(live)?.id !== id) {
      adapter.fillBlock?.(live, { uploading: { id, name: job.progress.fileName, size: job.size, at: Date.now() } });
    }
    // Said as the file's standing changes, not with each word of its progress.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id, coming, failed, block.id, adapter]);
}

/** A file block takes any file; a media block or an embed, the files whose block it is. */
function mediaFileAccepted(kind: DroppedFileBlockType | "embed", file: File) {
  return kind === "file" || uploadBlockType(file) === kind;
}

// How an image is shown, which it keeps when its file changes.
const IMAGE_PRESENTATION_FIELDS = ["altText", "imageLink"] as const;

/**
 * The content a block takes from its uploaded file: the file itself, the
 * block's caption and, for an image, how the image is shown — one in another
 * picture's place as replacedPictureSize says, but as wide as an upload comes
 * in the place of one the block API made, the width that one was given gone
 * with it (after one dragged to 464, a 206×78 upload stands 174×66 in the
 * middle).
 */
function managedMediaContent(uploaded: UploadedWorkspaceFile, block: GraphBlock, job: BlockUploadJob) {
  const content: Record<string, unknown> = {
    fileId: uploaded.fileId,
    name: uploaded.name,
    size: uploaded.size ?? 0,
    contentType: uploaded.type || "application/octet-stream",
    sha256: uploaded.sha256 ?? "",
  };
  const caption = block.content.caption;
  if (Array.isArray(caption) && caption.length > 0) content.caption = caption;
  // Another picture in its place: not its own cut, nor the copy of its own file a pasted block takes.
  const replaced = block.type === "image" && Boolean(job.source.trim()) && !job.cut && !job.brought;
  const sizes = replaced && block.content.naturalSize === true ? [] : ["width", "sizedWidth", "fullWidth", "withinOwnSize"] as const;
  for (const field of ["captionVisible", ...sizes, "align", "color"] as const) {
    if (block.content[field] !== undefined) content[field] = block.content[field];
  }
  if (block.type === "image") {
    for (const field of IMAGE_PRESENTATION_FIELDS) {
      if (block.content[field] !== undefined && block.content[field] !== "") content[field] = block.content[field];
    }
    if (job.cut) {
      if (block.content.naturalSize !== undefined) content.naturalSize = block.content.naturalSize;
      Object.assign(content, job.cut);
      for (const key of Object.keys(job.cut)) if (content[key] === undefined) delete content[key];
    } else if (replaced && sizes.length) Object.assign(content, replacedPictureSize(block, true));
  }
  return content;
}

/**
 * Sends a file into a block, which takes it when it is up wherever the page
 * shows it (useTakeFinishedBlockUpload): whether it was sent.
 */
export function sendBlockFile(current: NativeEditorGraphAdapter, blockId: string, kind: DroppedFileBlockType | "embed", given: File,
  batch?: BlockFileBatch, cut?: CutPictureSize, turn = false) {
  // A video block's file the browser named no type of goes as the video its name says (fileTypedByName).
  const file = kind === "video" ? fileTypedByName(given) : given;
  return startFor(current, blockId, { file, batch, cut, fileName: file.name || blockItemText("file.label"), ...fileSending(kind, blockId, file.name, file.size) }, turn);
}

/**
 * Puts in a block pasted from another workspace of this server this page's
 * workspace's copy of the file it named there (pastedFileCopies.ts), shown on
 * its way as an upload is, and taken as one is.
 */
export function bringBlockFile(current: NativeEditorGraphAdapter, blockId: string, brought: BroughtFile, batch?: BlockFileBatch, turn = false) {
  const session = current.session;
  if (!session) return false;
  return startFor(current, blockId, {
    brought, batch, fileName: brought.name || blockItemText("file.label"),
    send: (running) => copyFileToPage(session, running.pageId, brought, running.controller.signal),
    failed: (failure) => ({ error: blockUploadErrorMessage(failure, brought.name, "unknown"), retryable: true }),
  }, turn);
}

/** Puts a file on its way to a block of the page, which takes it when it is there; false where the block is gone or can't be written to. */
function startFor(current: NativeEditorGraphAdapter, blockId: string,
  what: Pick<BlockUploadJob, "file" | "brought" | "batch" | "cut" | "send" | "failed"> & { fileName: string }, turn: boolean) {
  const before = current.graph.blocks.find(candidate => candidate.id === blockId);
  if (!before || current.readOnly) return false;
  startBlockJob(blockId, {
    ...what, pageId: current.pageId, workspaceId: current.workspaceId, sessionToken: current.session?.token, session: current.session ?? undefined,
    blockType: before.type, source: String(before.content.fileId ?? before.content.url ?? ""),
  }, { turn });
  return true;
}

/**
 * Uploads a chosen, dropped or pasted file into a media block; the block takes
 * it through the editor that is current when the upload ends, so edits made
 * meanwhile are kept. `cut` with the block's own picture, cropped (croppedPictureSize).
 */
export function useMediaBlockUpload(
  adapter: NativeEditorGraphAdapter,
  block: GraphBlock,
  kind: DroppedFileBlockType | "embed",
) {
  const latest = useRef({ adapter, block });
  latest.current = { adapter, block };
  const job = useBlockUploadJob(block.id, comingFile(block)?.id);
  const [localError, setLocalError] = useState("");

  function start(file: File, batch?: BlockFileBatch, cut?: CutPictureSize, turn = false) {
    const sent = sendBlockFile(latest.current.adapter, block.id, kind, file, batch, cut, turn);
    if (sent) setLocalError("");
    return sent;
  }

  function upload(file: File | undefined, cut?: CutPictureSize) {
    if (!file) return;
    if (mediaFileAccepted(kind, file)) {
      start(file, undefined, cut);
      return;
    }
    // Another kind of file makes the block that file's own and uploads there
    // (a picture given to an audio block or a PDF block's replacement becomes
    // a picture, a PDF given to a video block a PDF, a document given to a
    // PDF block an embed of it).
    const { adapter: current } = latest.current;
    const before = current.graph.blocks.find(candidate => candidate.id === block.id);
    if (!before || current.readOnly) return;
    dropBlockJob(block.id);
    setLocalError("");
    queueBlockFile(block.id, file);
    const caption = Array.isArray(before.content.caption) && before.content.caption.length > 0 ? { caption: before.content.caption } : {};
    current.replaceBlocks([{ ...before, type: uploadBlockType(file), content: caption }]);
  }

  // A block made for a dropped or pasted file uploads it when it appears; one
  // pasted from another workspace takes its copy of the file it named there.
  useEffect(() => {
    if (blockUploadJob(block.id)) return;
    const brought = takeBroughtFile(block.id);
    if (brought) {
      // The file comes in the paste's own step, the page's latest as its blocks first show: one ⌘Z takes the
      // paste away whole, the pasted picture there at once.
      const history = nativeEditorScope(nativeEditorScopeKey(latest.current.adapter)), step = history?.latestStep();
      const batch = history && step ? { follow: (change: () => void, at: unknown) => history.follow(at, change), step } : undefined;
      if (bringBlockFile(latest.current.adapter, block.id, brought, batch, true)) setLocalError("");
      return;
    }
    const pending = pendingBlockFiles.get(block.id);
    if (!pending) return;
    if (start(pending.file, pending.batch, undefined, true)) pendingBlockFiles.delete(block.id);
    // The upload belongs to the block, not to each render's editor.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [block.id]);

  const running = blockUploadRunning(job);
  // A refused upload can be sent again as it was — once the organization's
  // storage is freed or its limit raised, the same file goes through — and one
  // this device keeps can be taken from it, where it may be the only copy.
  const failed = !running && !localError && job?.error ? job : null;
  const again = failed?.retryable && blockUploadJob(block.id) === failed ? () => { void sendBlockJobAgain(block.id); } : undefined;
  const save = failed?.keeping === "kept" ? () => { void saveKeptFile(failed); } : undefined;
  return { progress: running ? job!.progress : null, file: running ? job!.file ?? null : null, error: localError || job?.error || "",
    setError: setLocalError, upload, retry: again, save };
}

// How long the download's address stays, the browser reading it meanwhile.
const SAVED_ADDRESS_MS = 60_000;

async function saveKeptFile(job: BlockUploadJob) {
  const file = job.file ?? await job.read?.();
  if (file) await triggerBrowserFileDownload(file, job.progress.fileName, { revokeAfterMs: SAVED_ADDRESS_MS });
}

/**
 * Where files go: after a block (null: the page's end), before or after the block they were let go over (fileDropMode),
 * inside an empty column ("inside"), or in a column of their own beside one ("left", "right").
 */
export type FilePlace = string | null | { id: string; mode: string };

/**
 * Turns dropped or pasted files into blocks at a place, one block per file
 * in order, however many; each new block uploads its own file. Each file's
 * block is the one for the way it came (insertedFileBlockType): a PDF a file
 * row, not a PDF block, a dropped Word file an embed of it. Before a block is
 * after the one before it, or first where it stands.
 */
export function insertEditorFiles(adapter: NativeEditorGraphAdapter, place: FilePlace, files: readonly File[],
  how: "dropped" | "pasted" = "dropped", follow?: FollowLater) {
  const ids: string[] = [];
  if (adapter.readOnly) return ids;
  const batch = follow ? { follow, step: null } : undefined;
  if (place && typeof place === "object" && (place.mode === "left" || place.mode === "right")) {
    const { id, mode } = place, whole = files.filter((file) => file.size > 0), types = whole.map((file) => insertedFileBlockType(file, how));
    let made: string[] = [];
    const change = (graph: ContentGraph) => { const beside = newBlocksBeside(graph, id, types, mode); made = beside?.ids ?? []; return beside; };
    if (!adapter.changeLayout(change)) return ids;
    made.forEach((blockId, at) => queueBlockFile(blockId, whole[at]!, batch));
    return made;
  }
  const before = place && typeof place === "object" && place.mode === "before"
    ? adapter.graph.blocks.find((block) => block.id === place.id) : undefined;
  const siblings = before ? editorBlockChildren(adapter.graph, before.parentId ?? null) : [];
  const at = before ? siblings.findIndex((block) => block.id === before.id) : -1;
  let previous = place && typeof place === "object" ? (at > 0 ? siblings[at - 1].id : place.id) : place;
  // First where its first stands, or in the empty column named.
  const holder = place && typeof place === "object" && place.mode === "inside" ? place.id : before?.parentId ?? null;
  const first = at === 0 || Boolean(place && typeof place === "object" && place.mode === "inside");
  for (const file of files.filter((candidate) => candidate.size > 0)) {
    const type = insertedFileBlockType(file, how);
    const inserted = first && !ids.length ? adapter.insertChild(holder, type, {}, null) : adapter.insertAfter(previous, type, {});
    if (!inserted) break;
    queueBlockFile(inserted.id, file, batch);
    previous = inserted.id;
    ids.push(inserted.id);
  }
  return ids;
}

/** Whether a block holds a file that a file dropped on it takes the place of (dropOnFileBlock). */
export function takesDroppedFile(block: GraphBlock | undefined): block is GraphBlock & { type: "file" | "image" } {
  return !!block && (block.type === "file" || block.type === "image")
    && String(block.content.fileId ?? block.content.url ?? "").trim() !== "";
}

/**
 * Files dropped on a block that holds a file: a file row takes the first of
 * them as its
 * file, whatever it is, and a picture a first file that is a picture; the
 * rest, and a file that is no picture dropped on one, go nowhere — no block
 * is made. False for any other block, after which the files make blocks.
 */
export function dropOnFileBlock(adapter: NativeEditorGraphAdapter, blockId: string | null, files: readonly File[]) {
  const block = blockId ? adapter.graph.blocks.find((candidate) => candidate.id === blockId) : undefined;
  if (!takesDroppedFile(block)) return false;
  const first = files[0];
  if (first && (block.type === "file" || fileBlockType(first) === "image")) sendBlockFile(adapter, block.id, block.type, first);
  return true;
}

/** The page's history a drop's blocks are made in and chosen by, as a paste's: the editor's controller. */
export type FileInsertionHistory = { run(change: () => void): void; choosePasted(ids: readonly string[]): void; follow: FollowLater };

/**
 * Dropped files become blocks in one step of the page's history, and the
 * blocks they made are chosen with no caret, as a paste's (choosePasted) —
 * a picture alone or five files at once, the new blocks washed blue, ready
 * for Delete, a drag or their menu.
 */
export function useEditorFileInsertion(adapter: NativeEditorGraphAdapter, history?: Partial<FileInsertionHistory>,
  setSelection?: (selection: ReadonlySet<string>) => void) {
  return (place: FilePlace, files: readonly File[]) => {
    let made: readonly string[] = [];
    const insert = () => { made = insertEditorFiles(adapter, place, files, "dropped", history?.follow); };
    if (history?.run) history.run(insert); else insert();
    if (!made.length) return made;
    if (history?.choosePasted) history.choosePasted(made); else setSelection?.(new Set(made));
    return made;
  };
}

import { request } from "@/apiTransport";
import type { FileTransferFile } from "@/fileTransferWire.generated";
import { newId } from "@/lib/ids";
import type { UploadedWorkspaceFile } from "@/lib/storage";
import { nativeWorkspaceFileLocator } from "@/lib/workspaceFileTransport";
import type { Session } from "@/types";
import type { PastedBlock } from "./markdownPasteTypes";

// Blocks copied on a page of another workspace of this server name that
// workspace's files, which a block here can't name: the page refused the
// whole paste, and only its first line stayed (2026-12-02: a quote, a heading
// and two columns with a picture). Each such file block pastes empty, as a
// pasted file's block does, and takes this workspace's own copy of the file
// as an upload ends (page_file_bring.go, mediaBlockUpload.ts), so a paste
// into another workspace keeps its pictures and their captions.

/** The file a pasted block named in the workspace it was copied in. */
export type BroughtFile = { fileId: string; workspaceId: string; name: string; requestId: string };

// A block's file fields; what else it holds — its caption, size, alignment,
// a picture's alt text and link — it keeps.
const FILE_FIELDS = ["fileId", "name", "size", "contentType", "sha256", "fileName"] as const;
const FILE_TYPES = new Set(["image", "video", "audio", "pdf", "file", "embed"]);

/** The file a block copied in `workspaceId` names there, which a paste in another workspace brings. */
export function broughtFileOf(type: string, content: Record<string, unknown> | undefined, workspaceId: string): BroughtFile | null {
  const fileId = typeof content?.fileId === "string" ? content.fileId.trim() : "";
  if (!FILE_TYPES.has(type) || !fileId || content?.source === "external" || (typeof content?.url === "string" && content.url.trim())) return null;
  const name = typeof content?.name === "string" ? content.name : "";
  return { fileId, workspaceId, name, requestId: newId() };
}

/**
 * Blocks as a paste puts them in a page of workspace `here`: a file block
 * copied in another workspace goes in empty, bringing its file; one copied
 * here keeps its file and brings none.
 */
export function withFilesBroughtTo(blocks: readonly PastedBlock[], here: string): PastedBlock[] {
  return blocks.map((block) => {
    const children = block.children ? { children: withFilesBroughtTo(block.children, here) } : {};
    const { brings, ...rest } = block;
    if (!brings || brings.workspaceId === here) return { ...rest, ...children };
    const content = { ...(block.content as Record<string, unknown> | undefined) };
    for (const field of FILE_FIELDS) delete content[field];
    return { ...rest, content: content as PastedBlock["content"], brings, ...children };
  });
}

const queued = new Map<string, BroughtFile>();

/** The pasted block put in as `blockId` takes the file it brings when it is shown (takeBroughtFile). */
export function queueBroughtFile(blockId: string, block: PastedBlock) {
  if (block.brings) queued.set(blockId, block.brings);
}

/** The file a block just put in brings, once. */
export function takeBroughtFile(blockId: string): BroughtFile | null {
  const brought = queued.get(blockId) ?? null;
  queued.delete(blockId);
  return brought;
}

/** This page's workspace's copy of a file another workspace keeps, as an upload answers its file (page_file_bring.go). */
export async function copyFileToPage(session: Session, pageId: string, brought: BroughtFile, signal: AbortSignal): Promise<UploadedWorkspaceFile> {
  const file = await request<FileTransferFile>(`/pages/${encodeURIComponent(pageId)}/file-copies`, {
    method: "POST", body: JSON.stringify({ requestId: brought.requestId, fileId: brought.fileId }), signal,
  }, session);
  return { fileId: file.id, key: file.id, url: nativeWorkspaceFileLocator(file.id), name: file.name,
    type: file.contentType || undefined, size: file.size, sha256: file.sha256 };
}

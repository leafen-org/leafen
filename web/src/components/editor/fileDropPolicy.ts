import { i18next } from "@/i18n";
import { isSandboxedHtmlFile } from "@/lib/fileSecurity";
import { waitingNoteText } from "@/lib/pendingChoice";
import { serverAway } from "@/lib/serverAnswers";
import type { UploadProgress } from "@/lib/storage";
import type { BlockType } from "@/lib/types";
import { fileTypeByNameToo } from "@/lib/videoFiles";

// One upload progress, the storage's (it says when the server isn't answering).
export type { UploadProgress, UploadProgressPhase } from "@/lib/storage";

export type DroppedFileBlockType = Extract<BlockType, "image" | "video" | "audio" | "pdf" | "file">;
export type BlockUploadProgress = UploadProgress & { fileName: string };

/**
 * The block a file is shown in by its type — a video whose type the browser
 * didn't name by its name's ending (fileTypeByNameToo), whichever way it
 * came: a picture, video, sound or PDF its own kind, any other file a file.
 */
export function fileBlockType(file: File): DroppedFileBlockType {
  const type = fileTypeByNameToo(file);
  if (type.startsWith("image/")) return "image";
  if (type.startsWith("video/")) return "video";
  if (type.startsWith("audio/")) return "audio";
  if (type === "application/pdf") return "pdf";
  return "file";
}

/**
 * The block a file given to a media block's or an embed's upload makes: a
 * picture, video, sound or PDF its own kind of
 * block, whichever block it was given to; any other file an embed of it — a
 * Word, Excel, PowerPoint or CSV file its document, a text file its words,
 * a .bin its row in the frame (ManagedEmbedBlock). An HTML file stays a
 * file row, as the server keeps it to open only in its own frame.
 */
export function uploadBlockType(file: File): DroppedFileBlockType | "embed" {
  const type = fileBlockType(file);
  if (type !== "file") return type;
  return isSandboxedHtmlFile(file) ? "file" : "embed";
}

// The documents a drop from outside shows in an embed, by the name's extension
// whatever type the browser gives it (a .docx with no type framed, a .bin
// typed as Word a row). Every other file — a PDF, .xlsx, .xltx, .pptm, .ppsx, .potx,
// OpenDocument text, slides and drawings, CSV, text, Markdown, JSON, ZIP,
// EPUB — is a row there too.
const DROPPED_EMBED_EXTENSIONS: ReadonlySet<string> = new Set([
  "doc", "docx", "docm", "dot", "dotx", "rtf", "xls", "xlsm", "xlsb", "ods", "ppt", "pptx", "key", "pages", "numbers",
]);

/**
 * The block a file dropped or pasted on a page makes: a picture, video or
 * sound its own kind; dropped, a Word, Excel, PowerPoint, OpenDocument sheet,
 * RTF or Apple iWork document of the extensions above an embed of it
 * (ManagedEmbedBlock); anything else a file row — a PDF too, dropped or
 * pasted, and every pasted document (a pasted .docx, .pptx or .doc a row).
 */
export function insertedFileBlockType(file: File, how: "dropped" | "pasted"): DroppedFileBlockType | "embed" {
  const type = fileBlockType(file);
  if (type === "image" || type === "video" || type === "audio") return type;
  const extension = /\.([^./\\]+)$/u.exec(file.name.trim())?.[1]?.toLowerCase() ?? "";
  return how === "dropped" && DROPPED_EMBED_EXTENSIONS.has(extension) ? "embed" : "file";
}

export function blockUploadScope(type: DroppedFileBlockType) {
  if (type === "image") return "blocks/images";
  if (type === "video") return "blocks/videos";
  if (type === "audio") return "blocks/audio";
  return "blocks/files";
}

export function blockUploadProgressLabel(progress: UploadProgress) {
  if (progress.waiting) return serverAway() ? i18next.t("blockItem:uploadWhenConnected") : waitingNoteText();
  if (progress.phase === "preparing") return i18next.t("blockItem:uploadPreparing");
  if (progress.phase === "finalizing") return i18next.t("blockItem:uploadFinalizing");
  if (progress.phase === "complete") return i18next.t("blockItem:uploadComplete");
  return i18next.t("blockItem:uploadUploading");
}

import { activePersistentGeneratedLabels } from "@/lib/persistentGeneratedLabels";
import { appReadsFromRight } from "@/lib/textDirection";
import { newId } from "@/lib/ids";
import { nativeWorkspaceFileLocator } from "@/lib/workspaceFileTransport";
import { blockWebAddress } from "../editor/mediaBlockUrl";

const IMAGE_EXT = /\.(avif|gif|jpe?g|png|svg|webp)(?:[?#].*)?$/i;
const PDF_EXT = /\.pdf(?:[?#].*)?$/i;

export interface FileAttachment {
  id: string;
  source?: "external";
  fileId?: string;
  key?: string;
  uploadId?: string;
  bucket?: string;
  name: string;
  url: string;
  type?: string;
  contentType?: string;
  size?: number;
  sha256?: string;
  sourceUrl?: string;
  notionFileSource?: string;
  notionFileExpiryTime?: string;
  notionFileCopied?: boolean;
}

function asString(value: unknown) {
  return typeof value === "string" ? value.trim() : "";
}

function nameFromDataUrl(url: string) {
  const labels = activePersistentGeneratedLabels();
  const match = /^data:([^;,]+)/.exec(url);
  if (!match) return labels.uploadedFile;
  if (match[1].startsWith("image/")) return labels.image;
  return match[1].split("/").at(-1) || labels.uploadedFile;
}

function safeDecode(value: string) {
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
}

export function fileNameFromUrl(url: string) {
  const untitled = activePersistentGeneratedLabels().untitled;
  const value = url.trim();
  if (!value) return untitled;
  if (value.startsWith("data:")) return nameFromDataUrl(value);
  try {
    const parsed = new URL(value);
    const pathname = parsed.pathname.split("/").filter(Boolean).at(-1) ?? "";
    return safeDecode(pathname) || parsed.hostname || untitled;
  } catch {
    return safeDecode(value.split(/[/?#]/).filter(Boolean).at(-1) ?? "") || untitled;
  }
}

function normalizeOne(value: unknown): FileAttachment | null {
  if (!value) return null;
  if (typeof value === "string") {
    const url = value.trim();
    return url ? { id: url, name: fileNameFromUrl(url), url } : null;
  }
  if (typeof value !== "object") return null;

  const record = value as Record<string, unknown>;
  const source = record.source === "external" ? "external" as const : undefined;
  // A linked file keeps its address and name as written, spaces too ("a
  // b.com", " "), so writing the cell back keeps them; what opens of it
  // is fileAttachmentAddress's.
  const given = (field: unknown) => (source && typeof field === "string" ? field : "");
  const fileId = asString(record.fileId);
  const key = asString(record.key) || asString(record.fileKey) || fileId;
  const uploadId = asString(record.uploadId) || asString(record.fileUploadId);
  const bucket = asString(record.bucket) || asString(record.fileBucket);
  const sourceUrl = asString(record.sourceUrl);
  const url = given(record.url) || asString(record.url) || asString(record.src) || asString(record.href) || sourceUrl
    || (fileId ? nativeWorkspaceFileLocator(fileId) : key);
  if (!url && !key && !uploadId) return null;

  const id = asString(record.id) || fileId || uploadId || key || url;
  const name = given(record.name) || asString(record.name) || asString(record.fileName) || fileNameFromUrl(url);
  const type = asString(record.type) || asString(record.mimeType) || asString(record.contentType) || undefined;
  const contentType = asString(record.contentType) || type;
  const size = typeof record.size === "number" && Number.isFinite(record.size)
    ? record.size
    : undefined;
  const notionFileSource = asString(record.notionFileSource) || undefined;
  const notionFileExpiryTime = asString(record.notionFileExpiryTime) || undefined;
  const notionFileCopied = typeof record.notionFileCopied === "boolean" ? record.notionFileCopied : undefined;
  const sha256 = asString(record.sha256) || undefined;

  return {
    id,
    source,
    fileId: fileId || undefined,
    key: key || undefined,
    uploadId: uploadId || undefined,
    bucket: bucket || undefined,
    name,
    url,
    type,
    contentType,
    size,
    sha256,
    sourceUrl: sourceUrl || undefined,
    notionFileSource,
    notionFileExpiryTime,
    notionFileCopied,
  };
}

export function graphFilePropertyValue(value: unknown): Array<
  | { source: "external"; url: string; name: string }
  | { fileId: string; name: string; size: number; contentType: string; sha256: string }
> {
  const result: ReturnType<typeof graphFilePropertyValue> = [];
  // A value holds one address, and one uploaded file, once: where it is
  // first named (the server's parseGraphFileValueItemsOf keeps the same).
  const held = new Set<string>();
  for (const file of normalizeFileAttachments(value)) {
    const named = file.source === "external" ? `external ${file.url}` : `file ${file.fileId}`;
    if (held.has(named)) continue;
    held.add(named);
    if (file.source === "external") {
      result.push({ source: "external", url: file.url, name: file.name });
      continue;
    }
    if (!file.fileId || file.size == null || !file.contentType || !file.sha256) continue;
    result.push({
      fileId: file.fileId,
      name: file.name,
      size: file.size,
      contentType: file.contentType,
      sha256: file.sha256,
    });
  }
  return result;
}

/**
 * A value's files, each by an ID of its own. A linked file's is its address:
 * in a value kept before an address was held once, its second and later
 * carry their place among them too, so that a list drawn by them leaves
 * none behind and a change of one is of that one alone.
 */
export function normalizeFileAttachments(value: unknown): FileAttachment[] {
  const values = Array.isArray(value) ? value : value ? [value] : [];
  const taken = new Set<string>();
  return values
    .map(normalizeOne)
    .filter((item): item is FileAttachment => item !== null)
    .map((item) => {
      let id = item.id;
      for (let place = 2; taken.has(id); place += 1) id = `${item.id} ${place}`;
      taken.add(id);
      return id === item.id ? item : { ...item, id };
    });
}

/** A file a files property holds by its address alone, named by the whole of it. */
export function linkedFile(url: string): FileAttachment {
  return { id: newId(), source: "external", name: url, url };
}

/**
 * Where a file of a files property shows and opens from: an uploaded file's
 * own address; a linked one's, which may be any text, only when written as
 * a web address with its scheme
 * — never a path or page of this app nor another scheme (blockWebAddress);
 * "" for none.
 */
export function fileAttachmentAddress(file: FileAttachment) {
  if (file.source !== "external") return file.url;
  return /^https?:\/\//iu.test(file.url.trim()) ? blockWebAddress(file.url) : "";
}

/**
 * Whether a file shows as a picture: by its type, or by its address's or
 * name's extension; a linked file also when it is a photo of the service
 * page covers come from, whose addresses name no extension
 * ("https://images.unsplash.com/photo-…?w=800"). Another linked address
 * without one stays a link, as the cell can't tell what it holds.
 */
export function isImageAttachment(file: FileAttachment) {
  return (
    file.type?.startsWith("image/") ||
    file.url.startsWith("data:image/") ||
    IMAGE_EXT.test(file.name) ||
    IMAGE_EXT.test(file.url) ||
    (file.source === "external" && isPhotoServiceAddress(file.url))
  );
}

const PHOTO_SERVICE_HOSTS = new Set(["images.unsplash.com"]);

function isPhotoServiceAddress(url: string) {
  try {
    const parsed = new URL(url.trim());
    return /^https?:$/u.test(parsed.protocol) && PHOTO_SERVICE_HOSTS.has(parsed.hostname.toLowerCase());
  } catch {
    return false;
  }
}

export function isPdfAttachment(file: FileAttachment) {
  return (
    file.type?.split(";", 1)[0]?.trim().toLowerCase() === "application/pdf" ||
    file.url.toLowerCase().startsWith("data:application/pdf") ||
    PDF_EXT.test(file.name) ||
    PDF_EXT.test(file.url)
  );
}

export function firstImageAttachment(value: unknown) {
  return normalizeFileAttachments(value).find(isImageAttachment);
}

/**
 * A size: binary units, the unit the size itself reaches, then one decimal at
 * most — "1023 B", "1 KiB", "1.1 KiB" (1,100 B), "1.5 KiB" (1,516 B), "120.6
 * KiB" (123,456 B), "1024 KiB" (1,048,575 B, a byte short of a mebibyte), "1
 * MiB", "6.7 MiB" (7,000,000 B). A file turned into another block keeps its
 * words. Every file here takes this one rule, however it came in.
 * Where the app reads from the right (Arabic, Hebrew) the size is set apart
 * as a left-to-right run, so it reads number then unit — "0 B", never "B 0"
 * — on its own and inside a sentence, as a picker's choice too.
 */
export function formatFileSize(size?: number) {
  if (size == null || !Number.isFinite(size)) return "";
  if (size < 1024) return sizeRun(`${size} B`);
  const units = ["KiB", "MiB", "GiB", "TiB"];
  let value = size / 1024;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit += 1;
  }
  return sizeRun(`${Number(value.toFixed(1))} ${units[unit]}`);
}

function sizeRun(text: string) {
  return appReadsFromRight() ? `\u2066${text}\u2069` : text;
}

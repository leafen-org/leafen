import { useSyncExternalStore } from "react";
import type { GraphBlock } from "@/contentGraph";
import { pictureShownAt } from "@/lib/outsidePictures";
import { createUrlMetadataApi } from "@/urlMetadataApi";
import { blockItemText } from "./blockItemLabels";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { embedBecomesBookmark } from "./embedMadeBookmark";
import { givenWebLink } from "./mediaBlockUrl";
import { blockTypeForPastedAssetUrl } from "./mediaEmbeds";
import { keptSized } from "./frameKeptWidth";

/**
 * A link given in an empty picture's, video's, sound's or PDF's link window
 * makes the block what the link is: in the picture's window "a example.dev",
 * "https://example.com/" and "https://example.com/a" become an embed;
 * "…/a.png" stays a picture, a YouTube page and "…/a.mp4" become a video and
 * "…/a.pdf" a PDF. The video's window makes a picture of "…/a.png", and the
 * video's, the sound's and the PDF's each an embed of "https://example.com/".
 * A file's window keeps any link as its file.
 * The kind is read from the address first, as a pasted link's is
 * (blockTypeForPastedAssetUrl). An address with no file ending is taken at
 * once as the embed it most often is (a link a site refuses to be framed by
 * as a bookmark, as an embed's), and then read through the server
 * (readLinkedPicture). Returns the window's refusal, "" when taken: the
 * embed's words in every media window, one refusal for them all ("유효한
 * 링크를 입력하세요.").
 */
export function giveMediaLink(adapter: NativeEditorGraphAdapter, block: GraphBlock, value: string,
  content: Record<string, unknown> = {}) {
  const url = givenWebLink(value);
  if (!url) return blockItemText("embed.invalidLink");
  const known = blockTypeForPastedAssetUrl(url);
  const kind = known ?? (embedBecomesBookmark(url) ? "bookmark" : "embed");
  if (kind === block.type) adapter.updateBlock(block, { url, ...content });
  else adapter.replaceBlocks([{ ...block, type: kind, content: { url } }]);
  if (!known && kind === "embed") void readLinkedPicture(adapter, block.id, url);
  return "";
}

/**
 * The box, in px, the picture an SVG link became is given (its
 * "block_width" 400 with "block_preserve_scale"): the picture no wider than
 * the box less its 8px sides, at its own size where it is narrower, at the
 * box's start ("placehold.co/600x400" from the picture's window and from the
 * embed's a 400 block, the picture 384 × 256; "placehold.co/200x100" a 400
 * block, the picture 200 × 100 at its start).
 */
export const LINKED_SVG_BOX = 400;

// The embeds whose link is being read (readLinkedPicture), by block id, and
// who watches them.
const linksRead = new Set<string>();
const linkReadWatchers = new Set<() => void>();

function markLinkRead(blockId: string, reading: boolean) {
  if (reading) linksRead.add(blockId);
  else linksRead.delete(blockId);
  for (const watcher of linkReadWatchers) watcher();
}

function watchLinkReads(watcher: () => void) {
  linkReadWatchers.add(watcher);
  return () => void linkReadWatchers.delete(watcher);
}

/** Whether the embed's link is being read here (readLinkedPicture), its frame waiting for the read. */
export function useLinkBeingRead(blockId: string) {
  return useSyncExternalStore(watchLinkReads, () => linksRead.has(blockId));
}

/**
 * An address with no file ending, given to a picture's, video's, sound's,
 * PDF's or embed's link window, or pasted and made an embed, is read through
 * the server once taken as an embed: one whose server answers it is an SVG
 * picture becomes a picture in a 400px box (LINKED_SVG_BOX), where any other
 * picture behind such an address stays an embed in a box of the picture's
 * own size, its frame the picture's height and its block its width, no
 * wider than the column ("block_width" and "block_height": a PNG of 300 ×
 * 200 an embed of 300 × 216, one of 150 × 150 150 × 166, one of 400 × 1500
 * 400 × 1516, one of 800 × 300 or 1200 × 900 the column wide, 316 and 916
 * high — from the embed's window and from a paste too). The embed it was
 * taken as changes only while it is still that embed of that link, never
 * sized; its frame waits for the read (useLinkBeingRead).
 */
export async function readLinkedPicture(adapter: NativeEditorGraphAdapter, blockId: string, url: string) {
  if (!adapter.session) return;
  markLinkRead(blockId, true);
  try {
    await readLinkedPictureBox(adapter, blockId, url);
  } finally {
    markLinkRead(blockId, false);
  }
}

async function readLinkedPictureBox(adapter: NativeEditorGraphAdapter, blockId: string, url: string) {
  if (!adapter.session) return;
  const found = await createUrlMetadataApi().readUrlMetadata(adapter.session, url, adapter.signal)
    .then((response) => response.metadata, () => null);
  const type = found?.contentType ?? "";
  if (!type.startsWith("image/") || adapter.signal.aborted || adapter.readOnly) return;
  const unsized = () => {
    const block = adapter.graph.blocks.find((candidate) => candidate.id === blockId);
    return block?.type === "embed" && block.content.url === url && !keptSized(block.content) ? block : undefined;
  };
  if (type === "image/svg+xml") {
    const block = unsized();
    if (block) adapter.replaceBlocks([{ ...block, type: "image", content: { url, blockWidth: LINKED_SVG_BOX } }]);
    return;
  }
  const size = await pictureSize(url, adapter.signal);
  const block = unsized();
  if (!size || !block || adapter.signal.aborted || adapter.readOnly) return;
  const box = { blockWidth: size.width, height: size.height };
  if (adapter.fillBlock) adapter.fillBlock(block, box);
  else adapter.updateBlock(block, box);
}

/** A picture's own pixel size, read by loading it as the page would; null when it does not load. */
async function pictureSize(address: string, signal: AbortSignal) {
  const url = await pictureShownAt(address, signal);
  if (!url || signal.aborted) return null;
  return new Promise<{ width: number; height: number } | null>((resolve) => {
    const image = new Image();
    const done = (size: { width: number; height: number } | null) => {
      signal.removeEventListener("abort", stop);
      image.onload = image.onerror = null;
      resolve(size);
    };
    const stop = () => { image.src = ""; done(null); };
    image.onload = () => done(image.naturalWidth > 0 && image.naturalHeight > 0
      ? { width: image.naturalWidth, height: image.naturalHeight } : null);
    image.onerror = () => done(null);
    signal.addEventListener("abort", stop, { once: true });
    image.referrerPolicy = "no-referrer";
    image.src = url;
  });
}

/** The px box of a picture a link window made from an SVG (LINKED_SVG_BOX), where no drag has sized it since. */
export function linkedPictureBox(block: GraphBlock): number | undefined {
  const { blockWidth: box } = block.content;
  if (block.type !== "image" || keptSized(block.content)) return undefined;
  return typeof box === "number" && Number.isFinite(box) && box > 16 ? box : undefined;
}

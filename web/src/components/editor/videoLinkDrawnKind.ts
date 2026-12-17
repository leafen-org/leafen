import { isManagedFileBlock, type GraphBlock } from "@/contentGraph";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { keptSized } from "./frameKeptWidth";
import { UPLOAD_DRAWN_NARROWER_MOST } from "./imagePlacement";
import { embedServiceOf } from "./embedServices";
import { blockTypeForPastedAssetUrl, embedWindowBlockType, linkPlaysAsVideo } from "./mediaEmbeds";

/** The kinds a video block's link may draw as instead of a video, and an embed's as a sound or a video. */
export type VideoLinkDrawnKind = "image" | "audio" | "pdf" | "video";

/**
 * What a video block whose link is no video draws as: a picture's, a
 * sound's or a PDF's address — which the block API, an import or Markdown
 * may give a video block, where the editor's link windows make that kind's
 * own block — draws as that kind's block draws it (the picture at its own
 * size, or its "not found" plate; the sound's bar; the PDF's pages). A video
 * file's or a streaming site's address plays (linkPlaysAsVideo), and any
 * other is framed as its page; an uploaded video is always a video.
 */
export function videoLinkDrawnKind(block: GraphBlock): VideoLinkDrawnKind | null {
  if (block.type !== "video" || isManagedFileBlock(block) || typeof block.content.url !== "string") return null;
  const url = block.content.url.trim();
  if (!url || linkPlaysAsVideo(url)) return null;
  const kind = blockTypeForPastedAssetUrl(url);
  return kind === "image" || kind === "audio" || kind === "pdf" ? kind : null;
}

/**
 * What an embed whose link is a sound's or a video file's draws as where it
 * keeps no size of its own — one page Markdown or an import made; the block
 * API's box, a frame's height or a read link is a size —: that kind's block,
 * as the embed's link window makes one of such a link (embedWindowBlockType:
 * "…/a.mp3" a sound's bar, "…/a.ogg" a video). A picture's address draws at
 * its own size in the embed itself (pictureAtOwnSize), a PDF's as a PDF
 * (embedShowsPdf).
 */
export function embedLinkDrawnKind(block: GraphBlock): "audio" | "video" | null {
  const { url, height, blockWidth, frameShape, linkedType } = block.content;
  if (block.type !== "embed" || isManagedFileBlock(block) || typeof url !== "string" || embedServiceOf(block)) return null;
  if ([height, blockWidth, frameShape, linkedType].some((key) => key !== undefined) || keptSized(block.content)) return null;
  const kind = embedWindowBlockType(url.trim());
  return kind === "audio" || kind === "video" ? kind : null;
}

/**
 * The pages' height, in px, of the PDF such a block draws, where it keeps
 * none: a PDF block the block API made has pages this high.
 */
const DRAWN_PDF_HEIGHT = 500;

/** The block as its link's kind draws it: that kind's, a PDF's pages 500 high (DRAWN_PDF_HEIGHT). */
export function videoLinkDrawnBlock(block: GraphBlock, kind: VideoLinkDrawnKind): GraphBlock {
  return kind === "pdf" ? { ...block, type: kind, content: { height: DRAWN_PDF_HEIGHT, ...block.content } } : { ...block, type: kind };
}

/** What the server read a video's or an embed's link to be as the block API made it. */
type LinkRead = { type: "image"; width: number; height: number } | { type: "audio" | "pdf" };

/**
 * The read the block keeps for the link it has now (the server's
 * notion_block_link_read.go), or null: a link written again since is drawn by
 * itself.
 */
function blockLinkRead(block: GraphBlock): LinkRead | null {
  const { url, linkedUrl, linkedType, pixelWidth, pixelHeight } = block.content;
  if (block.type !== "video" && block.type !== "embed" || isManagedFileBlock(block) || typeof url !== "string" || !url || linkedUrl !== url) return null;
  if (linkedType === "audio" || linkedType === "pdf") return { type: linkedType };
  const sides = [pixelWidth, pixelHeight].map((side) => typeof side === "number" && Number.isInteger(side) && side > 0 ? side : 0);
  return linkedType === "image" && sides[0] && sides[1] ? { type: "image", width: sides[0], height: sides[1] } : null;
}

/** A block's content but for keys. */
function without(content: GraphBlock["content"], ...keys: string[]) {
  const kept = { ...content };
  for (const key of keys) delete kept[key];
  return kept;
}

/** A read picture with a side shorter than this is drawn as a picture, not framed. */
const FRAMED_PICTURE_LEAST = 100;
/** The box a read sound or PDF gives a video, and its frame's height: 400 wide, the frame 4:3 (384 × 288). */
const READ_FILE_BOX = 400;
const READ_FILE_FRAME_HEIGHT = 288;

/**
 * A video or an embed whose link the server read as the block API made it,
 * as it is drawn by what the link is, or null where its link alone decides:
 * - a picture both of whose sides are 100 or more: a video frames it across
 *   the column in its shape ("frameShape": 272 × 92 drawn 704 × 238); an
 *   embed in a box its width, the frame its height (150 × 150 a 150 box,
 *   the frame 134 × 150; one wider than the column across it, 1200 × 900
 *   704 × 900), until sized;
 * - a smaller picture, in a video or an embed: drawn as a picture in a block
 *   16px narrower than it, the picture 32px narrower in the middle (56 × 43
 *   a 40 block, the picture 24 wide), one wider than the column across it;
 * - a sound or a PDF: a video frames it in a 400 box, 384 × 288; an embed's
 *   stays as its link draws it (a 400 box, 384 × 320).
 */
export function linkReadDrawnBlock(block: GraphBlock): GraphBlock | null {
  const read = blockLinkRead(block);
  if (!read) return null;
  const content = without(block.content, "linkedType", "linkedUrl", "pixelWidth", "pixelHeight");
  if (read.type !== "image") {
    return block.type === "video" ? { ...block, type: "embed", content: { ...content, blockWidth: READ_FILE_BOX, height: READ_FILE_FRAME_HEIGHT } } : null;
  }
  if (read.width < FRAMED_PICTURE_LEAST || read.height < FRAMED_PICTURE_LEAST) {
    const picture = without(content, "blockWidth");
    const size = keptSized(picture) ? {} : read.width > UPLOAD_DRAWN_NARROWER_MOST ? { width: 100 } : { sizedWidth: read.width - 16 };
    return { ...block, type: "image", content: { ...picture, ...size } };
  }
  if (block.type === "video") {
    return { ...block, type: "embed", content: { ...without(content, "blockWidth"), frameShape: `${read.width} / ${read.height}` } };
  }
  return { ...block, content: { ...content, ...(keptSized(content) ? {} : { blockWidth: read.width }),
    ...(typeof content.height === "number" ? {} : { height: read.height }) } };
}

/**
 * The adapter such a block is drawn with: what the drawing changes on it
 * (its width, alignment or caption) changes the block's own content, the
 * block staying the kind it is. A video keeps no height, so a PDF's height
 * dragged is not kept: its pages go back to theirs; an embed drawn as one
 * keeps its frame's (keepsHeight).
 */
export function keepingBlockType(adapter: NativeEditorGraphAdapter, block: GraphBlock, keepsHeight = false): NativeEditorGraphAdapter {
  // The video block as it stands, never the kind it is drawn as (a PDF's pages' height is no video's).
  const kept = (shown: GraphBlock, graph: NativeEditorGraphAdapter["graph"]) => shown.id !== block.id ? shown
    : graph.blocks.find((candidate) => candidate.id === block.id) ?? block;
  const keeps = (content: Record<string, unknown>) => {
    const change = { ...content };
    if (!keepsHeight) delete change.height;
    return change;
  };
  return new Proxy(adapter, {
    get(target, key) {
      if (key === "updateBlock") {
        return (shown: GraphBlock, content: Record<string, unknown>) => {
          const change = keeps(content);
          if (Object.keys(change).length > 0) target.updateBlock(kept(shown, target.graph), change);
        };
      }
      if (key === "fillBlock" && target.fillBlock) {
        return (shown: GraphBlock, content: Record<string, unknown>) => target.fillBlock?.(kept(shown, target.graph), keeps(content));
      }
      return Reflect.get(target, key);
    },
  });
}

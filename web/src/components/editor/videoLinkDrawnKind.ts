import { isManagedFileBlock, type GraphBlock } from "@/contentGraph";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { blockTypeForPastedAssetUrl, linkPlaysAsVideo } from "./mediaEmbeds";

/** The kinds a video block's link may draw as instead of a video. */
export type VideoLinkDrawnKind = "image" | "audio" | "pdf";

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
 * The pages' height, in px, of the PDF such a block draws, where it keeps
 * none: a PDF block the block API made has pages this high.
 */
const DRAWN_PDF_HEIGHT = 500;

/** The block as its link's kind draws it: that kind's, a PDF's pages 500 high (DRAWN_PDF_HEIGHT). */
export function videoLinkDrawnBlock(block: GraphBlock, kind: VideoLinkDrawnKind): GraphBlock {
  return kind === "pdf" ? { ...block, type: kind, content: { height: DRAWN_PDF_HEIGHT, ...block.content } } : { ...block, type: kind };
}

/**
 * The adapter such a block is drawn with: what the drawing changes on it
 * (its width, alignment or caption) changes the video block's content, the
 * block staying a video. A video keeps no height, so a PDF's height dragged
 * is not kept: its pages go back to theirs.
 */
export function keepingBlockType(adapter: NativeEditorGraphAdapter, block: GraphBlock): NativeEditorGraphAdapter {
  // The video block as it stands, never the kind it is drawn as (a PDF's pages' height is no video's).
  const kept = (shown: GraphBlock, graph: NativeEditorGraphAdapter["graph"]) => shown.id !== block.id ? shown
    : graph.blocks.find((candidate) => candidate.id === block.id) ?? block;
  const keeps = (content: Record<string, unknown>) => {
    const change = { ...content };
    delete change.height;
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

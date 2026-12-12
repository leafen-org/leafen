import { isManagedFileBlock, type GraphBlock } from "@/contentGraph";
import { safeMediaUrl } from "./mediaBlockUrl";

/** An image block drawn on the page: its block and its box there. */
export type DrawnImage = { block: GraphBlock; frame: Element };

/**
 * The image blocks with a picture drawn on the page `opener` (an image
 * block's box, or something in it) stands in, in reading order, and where
 * the opener stands among them (-1 when it isn't one), as "전체 화면" steps
 * through a page's pictures: those in a column, a callout, a synced block
 * and each copy of it — a copy's counted again — are steps, those in a
 * closed toggle are not until it is opened (5 of 6, then 6 of 6).
 * A box the page doesn't draw — in a closed toggle, a tab not shown — has
 * no size, so drawn is read from the page as it stands.
 */
export function drawnPageImages(blocks: readonly GraphBlock[], opener: Element | null, openerId: string) {
  const own = opener?.closest("[data-block-id]") ?? null;
  const page = own?.closest("[data-native-editor-content]");
  const byId = new Map(blocks.map((block) => [block.id, block]));
  const drawn: DrawnImage[] = [];
  for (const holder of page?.querySelectorAll('[data-native-block][data-kind="image"]') ?? []) {
    const frame = holder.querySelector("[data-block-id]");
    const block = frame ? byId.get(frame.getAttribute("data-block-id") ?? "") : undefined;
    if (!frame || !block || !frame.getClientRects().length || !hasPicture(block)) continue;
    drawn.push({ block, frame });
  }
  let at = drawn.findIndex((image) => image.frame === own);
  if (at < 0) at = drawn.findIndex((image) => image.block.id === openerId);
  return { drawn, at };
}

// An uploaded picture or a link to one; an empty image block has none to show.
function hasPicture(block: GraphBlock) {
  return isManagedFileBlock(block) ? Boolean(block.content.fileId) : Boolean(safeMediaUrl(block.content.url));
}

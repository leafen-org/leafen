import { type RefObject, useEffect, useLayoutEffect, useRef, useState } from "react";
import type { GraphBlock } from "@/contentGraph";
import { type BlockBoxSize, COLUMN_INSET, FULL_SHARE, LEAST_WIDTH, type ResizedBlockKind } from "./BlockCornerHandles";
import { UPLOAD_DRAWN_NARROWER_MOST } from "./imagePlacement";

/** How much wider a kind's figure is drawn than its frame: a picture's and a PDF's 2px each side, the others none. */
export const FIGURE_INSET: Record<ResizedBlockKind, number> = { image: 4, video: 0, audio: 0, pdf: 4, embed: 0 };
/** A block stands 8px out from its frame either side. */
export const BLOCK_INSET = 16;
/** The share of its column a picture spanning it keeps (width). */
const FULL_COLUMN = 100;

/**
 * The width a framed block's side handles left it: its block's in px, the
 * frame and 8px either side ("sizedWidth", the block API's block_width). A
 * page turned full width, a narrower window or the column it stands in keep
 * it as it was dragged (a picture dragged to 368 in a 708 column stays 368
 * at full width and in a 561 column; one dragged to 272 in a 337 column
 * stays 272 in a 594 one and draws 241.5 in a 258 one; a video dragged to
 * 464 and an embed's 400 box the same).
 */
export function keptBlockWidth(content: GraphBlock["content"]): number | undefined {
  const px = content.sizedWidth;
  return typeof px === "number" && Number.isFinite(px) && px > BLOCK_INSET ? px : undefined;
}

/**
 * Whether a drag took the block to its widest past the column: it is drawn
 * as wide as the page lets its kind go, wider on a wider page, and offers no
 * alignment (the block API's block_full_width).
 */
export function keptFullWidth(content: GraphBlock["content"]) {
  return content.fullWidth === true;
}

/** Whether side handles sized the block: in px, full width, or as a share of its column as kept before (width). */
export function keptSized(content: GraphBlock["content"]) {
  return keptFullWidth(content) || keptBlockWidth(content) !== undefined
    || typeof content.width === "number" && Number.isFinite(content.width);
}

/** The size keys a picture put in another's place takes beside the ones its block has. */
type ReplacedPictureSize = { withinOwnSize?: boolean; width?: number; sizedWidth?: number };

/**
 * How wide a picture put in another's place stands, by how the one before
 * came. One uploaded in the page leaves its width to whatever comes after it,
 * sized or not, which fills it however small, as high as its own shape makes
 * it (after a 1200×800 upload across its column, a 206×78 one stands 704×267;
 * after one dragged to 464, 464×176, a 400×600 one 464×696, a 272×92 link
 * 464×157). Never sized, that width is the one it was drawn at: the column's,
 * or its own less 32px (uploadSpansColumn). Any other — a link, an upload the
 * block API made, an import — leaves the width side handles gave it as a
 * place the new one stands in no wider than it is itself, at its start, its
 * caption the place's (207 wide in a 464 place; one 900 wide fills it).
 * A link in the width an upload left says so (withinOwnSize kept false), the
 * width still filled by what comes after it; an `uploaded` one needs no word.
 */
export function replacedPictureSize({ type, content }: GraphBlock, uploaded: boolean): ReplacedPictureSize {
  if (type !== "image") return {};
  const sized = keptSized(content);
  const leavesWidth = content.withinOwnSize === false
    || Boolean(content.fileId) && content.naturalSize !== true && content.withinOwnSize !== true;
  if (!leavesWidth) return sized ? { withinOwnSize: true } : {};
  const drawn = sized ? {} : unsizedUploadWidth(content.pixelWidth);
  return !drawn ? {} : { ...drawn, withinOwnSize: uploaded ? undefined : false };
}

/** The width a picture uploaded in the page and never sized is drawn at, as a drag would keep it; none where its own isn't known. */
function unsizedUploadWidth(own: unknown): ReplacedPictureSize | null {
  if (typeof own !== "number" || own - BLOCK_INSET <= BLOCK_INSET) return null;
  return own > UPLOAD_DRAWN_NARROWER_MOST ? { width: FULL_COLUMN } : { sizedWidth: own - BLOCK_INSET };
}

/** How tall a cropped picture's block is taken to be to work out its width. */
const CROPPED_HEIGHT = 320;

/**
 * The size a picture's own crop leaves its block, whatever it was before: as
 * wide as what is left of it is at 320px tall, across its `column` at most
 * (pictures shown 704 wide cropped to 904×599, 597×800, 1499×1500, 276×276 and
 * 1200×398 draw 467, 223, 303.8, 304 and 704; one dragged to 656 and cropped
 * to 2000×431 goes out to 704). One at its own size and never sized — made by
 * the block API or an import (naturalSize) — keeps the way it came.
 */
export function croppedPictureSize(content: GraphBlock["content"], picture: { width: number; height: number }, column: number):
  Partial<GraphBlock["content"]> {
  if (content.naturalSize === true && !keptSized(content)) return {};
  const block = Math.max(LEAST_WIDTH.image, Math.round((CROPPED_HEIGHT * picture.width / picture.height) * 100) / 100);
  const across = column > 0 && block >= column + COLUMN_INSET;
  return { fullWidth: undefined, withinOwnSize: undefined, naturalSize: undefined,
    ...(across ? { sizedWidth: undefined, width: 100 } : { sizedWidth: block, width: undefined }) };
}

/**
 * The share of its column a framed block's figure is drawn at: a kept px
 * width at the column it stands in now — measured before it paints, again as
 * the column changes, and once more whenever the figure comes into another
 * place (a video's waiting place has none) — or a share kept before as it
 * is, `most` at most; full width is `most`, which the page's room caps
 * (frameShareStyle).
 */
export function useKeptFrameShare(figureRef: RefObject<HTMLElement | null>, content: GraphBlock["content"], kind: ResizedBlockKind,
  most = FULL_SHARE): number | undefined {
  const full = keptFullWidth(content);
  const px = full ? undefined : keptBlockWidth(content);
  const [column, setColumn] = useState(0);
  const watched = useRef<{ parent: Element | null; observer?: ResizeObserver }>({ parent: null });
  // Checked after every render, but measured only when the figure's place changes: no layout read otherwise.
  useLayoutEffect(() => {
    const parent = px === undefined ? null : figureRef.current?.parentElement ?? null;
    if (parent === watched.current.parent) return;
    watched.current.observer?.disconnect();
    watched.current = { parent };
    // The box its share is of, as a drag reads it (frameDragShare): one drawing no box of its own passes it up.
    let holder: Element | null = parent;
    while (holder && holder.getBoundingClientRect().width === 0) holder = holder.parentElement;
    if (!holder) return;
    const box = holder;
    const observer = new ResizeObserver(() => setColumn(box.getBoundingClientRect().width));
    observer.observe(box);
    watched.current.observer = observer;
    setColumn(box.getBoundingClientRect().width);
  });
  useEffect(() => () => watched.current.observer?.disconnect(), []);
  if (full) return most;
  if (px !== undefined) {
    if (!column) return undefined;
    return Math.max(1, Math.min(most, Math.round(((px - BLOCK_INSET + FIGURE_INSET[kind]) / column) * 1e8) / 1e6));
  }
  const share = content.width;
  return typeof share === "number" && Number.isFinite(share) ? Math.max(1, Math.min(most, share)) : undefined;
}

/**
 * What a drag's end keeps on its block: its block's px; full width where it
 * stepped to the widest past the column; or no width at all where it stepped
 * to the column's own block — a picture back at its size as it came, a box
 * back to its own (a picture dragged to 368 then out to the column draws its
 * own 600 at the column's start again, in a full width page too) — the box
 * an embed's block API or
 * link gave it with it (blockWidth). In the width another picture left, a
 * drag sizes the place alone, the picture in it no wider than it is itself
 * still (replacedPictureSize). Null when nothing changes — one spanning its
 * column as an upload left it (width 100) dragged no narrower too — and for a
 * drag of the height alone.
 */
export function keptWidthPatch(size: BlockBoxSize | null, content: GraphBlock["content"]): Record<string, undefined | number | boolean> | null {
  if (!size?.block) return null;
  if (size.full) {
    return keptFullWidth(content) ? null : { fullWidth: true, sizedWidth: undefined, width: undefined, blockWidth: undefined };
  }
  if (size.whole) {
    if (content.width === FULL_COLUMN && content.sizedWidth === undefined && !keptFullWidth(content)) return null;
    return keptSized(content) || content.blockWidth !== undefined
      ? { fullWidth: undefined, sizedWidth: undefined, width: undefined, blockWidth: undefined, withinOwnSize: undefined } : null;
  }
  return size.block !== keptBlockWidth(content) || content.width !== undefined || keptFullWidth(content)
    ? { sizedWidth: size.block, width: undefined, fullWidth: undefined } : null;
}

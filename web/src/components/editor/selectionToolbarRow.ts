import { placeAround, type PopoverRequest, type PopoverSize, type PopoverViewport } from "@/lib/popoverPlacement";
import { inlineStartX } from "@/lib/readingDirection";

// A comment box's row of marks: its start 48px before the chosen words' start
// and its foot 13px over their top (the 36px row's top 49 over them), in a
// new page comment's box, a reply's, an edit's and a row page's alike.
const ROW_LEAD = 48, ROW_GAP = 13;

/** Where a comment box's row of marks stands over the chosen words' box. */
export function placeCommentRow(rect: DOMRect, size: PopoverSize, viewport: PopoverViewport): PopoverRequest {
  const x = inlineStartX(rect, -ROW_LEAD);
  // It comes on as the selected text's panel does (popoverAppear.ts).
  return placeAround({ top: rect.top, bottom: rect.bottom, left: x, right: x }, size, viewport, { gap: ROW_GAP, prefer: "above", appear: "panel" });
}

import { readsRightToLeft } from "@/lib/readingDirection";

/**
 * How far a framed block wider than its own block stands out of it on each
 * side of the screen, from the place its frame gave it (PictureHandlePlace);
 * 0 for one inside it. The pointer beside it reaches it that much further
 * out, so its handle stands before the widened block (drawnHandles,
 * useBlockHoverReach).
 */
export function framedPast(group: HTMLElement) {
  const past = (name: string) => Math.max(0, -(Number.parseFloat(group.style.getPropertyValue(name)) || 0));
  const start = past("--picture-start"), end = past("--picture-end");
  if (!start && !end) return { left: 0, right: 0 };
  return readsRightToLeft(group) ? { left: end, right: start } : { left: start, right: end };
}

import { nextCover } from "@/lib/covers";
import { holdHoverUntilPointerMoves } from "@/lib/pointerHover";
import type { PagePresentationChange } from "./pagePresentation";

/**
 * "커버 추가": the next cover, at its middle. Its button goes, and the focus
 * with it; the cover comes in under the still pointer, its tools waiting for
 * the pointer to move (holdHoverUntilPointerMoves).
 */
export function addNextCover(current: string | undefined, change: (next: PagePresentationChange) => void) {
  change({ cover: nextCover(current), coverPosition: 50 });
  holdHoverUntilPointerMoves("came");
}

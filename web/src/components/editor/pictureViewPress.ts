import { pressedByFinger } from "@/lib/lastPress";
import { phoneScreen } from "@/lib/screenKind";

/** The mark on a picture a press may show full screen: one drawn that links nowhere (ImageBlock). */
export const PICTURE_VIEW_MARK = "data-picture-view";

/** Whether this press was a finger's tap on a phone. */
function phoneTap() {
  return pressedByFinger() && phoneScreen();
}

/**
 * Whether a press on a picture shows it full screen (BlockImagePreview)
 * rather than choosing its block: where the page can't be edited (a locked
 * page), and a finger's tap on a phone where it can (a large picture and two
 * in columns: the view comes up at once, and closed by its × leaves the page
 * with no block chosen and no keyboard). A tablet's tap chooses the block.
 */
export function pressShowsPicture(readOnly: boolean) {
  return readOnly || phoneTap();
}

/** Whether this press, a phone's tap on a picture that shows full screen, chooses no block. */
export function tapShowsPicture(target: EventTarget | null) {
  return phoneTap() && target instanceof Element && Boolean(target.closest(`[${PICTURE_VIEW_MARK}]`));
}

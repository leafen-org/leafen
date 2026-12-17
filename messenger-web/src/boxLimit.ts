// How long a message the box sends, as Slack's: 12,000 characters of the
// text it sends (an emoji counted by its :name:). Past that the box says how
// far over it is, in red at its corner, and does not send — by Enter or its
// button — until it is cut back. (What an app sends through the API may be
// longer, as Slack's.)
import { fromEditor, toText } from "./richtext";

export const BOX_LIMIT = 12000;

// An emoji's name can be long: a box this much under the limit by its
// letters can't be over it, and isn't measured word by word.
const LONGEST_EMOJI = 64;

/** How many characters the box holds over the limit: 0 when it isn't. */
export function overLimit(box: HTMLElement | null, picked: Record<string, string>): number {
  if (!box) return 0;
  // A name called on goes as its ID, longer than the name shown.
  const words = box.textContent ?? "";
  const rough = words.length + box.querySelectorAll("[data-emoji], img").length * LONGEST_EMOJI + (words.match(/@/g)?.length ?? 0) * 32;
  if (rough <= BOX_LIMIT) return 0;
  return Math.max(0, toText(fromEditor(box, picked)).length - BOX_LIMIT);
}

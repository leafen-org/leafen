import { i18next } from "@/i18n";
import { countText } from "@/lib/i18n";
import { guideSectionUrl } from "@/lib/guideSections";
import type { ToastAction } from "@/lib/toastStackView";

/**
 * The most lines with words in them that one paste or drop puts into a page.
 * A larger one is refused whole, before anything of it is read into the page,
 * with why and what to do instead: paste it in parts, or import it as a file,
 * which the server takes in pieces. Past this size the page grows heavy to
 * edit on a modest device (a letter or a block chosen takes a third of a
 * second and more, the page draws for half a minute and more), and the pasted
 * words reach this device's store only a second or more after the paste: a
 * tab or app ended in that time kept the lines without their words, and the
 * desktop app's store was held some 13 s by a paste of 30,000 lines.
 */
export const PASTE_LINES = 10_000;

/** A paste or drop of more lines than one takes (PASTE_LINES). */
export class PasteTooLarge extends RangeError {
  constructor() {
    super("The paste holds more lines than one paste takes.");
    this.name = "PasteTooLarge";
  }
}

/** Whether text holds more lines with words in them than `most`, counted as it is read. */
export function pasteLinesOver(text: string, most = PASTE_LINES): boolean {
  let lines = 0;
  for (const _ of text.matchAll(/^[^\S\n]*\S/gmu)) if (++lines > most) return true;
  return false;
}

/** Refuses a paste or a drop whose text holds more lines than one paste takes (PasteTooLarge). */
export function admitPasteLines(data: DataTransfer) {
  if (pasteLinesOver(data.getData("text/plain"))) throw new PasteTooLarge();
}

/** How a refused copy is told: blocks more, or nested deeper, than one copy takes, nothing of them copied. */
export const copyRefusal = () => String(i18next.t("editor:copyRefused"));

/**
 * How a refused paste is told: why nothing was pasted and what to try
 * instead; for one too large, with the guide's limits a press away.
 */
export function pasteRefusal(error: RangeError): { message: string; action?: ToastAction } {
  if (!(error instanceof PasteTooLarge)) return { message: String(i18next.t("editor:pasteRefused")) };
  return {
    message: String(i18next.t("editor:pasteTooLarge", { lines: countText(PASTE_LINES) })),
    action: {
      label: String(i18next.t("editor:pasteLimits")),
      onClick: () => { window.open(guideSectionUrl("limits"), "_blank", "noopener,noreferrer"); },
    },
  };
}

// A letter pressed on an iPhone's or iPad's keyboard with more than one line
// chosen. Its Korean keyboard writes a syllable as it grows — each letter
// takes the one before it back and puts the two in as one — and only after a
// letter the browser put in itself. The text engine puts one pressed over
// lines in on its own, and refuses the browser's: "한" came out "ㅎㅏㄴ". So
// the lines go out first there, and the browser then puts the letter in at
// the caret they leave.
import { appleTouchDevice } from "./appleTouch";
import { imeComposing } from "./fieldKeyBoundary";

/** What this asks of a text engine's view, whichever of the web apps' engines it is of. */
type LinesView<Change> = {
  editable: boolean;
  state: { selection: { from: number; to: number }; tr: Change };
  dispatch: (change: Change) => void;
};

/** Whether a key pressed puts in a letter of its own: no Return, and none of a shortcut's. */
const putsLetterIn = (event: KeyboardEvent) => event.charCode >= 32 && !event.ctrlKey && !event.metaKey && !imeComposing(event) && !event.defaultPrevented;

/**
 * Takes the lines chosen in `view` out as a letter pressed over them is about to go in (`event`, its keypress), and
 * answers whether it did: the letter is the browser's then.
 */
export function linesGoBeforeLetter<Change extends { delete: (from: number, to: number) => Change }>(view: LinesView<Change>, event: KeyboardEvent): boolean {
  if (!appleTouchDevice() || !view.editable || !putsLetterIn(event)) return false;
  const { selection: { from, to }, tr } = view.state;
  view.dispatch(tr.delete(from, to));
  return true;
}

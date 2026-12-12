import { touchScreen } from "./screenKind";

/**
 * Whether a row made from a template opens with the caret in its title: not
 * on a touch screen, a phone's or a tablet's, where its page opens to be
 * read, the template having named it and given its values — a caret there
 * would raise the keyboard and the editing tools over its properties unasked.
 */
export function templateRowTakesTitleFocus() {
  return !touchScreen();
}

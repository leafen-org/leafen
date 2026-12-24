// A line someone is asked, as this frame draws it: each name in it apart from
// the words, so none is read as part of what the server says.
import { seen, type AskedSaid } from "@leafen/shared-web/askedWords";
import { element, ownWords } from "./parts";

/** A line in an element of its own; `written` is the language of the server's sentence, which one this screen can't say reads as. */
export function askedLine<K extends "li" | "p" | "strong">(tag: K, line: AskedSaid, written: string): HTMLElementTagNameMap[K] {
  const made = element(tag);
  // Each its own part, or a row of a flex list would set the words of one line apart.
  const whole = element("span");
  whole.append(...line.pieces.map((piece) => (typeof piece === "string" ? piece : element("bdi", piece.name))));
  made.append(whole);
  if (!line.known) {
    made.lang = written;
    ownWords(made);
  }
  return made;
}

/** The heading of what an app asks, the app's name in it apart from the words as well. */
export function askedTitle(title: string, app: string): HTMLHeadingElement {
  const made = element("h2");
  made.append(...title.split("{app}").flatMap((words, at) => (at ? [element("bdi", seen(app)), words] : [words])));
  return made;
}

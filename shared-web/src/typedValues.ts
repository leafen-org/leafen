// Where a field takes several values typed as one text — addresses to invite,
// domains, keywords, days — this says where one ends and the next begins, the
// same in every field of every service. The words over such a field ask for a
// comma, so the comma of whichever keyboard was typed on ends a value:
// "," and the full-width "，" and "、" of Chinese and Japanese keyboards, "،"
// of Arabic, Persian and Urdu ones, "፣" of Amharic, "၊" of Burmese. A line's
// end does too, for a list pasted from a column. A field whose values hold no
// space, or no semicolon, ends them there as well and says so (`also`). The
// server reads the same text by the same rule (internal/typedvalues).
//
// Not for a field whose value may hold a comma of its own (a name, an option,
// CSV, a formula), nor for a list a program wrote, which has one mark.

const COMMAS = ",，、､،፣၊";
const SEMICOLONS = ";；؛";

export type AlsoEnds = "spaces" | "semicolons";

const marks = (also: readonly AlsoEnds[]): string =>
  `${COMMAS}\\r\\n${also.includes("semicolons") ? SEMICOLONS : ""}${also.includes("spaces") ? "\\s" : ""}`;

const made = new Map<string, RegExp>();
function between(also: readonly AlsoEnds[]): RegExp {
  const inside = marks(also);
  let rule = made.get(inside);
  if (!rule) made.set(inside, rule = new RegExp(`[${inside}]+`, "u"));
  return rule;
}

/** The values a text names, each trimmed, none of them empty. */
export function typedValues(text: string, ...also: AlsoEnds[]): string[] {
  return text.split(between(also)).map((value) => value.trim()).filter(Boolean);
}

/** A text still being typed: the values a mark has ended, and what comes after the last one. */
export function valuesSoFar(text: string, ...also: AlsoEnds[]): { ended: string[]; typing: string } {
  const parts = text.split(between(also));
  const typing = (parts.pop() ?? "").trimStart();
  return { ended: parts.map((value) => value.trim()).filter(Boolean), typing };
}

/** Whether what is typed ends a value: the character of a key, or a field's text by a mark anywhere in it. */
export function endsValue(typed: string, ...also: AlsoEnds[]): boolean {
  return between(also).test(typed);
}

/**
 * Finds each value where it stands in the text (the first group) with the
 * marks after it (the second), for a field that keeps what it couldn't take
 * or points at it.
 */
export function placedValues(...also: AlsoEnds[]): RegExp {
  const inside = marks(also);
  return new RegExp(`([^${inside}]+)([${inside}]*)`, "gu");
}

/** A text with each keyboard's comma as ",", for a reader outside Leafen that knows that one alone. */
export function plainCommas(text: string): string {
  return text.replace(new RegExp(`[${COMMAS}]`, "gu"), ",");
}

type Typing = { currentTarget: { value: string }; nativeEvent: Event };

/**
 * The handlers of a field that takes the values out of its text as they end,
 * as chips do. While an input method composes, what stands in the field is
 * still its own — a Japanese "、" comes inside the words being composed, and
 * writing the field then would type them twice — so the field only shows it
 * (`show`), and its values are taken (`take`) once the composition ends.
 */
export function takesValues(take: (text: string) => void, show: (text: string) => void) {
  return {
    onChange: (event: Typing) => ((event.nativeEvent as InputEvent).isComposing ? show : take)(event.currentTarget.value),
    onCompositionEnd: (event: Typing) => take(event.currentTarget.value),
  };
}

/**
 * A column pasted into a field of one line, whose lines a browser would run
 * together: they go in with commas between, as if typed so, and undo takes
 * them back.
 */
export function pasteAsValues(event: { clipboardData: DataTransfer; preventDefault: () => void }): void {
  const lines = event.clipboardData.getData("text").split(/[\r\n]+/u).map((line) => line.trim()).filter(Boolean);
  if (lines.length < 2) return;
  event.preventDefault();
  document.execCommand("insertText", false, lines.join(", "));
}

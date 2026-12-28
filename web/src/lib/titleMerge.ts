import { composedWords, mergeUnits, textChanges, wordBegins } from "../../../shared-web/src/writtenTogether";
import type { TextSpan } from "@/lib/types";

export { textChanges, wordBegins };

// A title is one line that several people, or one person in several windows,
// may be typing at once. What each typed since the title they started from is
// kept, as the body's shared text keeps it ("X " typed at the start in one
// window and "aa"/"bb" typed at once in two places of the other both stay):
// what either side removed goes, what either side typed stays, and words both
// wrote anew stay whole, one's after the other's (mergeUnits).
//
// A title or a database's name is written as it is typed, the spaces at its
// ends too, and one of spaces alone is a title (" W886끝 뒤 ", "앱DB 끝 "
// and "   " read back as typed) — only an empty one is untitled (pageTitle.ts).

/**
 * A title with its spans — mentions, equations, links, marks — where it has
 * any (page_title_spans.go): spans that don't spell the title aren't its.
 */
export type TitleValue = { title: string; spans?: readonly TextSpan[] };

// A title is merged unit by unit: each character with its formatting, and a
// mention or an equation whole, so a mention typed in one window and words
// typed in another both stay, and a mention is never cut in two.
const ATOM = "\u0001", FORMATTED = "\u0000";

function isAtom(span: TextSpan) {
  return Boolean(span.mention || span.equation || span.template);
}

// A span's formatting and mention as one string, its keys in order, without
// what a reader's screen adds (unavailable) or what says nothing.
function attributes(span: TextSpan) {
  const kept = Object.entries(span)
    .filter(([key, value]) => key !== "text" && key !== "unavailable" && value !== undefined && value !== false && value !== "")
    .sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0));
  return kept.length ? JSON.stringify(Object.fromEntries(kept)) : "";
}

/** A title's units, in order. */
export function titleUnits({ title, spans }: TitleValue): string[] {
  if (!spans?.length || spans.map((span) => span.text).join("") !== title) return Array.from(title);
  const units: string[] = [];
  for (const span of spans) {
    const formatting = attributes(span);
    if (isAtom(span)) units.push(ATOM + span.text + FORMATTED + formatting);
    else for (const character of span.text) units.push(formatting ? character + FORMATTED + formatting : character);
  }
  return units;
}

/** How many characters a unit's words hold; a mention or equation is one place in the field. */
export function titleUnitText(unit: string): { text: string; atom: boolean } {
  const atom = unit.startsWith(ATOM), split = unit.indexOf(FORMATTED);
  return { text: unit.slice(atom ? 1 : 0, split < 0 ? undefined : split), atom };
}

// Whose words a unit's are is told without their formatting, so words one makes bold and another writes in stay once; a mention or an equation is told whole.
const unitSays = (unit: string) => (titleUnitText(unit).atom ? unit : titleUnitText(unit).text);

/** The title units spell, with spans when any of them holds more than words. */
export function titleFromUnits(units: readonly string[]): TitleValue {
  const spans: TextSpan[] = [];
  let formatted = false;
  for (const unit of units) {
    const { text, atom } = titleUnitText(unit), split = unit.indexOf(FORMATTED);
    const formatting = split < 0 ? "" : unit.slice(split + 1);
    const previous = spans.at(-1);
    if (!atom && previous && !isAtom(previous) && attributes(previous) === formatting) {
      previous.text += text;
      continue;
    }
    formatted ||= Boolean(formatting);
    spans.push({ ...(formatting ? JSON.parse(formatting) as Partial<TextSpan> : {}), text });
  }
  const title = spans.map((span) => span.text).join("");
  return formatted ? { title, spans } : { title };
}

/**
 * Whether two titles — or a name's, a cell's words — hold the same words with
 * the same formatting and mentions, however their spans are shaped: a flag
 * spelled out as false, keys in another order or runs split elsewhere say
 * the same (2026-11-16: a row page's title holding a mention, handed to its
 * field with every flag false, read back without them and written again as
 * it was left, its edited time moving though nothing changed).
 */
export function sameTitle(a: TitleValue, b: TitleValue) {
  if (a.title !== b.title) return false;
  if (a.spans === b.spans || JSON.stringify(a.spans ?? null) === JSON.stringify(b.spans ?? null)) return true;
  const left = titleUnits(a), right = titleUnits(b);
  return left.length === right.length && left.every((unit, index) => unit === right[index]);
}

/** A title with each letter written as one, as the server keeps it (composedWords); the same one where it is. */
function composedTitle(value: TitleValue): TitleValue {
  const title = composedWords(value.title);
  return title === value.title ? value : { title, ...(value.spans ? { spans: value.spans.map((span) => ({ ...span, text: composedWords(span.text) })) } : {}) };
}

/**
 * A title with its spans merged as mergeTitleEdits merges words: the
 * mentions and formatting either side made stay with them. `unsent`: what
 * `mine` typed on `base` went nowhere yet, so none of it is in `theirs`.
 */
export function mergeTitleValues(base: TitleValue, mine: TitleValue, theirs: TitleValue, unsent = false): TitleValue {
  if (sameTitle(mine, theirs) || sameTitle(theirs, base)) return mine;
  if (sameTitle(mine, base)) return theirs;
  const kept = [base, mine, theirs].map(composedTitle);
  if (kept.some((value, at) => value !== [base, mine, theirs][at])) return mergeTitleValues(kept[0], kept[1], kept[2], unsent);
  return titleFromUnits(mergeUnits(titleUnits(base), titleUnits(mine), titleUnits(theirs), unsent, unitSays));
}

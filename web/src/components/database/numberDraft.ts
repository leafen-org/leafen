/**
 * A number's text while its editor takes keys, for one who writes points
 * between the thousands. The editor opens 1234 as "1.234"; a digit put in it
 * makes "1.2345", whose point still parts thousands, while the same text
 * typed into an empty cell, or in place of what was there, has a decimal
 * point (numberFormat.ts readTypedNumber). So the draft keeps whether a
 * point its opening text had is still in it.
 */
import type { ChangeEvent } from "react";
import { writtenNumberMarks } from "./numberFormat";

export type NumberDraft = { opened: string; text: string; grouped: boolean };

const GROUP_POINT = /\.(?=\d)/gu;

/** The draft of an editor opening with this text ("" for one typed over its value). */
export function openNumberDraft(text: string): NumberDraft {
  const { decimalComma, pointGroups } = writtenNumberMarks();
  return { opened: text, text, grouped: decimalComma && pointGroups && text.search(GROUP_POINT) >= 0 };
}

/** The draft with the text a key, a paste or an undo left; `put` is what a paste put in, all of the text where it took the place of it all. */
export function changeNumberDraft(draft: NumberDraft, text: string, put?: string | null): NumberDraft {
  if (text === draft.text) return draft;
  if (text === draft.opened) return openNumberDraft(text);
  return { ...draft, text, grouped: draft.grouped && put !== text && keepsGroupPoint(draft.text, text) };
}

/** What a change of the field put in it, as its event says; none where it doesn't. */
export const putInField = (event: ChangeEvent<HTMLInputElement>) => (event.nativeEvent as Partial<InputEvent>).data ?? null;

// Whether a point before digits stands in what the change left alone, the text's start or its end.
function keepsGroupPoint(before: string, after: string) {
  const shortest = Math.min(before.length, after.length);
  let start = 0, end = 0;
  while (start < shortest && before[start] === after[start]) start += 1;
  while (end < shortest - start && before[before.length - 1 - end] === after[after.length - 1 - end]) end += 1;
  return [...before.matchAll(GROUP_POINT)].some(({ index }) => index < start || index >= before.length - end);
}

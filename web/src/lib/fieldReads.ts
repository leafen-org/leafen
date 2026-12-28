import { imeComposing } from "@/lib/fieldKeyBoundary";
import { textChanges, wordBegins } from "@/lib/titleMerge";

/** Whether a key writes a letter, an input method's first key too; a space, or a key that writes nothing, doesn't. */
export const writesLetter = (event: KeyboardEvent) => !event.ctrlKey && !event.metaKey && !event.altKey
  && (event.key.length === 1 && !imeComposing(event) ? /\S/u.test(event.key) : event.key === "Unidentified" || imeComposing(event));

// Where a field's own words end, another's having come between them and its caret (components/editor/fieldOwnWords.ts).
const ownEnds = new WeakMap<HTMLInputElement | HTMLTextAreaElement, number>();

/** Puts words come from elsewhere in a field being typed in, its caret and choice keeping their place among the words around them. */
export function fieldReads(field: HTMLInputElement | HTMLTextAreaElement, words: string) {
  const changes = textChanges(field.value.split(""), words.split(""));
  const moved = (at: number) => changes.reduce((place, { from, to, insert }) => from > at ? place
    : place + insert.length - Math.max(0, Math.min(to, at) - from), at);
  const at = ownEnds.get(field) ?? field.selectionStart ?? 0, start = moved(field.selectionStart ?? 0), end = moved(field.selectionEnd ?? 0);
  const own = start === end ? at + changes.reduce((sum, { from, to, insert }) => from < at ? sum + insert.length - (Math.min(to, at) - from) : sum, 0) : start;
  field.value = words;
  field.setSelectionRange(start, end);
  if (own >= start) return;
  if (!ownEnds.has(field)) {
    const done = new AbortController(), { signal } = done;
    const over = () => { ownEnds.delete(field); done.abort(); };
    field.addEventListener("keydown", (event: Event) => {
      const place = ownEnds.get(field);
      if (place !== undefined && field.selectionStart === field.selectionEnd && writesLetter(event as KeyboardEvent)
        && !wordBegins(field.value[place - 1], field.value[place])) field.setSelectionRange(place, place);
      over();
    }, { signal });
    for (const type of ["pointerdown", "blur", "input"]) field.addEventListener(type, over, { signal });
  }
  ownEnds.set(field, own);
}

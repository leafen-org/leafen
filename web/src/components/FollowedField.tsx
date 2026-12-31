import { useEffect, useImperativeHandle, useLayoutEffect, useRef, useState, type ComponentPropsWithoutRef, type CompositionEvent, type FocusEvent,
  type FormEvent, type Ref } from "react";
import { fieldReads } from "@/lib/fieldReads";
import { imeComposing } from "@/lib/fieldKeyBoundary";
import { spacesAsTyped } from "@/lib/settingsTogether";
import { wordsTogether } from "../../../shared-web/src/writtenTogether";

type Field = HTMLInputElement | HTMLTextAreaElement;
type Follows<Kind extends "input" | "textarea", Element> = Omit<ComponentPropsWithoutRef<Kind>, "value" | "defaultValue" | "onChange"> & {
  /** What it says: as typed here, or as another has it by now. */
  words: string;
  /** What is typed, with what another wrote meanwhile that the field couldn't show yet. */
  onWords(words: string): void;
  ref?: Ref<Element>;
};

// How long after its last letter a field takes in what another wrote: coming between two letters of a word, their words
// would part it, and an input method's next syllable begins as its last one ends.
const RESTS_MS = 400;

/**
 * A field whose words another may write in too, a form's or a button's: what
 * they write comes into it open as its typing rests, the caret keeping its
 * place among the words around it (lib/fieldReads.ts); till then what is typed
 * goes with theirs. A field drawn with its value set on it put the caret at
 * its end, and one kept without its last space (a step's words) took it back
 * from under the caret.
 */
function useFollows<Element extends Field>(words: string, onWords: (words: string) => void, { oneLine, ref, onBlur, onCompositionEnd }: {
  oneLine?: boolean; ref?: Ref<Element>; onBlur?(event: FocusEvent<Element>): void; onCompositionEnd?(event: CompositionEvent<Element>): void;
}) {
  const field = useRef<Element>(null);
  useImperativeHandle(ref, () => field.current!, []);
  // What it drew first; what it says after goes in as it comes.
  const [first] = useState(words), [, rested] = useState(0);
  // What the letters typed since are typed on, as the field shows them.
  const typedOn = useRef(words), composes = useRef(false), rests = useRef(0);
  useEffect(() => () => window.clearTimeout(rests.current), []);
  const over = () => {
    window.clearTimeout(rests.current);
    rests.current = 0;
    rested((count) => count + 1);
  };
  useLayoutEffect(() => {
    const element = field.current;
    if (!element || composes.current || rests.current) return;
    const said = document.activeElement === element ? spacesAsTyped(typedOn.current, words) : words;
    if (element.value !== said) fieldReads(element, said);
    typedOn.current = said;
  });
  return {
    ref: field,
    defaultValue: first,
    onChange(event: FormEvent<Element>) {
      const element = event.currentTarget;
      if (oneLine && /[\r\n]/u.test(element.value)) fieldReads(element, element.value.replace(/[\r\n]+/gu, " "));
      const typed = element.value;
      composes.current = imeComposing(event.nativeEvent as InputEvent);
      window.clearTimeout(rests.current);
      rests.current = window.setTimeout(over, RESTS_MS);
      const said = wordsTogether(typedOn.current, typed, spacesAsTyped(typedOn.current, words));
      typedOn.current = typed;
      onWords(said);
    },
    onCompositionEnd(event: CompositionEvent<Element>) {
      onCompositionEnd?.(event);
      composes.current = false;
      if (!rests.current) rests.current = window.setTimeout(over, RESTS_MS);
    },
    onBlur(event: FocusEvent<Element>) {
      onBlur?.(event);
      composes.current = false;
      over();
    },
  };
}

export function FollowedInput({ words, onWords, ...input }: Follows<"input", HTMLInputElement>) {
  return <input {...input} {...useFollows(words, onWords, input)} />;
}

export function FollowedTextarea({ words, onWords, oneLine, ...input }: Follows<"textarea", HTMLTextAreaElement> & {
  /** One line of words over however many the field shows: a line break pasted in is a space. */
  oneLine?: boolean;
}) {
  return <textarea {...input} {...useFollows(words, onWords, { ...input, oneLine })} />;
}

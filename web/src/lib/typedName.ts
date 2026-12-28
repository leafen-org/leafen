import { useEffect, useRef, useState, type RefObject } from "react";
import { graphOperationSubject, type ContentGraph, type GraphOperation } from "@/contentGraph";
import { leftSaying, wordsTogether } from "../../../shared-web/src/writtenTogether";
import { imeComposing } from "./fieldKeyBoundary";
import { fieldReads } from "./fieldReads";
import { typedField } from "./typedDraftSender";
import { holdUntilPageGoes } from "./typedWrites";
import { typedGraphChangeOf, typedNameRecord } from "./typedGraphChanges";

/**
 * A name typed in a field that saves it as it is left (blur) or on Enter —
 * a property's name and its description, an option's, a view's — saved too
 * when it goes another way: its window closed by a press outside, Escape,
 * its × or a phone sheet swiped down, or the field turned to another thing
 * (`key`, a view chosen while its settings stay open). A window closed so
 * takes the field away before its blur reaches the page, and the words were
 * lost (a view's name typed in its settings should stay after a press
 * outside, Escape and ×, the tab renamed only then, and after a phone's
 * sheet is swiped down).
 *
 * Each key keeps on this device the change its saving would make
 * (`change`, as the open page's writes send it: typedGraphChanges.ts), so a
 * reload, a tab closed, a browser killed or a phone's app ended with the
 * field open loses nothing: it goes when Leafen opens here again
 * (typedDraftSender.ts recoverTypedDrafts). Its saving goes under the same
 * ID (typedGraphChange), so the server takes it once; set aside, what it
 * kept goes. `part` tells two fields naming one thing apart (a property's
 * name and description). The page going closes the field and saves it
 * then (typedWrites.ts holdUntilPageGoes), as the outbox still takes it.
 *
 * `save` is called with what was typed and not yet saved, from the field's
 * last drawing before it went (so for the thing it showed then).
 *
 * `now` is what the thing is called now and `field` the field: a name or a
 * description another gives it meanwhile comes into the open field, among
 * what is typed there, and what is saved holds both (writtenTogether.ts).
 */
export function useTypedName(key: string, part: string, save: (value: string) => void,
  change?: (value: string, graph: ContentGraph) => GraphOperation[] | null, { now, field: input }: { now?: string; field?: RefObject<HTMLInputElement | HTMLTextAreaElement | null> } = {}) {
  const typed = useRef<string | null>(null);
  // What the field's words are typed on: as it opened, or as last given it by another.
  const on = useRef({ key, words: now }), composes = useRef(false);
  const latest = useRef({ save, change, now });
  // Set after each drawing: when the field turns to another thing, the
  // leaving below runs first and still reads the one it showed.
  useEffect(() => { latest.current = { save, change, now }; });
  useEffect(() => {
    const { words, key: its } = on.current, element = input?.current;
    if (its !== key || now === undefined || words === undefined || !element) {
      if (its !== key || typed.current === null) on.current = { key, words: now };
      return;
    }
    if (now === words) return;
    // A syllable being put together is left to end: what it is saved over is told apart as it is saved.
    if (composes.current) return;
    const both = wordsTogether(words, element.value, now);
    on.current = { key, words: now };
    if (both !== element.value) fieldReads(element, both);
    if (typed.current !== null) typed.current = both;
  }, [key, now, input]);
  const [field] = useState(typedField);
  // The page going closes the field: what was typed is saved then, as the outbox still takes it.
  const going = useRef<(() => void) | null>(null);
  const saveTyped = () => {
    going.current?.();
    going.current = null;
    const { words } = on.current, { now: called } = latest.current;
    // Left as it was opened, it says nothing of what another called the thing since.
    const value = typed.current === null || words === undefined || called === undefined ? typed.current : leftSaying(words, typed.current, called);
    typed.current = null;
    if (value !== null) field.send(() => latest.current.save(value));
    else field.sent();
  };
  useEffect(() => saveTyped, [key, field]); // eslint-disable-line react-hooks/exhaustive-deps
  return {
    /** The field's words as typed: kept on this device as the change saving them makes, saved as it goes unless saved before. */
    typed(value: string, event?: { nativeEvent: Event }) {
      typed.current = value;
      composes.current = imeComposing(event?.nativeEvent as InputEvent | undefined);
      going.current ??= holdUntilPageGoes(() => { going.current = null; saveTyped(); });
      const { change: made } = latest.current;
      const saving = made ? typedGraphChangeOf((graph) => made(value, graph)) : null;
      // Typed back to the name it has, nothing it kept stands.
      if (!saving) {
        field.sent();
        return;
      }
      field.record({ recordKey: typedNameRecord(`${graphOperationSubject(saving.operations[0])}/${part}`), kind: "graph", hostPageId: saving.pageId,
        operations: saving.operations });
    },
    /** Saved now (blur, Enter), under the ID its typing was kept as. */
    saved(value: string) {
      typed.current = value;
      saveTyped();
    },
    /** Set aside: the field shows another value, or what was typed is let go (a new view's name closed unnamed). */
    settled() {
      typed.current = null;
      saveTyped();
    },
  };
}

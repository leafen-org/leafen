// A field over a value kept elsewhere — a file's, a view's, a setting's — saved as Enter is pressed or the field is
// left. That value comes again a moment after it is saved, or as someone else changes it, and it came over what was
// being typed: the letters were gone. It is put in only where the field still says what was last kept there.
//
// And a field may go without being left: Escape closes its window, a phone's sheet is swiped down, Back turns the page.
// It is taken away then before its blur is heard, and what was typed went with it, nothing said. So it is saved as it
// goes too, by what its blur does (`leave`), where something typed in it isn't saved yet.
import { useCallback, useEffect, useRef, useState, type Dispatch, type SetStateAction } from "react";

/** What a field's blur does, done as the field goes too: `leave` as last drawn, which does nothing where nothing was typed. */
export function useSavedAsItGoes(leave: () => void) {
  const latest = useRef(leave);
  useEffect(() => { latest.current = leave; });
  useEffect(() => () => latest.current(), []);
}

/**
 * What the field shows, what sets it, and what says that it is being saved now — what shows, or something else put in
 * at once. `of` is what the value is of, where the field goes from one to another: what was typed of the one isn't the other's.
 * `leave` is what leaving the field does, run as it goes with something typed in it and not saved.
 */
export function useTypedOver<Value>(value: Value, of?: unknown, leave?: () => void): [shown: Value, type: Dispatch<SetStateAction<Value>>, given: (typed?: Value) => void] {
  const [shown, setShown] = useState(value);
  const now = useRef(shown);
  now.current = shown;
  const kept = useRef(value);
  // Known at once, not as it is drawn again: put back by an Escape that closes its window too, it says nothing as it goes.
  const type = useCallback<Dispatch<SetStateAction<Value>>>((next) => {
    now.current = typeof next === "function" ? (next as (typed: Value) => Value)(now.current) : next;
    setShown(now.current);
  }, []);
  const its = useRef(of);
  useEffect(() => {
    if (now.current === kept.current || its.current !== of) setShown(value);
    [kept.current, its.current] = [value, of];
  }, [value, of]);
  useSavedAsItGoes(() => { if (now.current !== kept.current) leave?.(); });
  return [shown, type, (typed = now.current) => void (kept.current = typed)];
}

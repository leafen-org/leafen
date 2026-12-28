// A field over a value kept elsewhere — a file's, a view's, a setting's — saved as Enter is pressed or the field is
// left. That value comes again a moment after it is saved, or as someone else changes it, and it came over what was
// being typed: the letters were gone. It is put in only where the field still says what was last kept there.
import { useEffect, useRef, useState, type Dispatch, type SetStateAction } from "react";

/**
 * What the field shows, what sets it, and what says that it is being saved now — what shows, or something else put in
 * at once. `of` is what the value is of, where the field goes from one to another: what was typed of the one isn't the other's.
 */
export function useTypedOver<Value>(value: Value, of?: unknown): [shown: Value, type: Dispatch<SetStateAction<Value>>, given: (typed?: Value) => void] {
  const [shown, setShown] = useState(value);
  const now = useRef(shown);
  now.current = shown;
  const kept = useRef(value);
  const its = useRef(of);
  useEffect(() => {
    if (now.current === kept.current || its.current !== of) setShown(value);
    [kept.current, its.current] = [value, of];
  }, [value, of]);
  return [shown, setShown, (typed = now.current) => void (kept.current = typed)];
}

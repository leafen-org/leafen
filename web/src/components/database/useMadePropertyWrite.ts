import { useCallback, useEffect, useRef, useState } from "react";
import type { GraphProperty, GraphView } from "@/contentGraph";
import { afterNextPaint } from "@/lib/afterPress";

type Commit = (properties: readonly GraphProperty[], shownIn?: GraphView) => void;

/**
 * A property a settings screen makes: its settings open at once, as the
 * press's whole answer, and its write — the view's new column, the other
 * tables leaving it out, the save — follows once that frame is painted (a
 * press answers on the next frame; written in the press, the view drawn
 * again with the new column held the settings back some 200 ms on a slow
 * device). A change the screen makes next, or the screen closing first,
 * writes it before anything else.
 */
export function useMadePropertyWrite(commit: Commit, known: readonly GraphProperty[]) {
  const pending = useRef<(() => void) | null>(null);
  // The property made, shown until the properties read hold it.
  const [made, setMade] = useState<GraphProperty | null>(null);
  const flush = useCallback(() => {
    const write = pending.current;
    pending.current = null;
    write?.();
  }, []);
  useEffect(() => flush, [flush]);
  useEffect(() => {
    if (made && known.some(({ id }) => id === made.id)) setMade(null);
  }, [known, made]);
  const write = (property: GraphProperty, shownIn?: GraphView) => {
    flush();
    const go = () => commit([property], shownIn);
    pending.current = go;
    setMade(property);
    afterNextPaint(() => { if (pending.current === go) flush(); });
  };
  /** `run` after the property made here is written. */
  const after = <Args extends unknown[]>(run: ((...args: Args) => void) | undefined) => run && ((...args: Args) => { flush(); run(...args); });
  return { write, after, made: made && !known.some(({ id }) => id === made.id) ? made : null };
}

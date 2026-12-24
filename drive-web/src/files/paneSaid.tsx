// What came of something done in the details pane, said over the pane's foot for a moment, as wide as it: the
// eyes are there, not at the page's corner where the notices with something to press stand.
import { useCallback, useEffect, useState, type ReactNode } from "react";
import { announce } from "../shell/announcing";

/** How long it is up, its coming and going too (details.css). */
const UP_FOR = 2300;

/** The pane's strip, for its end, and what says a text on it. */
export function usePaneSaid(): [ReactNode, (text: string) => void] {
  const [said, setSaid] = useState<{ text: string; turn: number } | null>(null);
  useEffect(() => {
    if (!said) return;
    const timer = window.setTimeout(() => setSaid(null), UP_FOR);
    return () => window.clearTimeout(timer);
  }, [said]);
  const say = useCallback((text: string) => {
    announce(text);
    setSaid((was) => ({ text, turn: (was?.turn ?? 0) + 1 }));
  }, []);
  return [said && <p className="pane-said" key={said.turn} aria-hidden>{said.text}</p>, say];
}

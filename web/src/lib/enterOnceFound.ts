import { useEffect, useRef } from "react";
import { fieldEnter, imeComposing } from "./fieldKeyBoundary";
import { playHeldTyping, playHeldTypingNow } from "./heldTypingPlayback";

// How long a list is waited for at most: then nothing is picked, and Enter pressed again takes the row lit.
const WAITS_MS = 2000;
const LIT_BY_MS = 30;
// Keys that let go of the wait and do their own work.
const LETS_GO = /^(?:Escape|Backspace|Delete|Tab|Home|End|Arrow.+|Page.+)$/u;

/** What a picker says of its list while the server still looks up the words typed. */
export type Finding<T> = {
  /** Whether the words' answer is still on its way. */
  going: boolean;
  /** Whether this row names all the words typed (nameHoldsSearch): the answer, whatever comes. */
  answers(item: T): boolean;
};

/**
 * Enter on the row a list lit by itself waits, while the words typed are still being looked up and that row names only
 * some of them, and picks once they are: a page "모임 나래" stood first for "회의록 나래" until the row so named came, and Enter
 * in that moment mentioned, linked or moved into the wrong page. It then picks the row lit if that names all the words or
 * is the one Enter was pressed on; anything else is left for the person to see. A row the person lit is picked at once,
 * as one naming all the words is. Words typed on let go of the wait, as a letter being composed does.
 */
export function useEnterOnceFound<T>(list: { query: string; finding?: Finding<T>; lit: T | null; litByList: boolean; keyOf(item: T): string; pick(): void }) {
  const latest = useRef(list);
  latest.current = list;
  const held = useRef<{ query: string; key: string | null; timer: number; typed: string; free(): void } | null>(null);
  const gaveUp = useRef<string | null>(null);
  const letGo = () => {
    const was = held.current;
    if (!was) return "";
    window.clearTimeout(was.timer);
    was.free();
    held.current = null;
    return was.typed;
  };
  const play = (typed: string) => { if (typed) playHeldTyping([typed]); };
  const settle = (found: boolean) => {
    const was = held.current;
    if (!was) return;
    const { query, finding, lit, keyOf, pick } = latest.current, typed = letGo();
    if (query === was.query && lit !== null && (finding?.answers(lit) || found && keyOf(lit) === was.key)) pick();
    else if (!found) gaveUp.current = was.query;
    play(typed);
  };
  useEffect(() => {
    if (!held.current) return;
    if (held.current.query !== list.query) { play(letGo()); return; }
    if (list.finding?.going) return;
    // The list lights its first row a drawing after what was found is drawn, and so is read once it stands still.
    window.clearTimeout(held.current.timer);
    held.current.timer = window.setTimeout(() => settle(true), LIT_BY_MS);
  });
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => () => play(letGo()), []);
  return {
    /** Enter pressed: whether it waits. */
    waits() {
      const { query, finding, lit, litByList, keyOf } = latest.current;
      if (!finding?.going || !litByList || gaveUp.current === query || lit !== null && finding.answers(lit)) return false;
      letGo();
      // What was typed on goes in before a letter being composed, which no wait can hold.
      const composes = (event: Event) => {
        if (!held.current || event instanceof KeyboardEvent && !imeComposing(event)) return;
        play(letGo());
        playHeldTypingNow();
      };
      const begins = ["keydown", "compositionstart"];
      for (const type of begins) document.addEventListener(type, composes, true);
      held.current = { query, key: lit === null ? null : keyOf(lit), timer: window.setTimeout(() => settle(false), WAITS_MS), typed: "",
        free: () => { for (const type of begins) document.removeEventListener(type, composes, true); } };
      return true;
    },
    /** A key pressed as it waits, where the words are typed in the text itself: what is typed goes in once the row is picked. Whether it was taken. */
    typedOn(event: KeyboardEvent) {
      if (!held.current || event.metaKey || event.ctrlKey || event.altKey) return false;
      if (LETS_GO.test(event.key)) { play(letGo()); return false; }
      const text = fieldEnter(event) ? "\n" : Array.from(event.key).length === 1 ? event.key : "";
      if (!text) return false;
      held.current.typed += text;
      event.preventDefault(); event.stopPropagation();
      return true;
    },
  };
}

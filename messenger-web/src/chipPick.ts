// The chips of a field, reached by the keys of its words. With nothing before
// the caret, Backspace or the arrow back lights the last one; the arrows go on
// from chip to chip, and past the last into the words again. Backspace on a lit
// one takes it out and lights the one before it; a letter written takes its
// place. So one press never loses anybody.
import { useState, type KeyboardEvent } from "react";
import { aheadKey, backKey } from "@leafen/shared-web/readingSides";

const HOLDS = new Set(["Shift", "Meta", "Control", "Alt", "CapsLock"]);

export function useChipPick(count: number, onRemove: (at: number) => void) {
  const [at, setAt] = useState(-1);
  const lit = at < count ? at : -1;
  const leave = () => setAt(-1);
  /** Whether the key was the chips' own: asked before the field's others. */
  const keys = (event: KeyboardEvent<HTMLInputElement>): boolean => {
    const { key, currentTarget: box } = event;
    const held = event.metaKey || event.ctrlKey || event.altKey;
    if (event.nativeEvent.isComposing || HOLDS.has(key)) return false;
    if (lit < 0) {
      const first = box.value === "" || (box.selectionStart === 0 && box.selectionEnd === 0);
      if (!count || !first || held || event.shiftKey || (key !== "Backspace" && key !== backKey())) return false;
      setAt(count - 1);
    } else if (key === "Backspace" || key === "Delete") {
      onRemove(lit);
      setAt(lit - 1);
    } else if (key === backKey()) setAt(Math.max(lit - 1, 0));
    else if (key === aheadKey()) setAt(lit + 1 < count ? lit + 1 : -1);
    else if (key === "Escape") leave();
    else {
      if (!held && (key.length === 1 || key === "Process")) onRemove(lit);
      leave();
      return false;
    }
    event.preventDefault();
    return true;
  };
  return {
    keys,
    leave,
    /** What a chip is marked with. */
    chip: (index: number) => ({ "data-lit": index === lit || undefined }),
    /** What the field's words are given: no caret while a chip is lit, and none lit once it is left. */
    words: { "data-among-chips": lit >= 0 || undefined, onBlur: leave, onMouseDown: leave },
  };
}

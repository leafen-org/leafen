// The addresses written in a box look like links as they are typed, though
// they are words there until they are sent (richtext.ts): a highlight the
// browser paints over them, the box's lines left as they are under an input
// method.
import { useEffect, type RefObject } from "react";

import { trimmedLink, TYPED_LINK } from "./typedLinks";

const NAME = "m-address";
// The addresses in each box, all of them in the one highlight.
const boxes = new Map<HTMLElement, Range[]>();

function paint() {
  const all = [...boxes.values()].flat();
  if (all.length > 0) CSS.highlights.set(NAME, new Highlight(...all));
  else CSS.highlights.delete(NAME);
}

/** The addresses written as words in a box, where they are. */
export function addressesIn(box: HTMLElement): Range[] {
  const found: Range[] = [];
  const walker = document.createTreeWalker(box, NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const words = node.textContent ?? "";
    // Code's words are words; a link's own looks are its.
    if (!/:\/\/|www\./i.test(words) || node.parentElement?.closest('a, code, [data-kind="pre"], [contenteditable="false"]')) continue;
    for (const match of words.matchAll(TYPED_LINK)) {
      const address = trimmedLink(match[0]);
      if (!address || address.length < 8) continue;
      const range = document.createRange();
      range.setStart(node, match.index);
      range.setEnd(node, match.index + address.length);
      found.push(range);
    }
  }
  return found;
}

/** Marks the addresses of a box while it is there. */
export function useBoxAddresses(editor: RefObject<HTMLElement | null>) {
  useEffect(() => {
    const box = editor.current;
    if (!box || typeof Highlight === "undefined" || !CSS.highlights) return;
    let frame = 0;
    const look = () => {
      frame = 0;
      const now = addressesIn(box);
      if (now.length === 0 && !boxes.has(box)) return;
      if (now.length > 0) boxes.set(box, now);
      else boxes.delete(box);
      paint();
    };
    const watch = new MutationObserver(() => (frame ||= requestAnimationFrame(look)));
    watch.observe(box, { childList: true, characterData: true, subtree: true });
    look();
    return () => {
      watch.disconnect();
      cancelAnimationFrame(frame);
      if (boxes.delete(box)) paint();
    };
  }, []);
}

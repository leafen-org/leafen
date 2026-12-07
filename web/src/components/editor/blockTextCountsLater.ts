import { useEffect, useState } from "react";
import { afterNextPaint, inSlices } from "@/lib/afterPress";
import { countCharacters, countWords } from "@/lib/rowMenuDocumentStats";
import { blockTextCounts } from "./blockHandleModel";

type Counts = { words: number; chars: number };

// Texts counted as the menu draws: a few hundred lines take a few ms.
const COUNTED_AT_ONCE = 500;

/**
 * The block menu's foot counts (blockTextCounts) of these texts, each a text
 * or how to read it. Many are counted after the menu is painted, a few ms at
 * a time, and show once all are: the menu opens at the press, as the
 * instant-response rule asks, and a press meanwhile is taken between the
 * pieces (2026-12-06: the 30,000 lines of a toggle, read and counted as its
 * menu drew, held its opening some 0.3 s at CPU ×2). Counted again for new
 * `of` (the blocks and graph they are of), or for new texts without one.
 */
export function useBlockTextCounts(texts: readonly (string | (() => string))[], of?: unknown): Counts | null {
  const many = texts.length > COUNTED_AT_ONCE;
  const key = of ?? texts;
  const [later, setLater] = useState<{ key: unknown; counts: Counts } | null>(null);
  const textsNow = many ? texts : null;
  useEffect(() => {
    if (!textsNow) return undefined;
    const stop = new AbortController();
    let words = 0, chars = 0;
    const cancel = afterNextPaint(() => {
      void inSlices(textsNow, (text) => {
        const read = typeof text === "string" ? text : text();
        words += countWords(read);
        chars += countCharacters(read);
      }, { signal: stop.signal }).then((done) => { if (done) setLater({ key, counts: { words, chars } }); });
    }, stop.signal);
    return () => { stop.abort(); cancel(); };
    // Counted once for what they are of: a redraw makes the texts anew.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [many, key]);
  if (!many) return blockTextCounts(texts.map((text) => typeof text === "string" ? text : text()));
  return later?.key === key ? later.counts : null;
}

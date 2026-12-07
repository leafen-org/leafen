import { useEffect, useMemo, useState } from "react";
import { afterNextPaint, inSlices } from "./afterPress";
import { countPageBody, type PageBodyReads } from "./pageBodyStats";
import { countWords } from "./rowMenuDocumentStats";

// Blocks counted as the menu draws: a few hundred take a few ms.
const COUNTED_AT_ONCE = 500;

/**
 * The words a page's "⋯" foot names (an open row page's too, DatabaseRowMenu), of the body `read` gives, while
 * `counted`: none are read while the menu is drawn ahead and hidden, nor for
 * a menu that names none. A few hundred blocks are counted as the menu draws;
 * more are counted after it is painted, a few ms at a time, and named once
 * all are (null until then), as the block menu's foot does
 * (blockTextCountsLater.ts): the page's 30,000 lines were read and counted
 * as it opened, some 2.5 s, for the menu drawn ahead (2026-12-06). Read once
 * each time the menu shows, for the page `of`.
 */
export function usePageBodyWords(read: () => PageBodyReads, counted: boolean, of: string): number | null {
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const body = useMemo(() => counted ? read() : null, [counted, of]);
  const many = body !== null && body.reads.length > COUNTED_AT_ONCE;
  const now = useMemo(() => body && !many ? countPageBody(body).words : null, [body, many]);
  const [later, setLater] = useState<{ body: PageBodyReads; words: number } | null>(null);
  useEffect(() => {
    if (!many || !body) return undefined;
    const stop = new AbortController();
    let words = 0;
    const cancel = afterNextPaint(() => {
      void inSlices(body.reads, (part) => {
        for (const text of part()) words += countWords(text);
      }, { signal: stop.signal }).then((done) => { if (done) setLater({ body, words }); });
    }, stop.signal);
    return () => { stop.abort(); cancel(); };
  }, [many, body]);
  if (!many) return now;
  return later?.body === body ? later.words : null;
}

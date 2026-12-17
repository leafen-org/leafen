// The page of a document being read, and the way to another.
import { useCallback, useEffect, useState, type RefObject } from "react";
import { pagesOf } from "./anchors";

export function usePages({ doc, stage, drawn, on, count, id }: {
  doc: RefObject<HTMLDivElement | null>; stage: RefObject<HTMLDivElement | null>;
  /** Counts the document's drawings: its pages are read again after each. */
  drawn: number;
  /** Whether this kind has pages. */
  on: boolean;
  /** How many there are, where more are told of than are drawn. */
  count?: number;
  id: string;
}) {
  const [pages, setPages] = useState<{ at: number; count: number } | null>(null);
  useEffect(() => setPages(null), [id]);
  // The page read: the one at the stage's upper third.
  useEffect(() => {
    const box = stage.current;
    if (!box || !on) return setPages(null);
    const read = () => {
      const all = doc.current ? pagesOf(doc.current) : [];
      if (!all.length) return setPages(null);
      const line = box.getBoundingClientRect().top + box.clientHeight / 3;
      let at = all.findIndex((page) => page.getBoundingClientRect().bottom > line);
      if (at < 0) at = all.length - 1;
      const total = count ?? all.length;
      setPages((was) => (was?.at === at && was.count === total ? was : { at, count: total }));
    };
    read();
    box.addEventListener("scroll", read, { passive: true });
    return () => box.removeEventListener("scroll", read);
  }, [drawn, on, count, doc, stage]);
  const goPage = useCallback(
    (page: number) => {
      const to = doc.current && pagesOf(doc.current)[page];
      const box = stage.current;
      if (to && box) box.scrollTop += to.getBoundingClientRect().top - box.getBoundingClientRect().top - 16;
    },
    [doc, stage],
  );
  return { pages, goPage };
}

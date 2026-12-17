import { useLayoutEffect, useState, type RefObject } from "react";
import { pagesOf } from "../preview/anchors";

export type PageBox = { page: number; left: number; top: number; width: number; height: number };

/** Where each page of the document drawn stands within it, read again after each drawing. */
export function usePageBoxes(doc: RefObject<HTMLDivElement | null>, ...drawn: unknown[]): PageBox[] {
  const [boxes, setBoxes] = useState<PageBox[]>([]);
  useLayoutEffect(() => {
    const box = doc.current;
    if (!box) return;
    const from = box.getBoundingClientRect();
    const read = pagesOf(box).map((page, index) => {
      const at = page.getBoundingClientRect();
      return { page: Number(page.dataset.page ?? index), left: at.left - from.left, top: at.top - from.top, width: at.width, height: at.height };
    });
    setBoxes((was) => (JSON.stringify(was) === JSON.stringify(read) ? was : read));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [doc, ...drawn]);
  return boxes;
}

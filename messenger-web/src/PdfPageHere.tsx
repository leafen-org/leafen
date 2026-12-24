// A page of a PDF drawn on this page itself, as it comes near: of one a
// password keeps shut, which only the password's giver sees drawn.
import { useEffect, useRef } from "react";
import { drawPage, type PdfDocument } from "@leafen/shared-web/pdfPages";

const NEAR = "1200px 0px";

export function PdfPageHere({ pdf, page, size, className, onSize }: {
  pdf: PdfDocument; page: number; size: [number, number]; className?: string;
  /** Told how large the page is once it is read: until then it is taken to be as the first. */
  onSize?: (size: [number, number]) => void;
}) {
  const box = useRef<HTMLCanvasElement>(null);
  const told = useRef(onSize);
  told.current = onSize;
  useEffect(() => {
    const canvas = box.current;
    if (!canvas) return;
    let live = true;
    const watch = new IntersectionObserver((entries) => {
      if (!entries.some((entry) => entry.isIntersecting)) return;
      watch.disconnect();
      void (async () => {
        const read = await pdf.getPage(page + 1);
        const whole = read.getViewport({ scale: 1 });
        if (!live) return;
        told.current?.([whole.width, whole.height]);
        await drawPage(read, canvas, canvas.clientWidth || whole.width);
        read.cleanup();
      })().catch(() => undefined);
    }, { rootMargin: NEAR });
    watch.observe(canvas);
    return () => {
      live = false;
      watch.disconnect();
    };
  }, [pdf, page]);
  return <canvas ref={box} className={className} style={{ aspectRatio: `${size[0]} / ${size[1]}` }} />;
}

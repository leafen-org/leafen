import { useEffect, useLayoutEffect, useRef, useState, type RefObject } from "react";
import styles from "./editorStyles.generated.module.css";
import { PdfLocked } from "./PdfLocked";
import { mendAppFilesRead } from "@/lib/failedAppFiles";
import { reloadWhenAtRest } from "@/lib/reloadAtRest";
import { codeAsPageStands } from "@/lib/screenLoad";
import { touchScreen } from "@/lib/screenKind";
import { openPdf, pdfJsFailed, type PdfJs } from "../../../../shared-web/src/pdfPages";
import { pickFromBeside } from "../../../../shared-web/src/pickedBeside";
import { keepPicksToWords } from "../../../../shared-web/src/pickedWords";

declare const __LEAFEN_PDF_PICTURE_SCRIPTS__: string;

let pdfJs: Promise<PdfJs> | null = null;

// pdf.js and its worker load with the first PDF shown: pdf.js's legacy build,
// which brings the newest JavaScript methods pdf.js calls to a browser
// without them and uses the browser's own where it has them (with the
// standard build, a browser before Safari 26.2, Chrome 147 or Firefox 144
// drew no page, or no embedded font). They are the page's own files, not the
// server's as the other screens' are: an app's page runs no code of the server
// it works with, and has them without a connection.
function loadPdfJs() {
  pdfJs ??= codeAsPageStands(() => Promise.all([import("pdfjs-dist/legacy/build/pdf.mjs"), import("pdfjs-dist/legacy/build/pdf.worker.min.mjs?url")])).then(([module, worker]) => {
    if (!module.getDocument) throw new SyntaxError("pdf.js came cut short.");
    module.GlobalWorkerOptions.workerSrc = worker.default;
    // Typed as the other screens' copy is, whose types say more of a page's viewport than the package's own.
    return module as unknown as PdfJs;
  }).catch((error: unknown) => {
    pdfJs = null;
    throw error;
  });
  return pdfJs;
}

// Room left beside a page's picture in its frame: 16px each side and a scrollbar's width,
// which a touch screen's scrollbar, lying over the pages, takes none of.
const PAGE_INSET = 32 + 15, TOUCH_PAGE_INSET = 32;

// How long a frame's width rests before its pages are drawn again at it.
const REDRAW_REST_MS = 150;

/**
 * The width of the frame a PDF's pages stand in, in whole pixels down (the
 * frame floored less the room beside the pages): measured before they are
 * first drawn and again once it rests after it changes — the page turned
 * full width, the window or the column narrower, the block dragged wider.
 */
function useFrameWidth(boxRef: RefObject<HTMLDivElement | null>) {
  const [width, setWidth] = useState(0);
  useLayoutEffect(() => {
    const frame = boxRef.current?.parentElement;
    if (!frame) return undefined;
    // Its laid out width, not clientWidth, which rounds a 577.5 frame up to 578, nor a transformed box's.
    const read = () => Math.floor(Number.parseFloat(getComputedStyle(frame).width) || 0);
    setWidth(read());
    let waiting = 0;
    // A drag's width is drawn once it is let go: the pages are scaled meanwhile (.pdfBlock[data-resizing]).
    const measure = () => {
      window.clearTimeout(waiting);
      waiting = window.setTimeout(() => frame.closest("[data-resizing]") ? measure() : setWidth(read()), REDRAW_REST_MS);
    };
    const observer = new ResizeObserver(measure);
    observer.observe(frame);
    return () => { observer.disconnect(); window.clearTimeout(waiting); };
  }, [boxRef]);
  return width;
}

/**
 * A PDF's pages as its block shows them: pdf.js draws
 * each page white across the box less 16px each side and a scrollbar's
 * width, 8px apart, its words selectable, in a grey box that scrolls. They are
 * drawn again at the frame's width whenever it changes (a linked PDF's pages
 * 657 → 1170 wide as its page turns full width, without opening it again).
 * One a password keeps shut asks for it in the box (PdfLocked), once: what
 * opened it is held here alone, for the drawings after.
 */
export function PdfPages({ url, title, onFailed, boxRef, height }: {
  url: string; title: string; onFailed: () => void;
  boxRef: RefObject<HTMLDivElement | null>;
  /** The box's height its corners set; 320px without one. */
  height?: number;
}) {
  const failed = useRef(onFailed);
  failed.current = onFailed;
  const frameWidth = useFrameWidth(boxRef);
  const [locked, setLocked] = useState<{ wrong: boolean; give: (password: string) => void } | null>(null);
  const opens = useRef<{ url: string; password: string } | null>(null);
  useEffect(() => {
    const box = boxRef.current;
    if (!box || !frameWidth) return;
    let current = true;
    const leaving = new AbortController();
    const ask = (wrong: boolean) => new Promise<string>((give) => {
      if (!wrong && opens.current?.url === url) return give(opens.current.password);
      if (current) setLocked({ wrong, give: (password) => { opens.current = { url, password }; give(password); } });
    });
    void openPdf({ url }, ask, { code: loadPdfJs, pictureScripts: __LEAFEN_PDF_PICTURE_SCRIPTS__, signal: leaving.signal }).then(async ({ document: loaded }) => {
      const { TextLayer } = await loadPdfJs();
      if (!current) return;
      setLocked(null);
      // Drawn at the frame's width: the box reaches 16px past it, where the frame hides its scrollbar.
      const width = Math.max(1, frameWidth - (touchScreen() ? TOUCH_PAGE_INSET : PAGE_INSET));
      const ratio = window.devicePixelRatio || 1;
      for (let number = 1; number <= loaded.numPages && current; number += 1) {
        const page = await loaded.getPage(number);
        if (!current) return;
        const scale = width / page.getViewport({ scale: 1 }).width;
        const viewport = page.getViewport({ scale });
        const holder = box.ownerDocument.createElement("div");
        holder.className = styles.pdfPage;
        const canvas = box.ownerDocument.createElement("canvas");
        canvas.width = Math.floor(viewport.width * ratio);
        canvas.height = Math.floor(viewport.height * ratio);
        canvas.style.width = `${viewport.width}px`;
        canvas.style.aspectRatio = `${viewport.width} / ${viewport.height}`;
        const text = box.ownerDocument.createElement("div");
        text.className = styles.pdfTextLayer;
        text.style.setProperty("--total-scale-factor", String(scale));
        text.style.width = `${viewport.width}px`;
        text.style.height = `${viewport.height}px`;
        holder.append(canvas, text);
        box.append(holder);
        await page.render({ canvas, viewport, transform: ratio === 1 ? undefined : [ratio, 0, 0, ratio, 0, 0] }).promise;
        if (!current) return;
        await new TextLayer({ textContentSource: page.streamTextContent(), container: text, viewport }).render();
        keepPicksToWords(text);
      }
    }).catch(async (error: unknown) => {
      if (current) failed.current();
      // pdf.js that a browser kept cut short opens no PDF in this page, and once it has come whole does in the next.
      if (pdfJsFailed(error) && await mendAppFilesRead()) reloadWhenAtRest({ shown: true, why: "screen-code-failed" });
    });
    return () => {
      current = false;
      leaving.abort();
      box.replaceChildren();
    };
  }, [url, frameWidth, boxRef]);
  useEffect(() => (boxRef.current ? pickFromBeside(boxRef.current) : undefined), [boxRef]);
  const style = height ? { height } : undefined;
  return <>
    {locked ? <div className={styles.pdfPages} role="document" aria-label={title} style={{ ...style, width: "100%" }}><PdfLocked key={String(locked.wrong)} wrong={locked.wrong} onGive={locked.give} /></div> : null}
    <div ref={boxRef} className={styles.pdfPages} role="document" data-document-pages aria-label={title} style={locked ? { display: "none" } : style} />
  </>;
}

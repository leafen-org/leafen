// A PDF's pages drawn on the screen, for the Print settings' preview
// (PrintSettings.tsx): by pdf.js, which the server has for its documents'
// previews (internal/app/document_preview_frame.go) and gives here too. The
// pages in view are drawn before they show, the rest as they come into view.
import { API_ROOT } from "@leafen/shared-web/signedInRequests";
import { serverPath } from "@leafen/shared-web/serverOrigin";

type Viewport = { width: number; height: number };
type Page = { getViewport: (options: { scale: number }) => Viewport; render: (options: { canvas: HTMLCanvasElement; viewport: Viewport }) => { promise: Promise<void> } };
export type Drawable = { numPages: number; getPage: (number: number) => Promise<Page>; loadingTask: { destroy: () => Promise<void> } };
type PdfJs = { GlobalWorkerOptions: { workerSrc: string }; getDocument: (options: object) => { promise: Promise<Drawable> } };

const base = `${API_ROOT}/document-preview/pdfjs/`;
let reader: Promise<PdfJs> | null = null;

/** Opens a PDF to draw pages of. */
export async function readPdf(bytes: Uint8Array): Promise<Drawable> {
  reader ??= import(/* @vite-ignore */ serverPath(`${base}pdf.min.mjs`)).then((pdfjs: PdfJs) => {
    pdfjs.GlobalWorkerOptions.workerSrc = serverPath(`${base}pdf.worker.min.mjs`);
    return pdfjs;
  });
  const pdfjs = await reader.catch((error: unknown) => {
    reader = null;
    throw error;
  });
  const given = { data: bytes.slice(), isEvalSupported: false, cMapUrl: serverPath(`${base}cmaps/`), cMapPacked: true, wasmUrl: serverPath(`${base}wasm/`), iccUrl: serverPath(`${base}iccs/`) };
  return pdfjs.getDocument(given).promise;
}

/** Draws a page as wide as its canvas stands on the screen. */
export async function drawPage(pdf: Drawable, number: number, canvas: HTMLCanvasElement): Promise<void> {
  const wide = canvas.clientWidth * window.devicePixelRatio;
  if (!wide) return;
  // Drawn aside and put on at once, so that the page before it stays till then.
  putDrawn(canvas, await drawAside(pdf, number, wide));
}

/** A page drawn on a canvas of its own, `wide` pixels across: to put on a page's canvas once it is there. */
export async function drawAside(pdf: Drawable, number: number, wide: number): Promise<HTMLCanvasElement> {
  const page = await pdf.getPage(number);
  const viewport = page.getViewport({ scale: wide / page.getViewport({ scale: 1 }).width });
  const drawn = document.createElement("canvas");
  drawn.width = Math.round(viewport.width);
  drawn.height = Math.round(viewport.height);
  await page.render({ canvas: drawn, viewport }).promise;
  return drawn;
}

/** Puts a page drawn aside on the canvas shown. */
export function putDrawn(canvas: HTMLCanvasElement, drawn: HTMLCanvasElement): void {
  canvas.width = drawn.width;
  canvas.height = drawn.height;
  canvas.getContext("2d")?.drawImage(drawn, 0, 0);
}

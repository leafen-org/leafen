// pdf.js, as the server carries it for every service (the documents' file
// preview): loaded from its address with the first PDF a page draws itself.
// What each service puts around the pages is its own.

export type PdfViewport = { width: number; height: number; scale: number; convertToViewportRectangle: (rect: number[]) => number[] };
export type PdfPage = {
  getViewport: (options: { scale: number }) => PdfViewport;
  render: (options: { canvas: HTMLCanvasElement; viewport: PdfViewport; transform?: number[] }) => { promise: Promise<void>; cancel: () => void };
  streamTextContent: () => ReadableStream;
  getTextContent: () => Promise<{ items: { str?: string }[] }>;
  getAnnotations: () => Promise<{ subtype: string; url?: string; dest?: unknown; rect: number[] }[]>;
  cleanup: () => void;
};
export type PdfDocument = {
  numPages: number;
  getPage: (number: number) => Promise<PdfPage>;
  getDestination: (name: string) => Promise<unknown[] | null>;
  getPageIndex: (ref: unknown) => Promise<number>;
};
type LoadingTask = { promise: Promise<PdfDocument>; destroy: () => Promise<void>; onPassword?: (update: (password: string) => void, reason: number) => void };
type PdfJs = {
  GlobalWorkerOptions: { workerSrc: string };
  getDocument: (options: Record<string, unknown>) => LoadingTask;
  TextLayer: new (options: { textContentSource: ReadableStream; container: HTMLElement; viewport: PdfViewport }) => { render: () => Promise<void>; cancel: () => void };
};

const files = () => new URL("/api/leafen/v1/document-preview/pdfjs/", window.location.origin).href;
let loading: Promise<PdfJs> | null = null;

export function pdfJs(): Promise<PdfJs> {
  loading ??= (import(/* @vite-ignore */ `${files()}pdf.min.mjs`) as Promise<PdfJs>).then(
    (module) => {
      module.GlobalWorkerOptions.workerSrc = `${files()}pdf.worker.min.mjs`;
      return module;
    },
    (error: unknown) => {
      loading = null;
      throw error;
    },
  );
  return loading;
}

/** A PDF open to draw. `shut` says that it opened by its password alone: what is drawn of it is for who gave it, and none of it goes to the server. */
export type OpenedPdf = { document: PdfDocument; close: () => void; shut?: boolean };

/**
 * Opens a PDF by its address — read by ranges, so a long one's first pages
 * come before the rest — or from its bytes. `ask` is asked for the password
 * of one kept under a password, again while what it gives is wrong.
 */
export async function openPdf(source: { url: string } | { data: Uint8Array }, ask?: (wrong: boolean) => Promise<string>): Promise<OpenedPdf> {
  const module = await pdfJs();
  const task = module.getDocument({ ...source, cMapUrl: `${files()}cmaps/`, cMapPacked: true, wasmUrl: `${files()}wasm/`, iccUrl: `${files()}iccs/`, enableXfa: false });
  let shut = false;
  if (ask) {
    task.onPassword = (update, reason) => {
      shut = true;
      void ask(reason === 2).then(update, () => task.destroy());
    };
  }
  return { document: await task.promise, close: () => void task.destroy(), shut };
}

/** Draws a page on a canvas, as wide as asked, its pixels the screen's. */
export async function drawPage(page: PdfPage, canvas: HTMLCanvasElement, width: number, ratio = window.devicePixelRatio || 1): Promise<PdfViewport> {
  const scale = width / page.getViewport({ scale: 1 }).width;
  const viewport = page.getViewport({ scale });
  canvas.width = Math.floor(viewport.width * ratio);
  canvas.height = Math.floor(viewport.height * ratio);
  await page.render({ canvas, viewport, transform: ratio === 1 ? undefined : [ratio, 0, 0, ratio, 0, 0] }).promise;
  return viewport;
}

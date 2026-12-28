// pdf.js, as the server carries it for every service (the documents' file
// preview): loaded from its address with the first PDF a page draws itself.
// Every PDF a screen draws opens here (scripts/check-pdf-openings.mjs), with
// the files pdf.js reads for some of them. What each service puts around the
// pages is its own.
import { serverPath } from "./serverOrigin";

// The part of pdf.js used here, by hand, as it comes with no types of its own: a name it no longer has is found only as it
// is called, so what calls one says where it fails.
export type PdfViewport = { width: number; height: number; scale: number; convertToViewportPoint: (x: number, y: number) => number[] };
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
export type PdfJs = {
  GlobalWorkerOptions: { workerSrc: string };
  getDocument: (options: Record<string, unknown>) => LoadingTask;
  TextLayer: new (options: { textContentSource: ReadableStream; container: HTMLElement; viewport: PdfViewport }) => { render: () => Promise<void>; cancel: () => void };
};

const PDFJS = "/api/leafen/v1/document-preview/pdfjs/";
const files = () => new URL(PDFJS, window.location.origin).href;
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
 * What pdf.js reads beside a PDF, each as one asks for it: the tables of the
 * letters of Korean, Japanese and Chinese fonts that carry none of their own,
 * without which they draw as blanks, and what unpacks some pictures. They come
 * from the server worked with, which an app's own page isn't on.
 */
const readBeside = () => Object.fromEntries([["cMapUrl", "cmaps"], ["wasmUrl", "wasm"], ["iccUrl", "iccs"]]
  .map(([asked, folder]) => [asked, new URL(serverPath(`${PDFJS}${folder}/`), window.location.origin).href]));

const read = new Map<string, Promise<Uint8Array>>();

/** Reads those for pdf.js, each once: a PDF opened again, as when its frame grows wider, draws its letters with no connection too. */
class ReadOnce {
  constructor(private readonly folders: Record<string, string | null>) {}

  fetch({ kind, filename }: { kind: string; filename: string }): Promise<Uint8Array> {
    const address = `${this.folders[kind]}${filename}`;
    const before = read.get(address);
    if (before) return before;
    const bytes = fetch(address).then(async (answer) => {
      if (!answer.ok) throw new Error(`Unable to load ${filename}`);
      return new Uint8Array(await answer.arrayBuffer());
    });
    read.set(address, bytes);
    bytes.catch(() => read.delete(address));
    return bytes;
  }
}

/**
 * Opens a PDF by its address — read by ranges, so a long one's first pages
 * come before the rest — or from its bytes. `ask` is asked for the password
 * of one kept under a password, again while what it gives is wrong. `code` is
 * pdf.js where a screen carries its own, and `signal` closes the PDF, open or
 * still opening.
 */
export async function openPdf(
  source: { url: string } | { data: Uint8Array },
  ask?: (wrong: boolean) => Promise<string>,
  { code = pdfJs, signal }: { code?: () => Promise<PdfJs>; signal?: AbortSignal } = {},
): Promise<OpenedPdf> {
  const module = await code();
  signal?.throwIfAborted();
  const task = module.getDocument({ ...source, ...readBeside(), cMapPacked: true, BinaryDataFactory: ReadOnce, enableXfa: false });
  signal?.addEventListener("abort", () => void task.destroy(), { once: true });
  let shut = false;
  if (ask) {
    task.onPassword = (update, reason) => {
      shut = true;
      void ask(reason === 2).then(update, () => task.destroy());
    };
  }
  return { document: await task.promise, close: () => void task.destroy(), shut };
}

/** Where a box of a page, two corners as its file has them, stands on the page as it is drawn: enlarged and turned with it. */
export function boxOn(viewport: PdfViewport, [x1, y1, x2, y2]: number[]): { left: number; top: number; width: number; height: number } {
  const [one, other] = [viewport.convertToViewportPoint(x1, y1), viewport.convertToViewportPoint(x2, y2)];
  return { left: Math.min(one[0], other[0]), top: Math.min(one[1], other[1]), width: Math.abs(one[0] - other[0]), height: Math.abs(one[1] - other[1]) };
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

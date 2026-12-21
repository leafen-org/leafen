// pdf.js, as the server carries it for every service (the documents' file
// preview): loaded from its address with the first PDF shown.
import type { SeenCut, SeenSheet } from "../previewWire.generated";

export type PdfViewport = { width: number; height: number; scale: number; convertToViewportRectangle: (rect: number[]) => number[] };
export type PdfPage = {
  getViewport: (options: { scale: number }) => PdfViewport;
  render: (options: { canvas: HTMLCanvasElement; viewport: PdfViewport; transform?: number[] }) => { promise: Promise<void>; cancel: () => void };
  streamTextContent: () => ReadableStream;
  getTextContent: () => Promise<{ items: { str?: string }[] }>;
  getAnnotations: () => Promise<{ subtype: string; url?: string; dest?: unknown; rect: number[] }[]>;
  cleanup: () => void;
};
/**
 * A workbook's sheet among the pages the server draws: its name, the page it starts at (from 1), how many are its,
 * the one it opened at, how much of them its columns' letters and its rows' numbers take, in pixels at 100%, and where
 * its pages show only the first part of it how many rows and columns it has (cut).
 */
export type { SeenSheet };

export type PdfDocument = {
  numPages: number;
  /** A workbook's sheets, where the server draws its pages (seen.ts): shown as tabs, not pages. */
  sheets?: SeenSheet[];
  /** How many pages the document has, or sheets the workbook has, where the pages drawn of it stop short of it. */
  cut?: SeenCut;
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

/**
 * Opens a PDF by its address — read by ranges, so a long one's first pages
 * come before the rest — or from its bytes. `ask` is asked for the password
 * of one kept under a password, again while what it gives is wrong.
 */
export async function openPdf(source: { url: string } | { data: Uint8Array }, ask?: (wrong: boolean) => Promise<string>): Promise<{ document: PdfDocument; close: () => void }> {
  const module = await pdfJs();
  const task = module.getDocument({ ...source, cMapUrl: `${files()}cmaps/`, cMapPacked: true, wasmUrl: `${files()}wasm/`, iccUrl: `${files()}iccs/`, enableXfa: false });
  if (ask) task.onPassword = (update, reason) => void ask(reason === 2).then(update, () => task.destroy());
  return { document: await task.promise, close: () => void task.destroy() };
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

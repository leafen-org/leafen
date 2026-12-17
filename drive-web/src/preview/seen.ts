// A file seen and not taken: its viewer may not download, copy or print it,
// so the server draws it (internal/drive/v3/seen.go) and the preview shows
// what it drew — a picture, a text's words, a document's pages as pictures,
// a film played from where only a player is answered.
import { readShownText } from "@leafen/shared-web/readText";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { answer, ApiError, call, type DriveFile } from "../api";
import type { PdfDocument, PdfPage, PdfViewport, SeenSheet } from "./pdf";

/** Whether the person may see a file and not take it. */
export const onlySeen = (file: DriveFile | null): boolean => file?.capabilities?.canDownload === false;

const at = (file: DriveFile, path: string) => `/drive/v3/files/${encodeURIComponent(file.id)}/preview/${path}`;

/** Says "no preview" for a kind the server draws none of, as a kind with no view of it does. */
const plain = (error: unknown): never => {
  throw error instanceof ApiError && error.reason === "previewUnavailable" ? new Error("no preview") : error;
};

async function picture(path: string, signal?: AbortSignal): Promise<Blob> {
  const response = await fetchSignedIn(path, { signal });
  if (!response.ok) await answer(response);
  return response.blob();
}

/** A picture as the server drew it, at an address of this page's: `forget` lets it go. */
export async function seenPicture(file: DriveFile): Promise<string> {
  return URL.createObjectURL(await picture(at(file, "picture")).catch(plain));
}

export async function seenText(file: DriveFile): Promise<{ text: string; cut: boolean }> {
  const { data, cut } = await call<{ data: string; cut: boolean }>(at(file, "text")).catch(plain);
  return { text: readShownText(Uint8Array.from(atob(data), (letter) => letter.charCodeAt(0)), cut).text, cut };
}

export const seenStream = (file: DriveFile): Promise<string> => call<{ url: string }>(at(file, "stream")).catch(plain).then(({ url }) => serverPath(url));

type Drawn = { pages: { width: number; height: number }[]; sheets?: SeenSheet[]; cut?: { pages?: number; sheets?: number } };

/**
 * How long an office file's pages not made yet are waited for, asked again a little later each time, before the
 * preview says so: someone who may edit the file with the drive open makes them within moments of a reader asking.
 */
const pendingWaits = [2_000, 4_000, 6_000, 8_000];

async function drawnPages(file: DriveFile): Promise<Drawn> {
  for (let tried = 0; ; tried++) {
    try {
      return await call<Drawn>(at(file, "pages"));
    } catch (error) {
      if (!(error instanceof ApiError) || error.reason !== "previewPending" || tried >= pendingWaits.length) return plain(error);
      await new Promise((done) => window.setTimeout(done, pendingWaits[tried]));
    }
  }
}

/** Opens a file's pages as the server draws them, as openPdf opens a PDF: each a picture, with no words to pick or find. */
export async function openSeen(file: DriveFile): Promise<{ document: PdfDocument; close: () => void }> {
  const { pages, sheets, cut } = await drawnPages(file);
  const closed = new AbortController();
  const page = (number: number): PdfPage => {
    const size = pages[number - 1];
    return {
      getViewport: ({ scale }) => ({ width: size.width * scale, height: size.height * scale, scale, convertToViewportRectangle: (rect) => rect }) satisfies PdfViewport,
      render: ({ canvas }) => {
        const stop = new AbortController();
        const signal = AbortSignal.any([stop.signal, closed.signal]);
        const draw = async () => {
          const drawn = await createImageBitmap(await picture(at(file, `pages/${number}?width=${Math.max(1, canvas.width)}`), signal));
          if (!signal.aborted) canvas.getContext("2d")?.drawImage(drawn, 0, 0, canvas.width, canvas.height);
          drawn.close();
        };
        return { promise: draw(), cancel: () => stop.abort() };
      },
      streamTextContent: () => new ReadableStream({ start: (controller) => controller.close() }),
      getTextContent: async () => ({ items: [] }),
      getAnnotations: async () => [],
      cleanup: () => undefined,
    };
  };
  const document: PdfDocument = { numPages: pages.length, sheets, cut, getPage: async (number) => page(number), getDestination: async () => null, getPageIndex: async () => 0 };
  return { document, close: () => closed.abort() };
}

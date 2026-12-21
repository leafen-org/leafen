// The small picture a list shows of a PDF's first page, a film's first scene
// or a text's first lines: the server draws pictures only of picture files,
// so the browser that uploads or previews one of these draws it and gives it
// with the file, as Google's API takes one (contentHints.thumbnail). One at
// a time, and never in the way: without one, the kind's icon stands.
import { api, type DriveFile } from "../api";
import { personNow } from "../asPerson";
import { drawPage, openPdf, type PdfDocument } from "../preview/pdf";
import { drawUploaded } from "./officePictures";

const WIDTH = 560;
/** As tall as the picture is kept: what a tile or the details pane shows is cut from its top. */
const HEIGHT = 560;
const PDF_MOST = 60 << 20;
const FILM_WAIT = 10_000;

const isText = (type: string) =>
  (/^text\//.test(type) && !/^text\/(csv|tab-separated-values|markdown|x-markdown)$/.test(type)) || /^application\/(json|xml|javascript|x-sh|x-yaml|yaml|toml)$/.test(type);

function page(height = HEIGHT): { canvas: HTMLCanvasElement; context: CanvasRenderingContext2D } {
  const canvas = document.createElement("canvas");
  canvas.width = WIDTH;
  canvas.height = height;
  const context = canvas.getContext("2d")!;
  context.fillStyle = "white"; // check-colors: data — the paper a file's own page is drawn on
  context.fillRect(0, 0, canvas.width, canvas.height);
  return { canvas, context };
}

async function ofPdf(document: PdfDocument): Promise<HTMLCanvasElement> {
  const first = await document.getPage(1);
  const whole = globalThis.document.createElement("canvas");
  await drawPage(first, whole, WIDTH, 1);
  const { canvas, context } = page(Math.min(HEIGHT, whole.height));
  context.drawImage(whole, 0, 0);
  return canvas;
}

function ofFilm(film: HTMLVideoElement): HTMLCanvasElement | null {
  if (!film.videoWidth || !film.videoHeight) return null;
  const { canvas, context } = page(Math.max(1, Math.round((WIDTH * film.videoHeight) / film.videoWidth)));
  context.drawImage(film, 0, 0, canvas.width, canvas.height);
  return canvas;
}

/** A text as small as the original's picture of one shows it: its first lines on a page. */
function ofText(text: string): HTMLCanvasElement {
  const { canvas, context } = page();
  context.fillStyle = "black"; // check-colors: data — ink on the file's own page
  context.font = '7px "Courier New", monospace';
  text.slice(0, 20_000).split(/\r\n?|\n/).slice(0, Math.floor(HEIGHT / 8.4)).forEach((line, index) => context.fillText(line.replace(/\t/g, "    ").slice(0, 200), 10, 17 + index * 8.4));
  return canvas;
}

async function give(person: string, file: DriveFile, canvas: HTMLCanvasElement | null): Promise<void> {
  if (!canvas) return;
  const image = canvas.toDataURL("image/jpeg", 0.85).split(",")[1];
  if (image) await api.givePicture(file.id, image, person);
}

let line: Promise<void> = Promise.resolve();
/** In its turn, as who is signed in as it joins the line (asPerson.ts). */
const inLine = (work: (person: string) => Promise<void>) => {
  const person = personNow();
  line = line.then(() => work(person)).catch(() => undefined);
};

const lacks = (file: DriveFile) => !file.hasThumbnail && file.capabilities?.canEdit !== false && Number(file.size ?? 0) > 0;

/** Draws the picture of a file just uploaded from the file itself; then `given` is told. */
export function pictureOfUpload(source: File, made: DriveFile, given: () => void): void {
  if (!lacks(made)) return;
  const type = made.mimeType.split(";")[0];
  if (type === "application/pdf" && source.size <= PDF_MOST) {
    inLine(async (person) => {
      const { document, close } = await openPdf({ data: new Uint8Array(await source.arrayBuffer()) });
      try {
        await give(person, made, await ofPdf(document));
      } finally {
        close();
      }
      given();
    });
  } else if (type.startsWith("video/")) {
    inLine(async (person) => {
      const address = URL.createObjectURL(source);
      const film = document.createElement("video");
      try {
        await new Promise<void>((ready, failed) => {
          const late = window.setTimeout(() => failed(new Error("late")), FILM_WAIT);
          film.onloadeddata = () => (window.clearTimeout(late), ready());
          film.onerror = () => (window.clearTimeout(late), failed(new Error("not a film it plays")));
          film.muted = true;
          film.preload = "auto";
          film.src = address;
        });
        await give(person, made, ofFilm(film));
      } finally {
        film.removeAttribute("src");
        film.load();
        URL.revokeObjectURL(address);
      }
      given();
    });
  } else if (isText(type)) {
    inLine(async (person) => {
      await give(person, made, ofText(await source.slice(0, 20_000).text()));
      given();
    });
  } else drawUploaded(made);
}

/** Gives a file previewed the picture it lacks, from what the preview drew. */
export function pictureOfPreview(file: DriveFile, shown: { pdf: PdfDocument } | { film: HTMLVideoElement } | { text: string }): void {
  if (!lacks(file)) return;
  if ("text" in shown && !isText(file.mimeType.split(";")[0])) return;
  // Once for a file while the preview stays open on it.
  file.hasThumbnail = true;
  inLine(async (person) => give(person, file, "pdf" in shown ? await ofPdf(shown.pdf) : "film" in shown ? ofFilm(shown.film) : ofText(shown.text)));
}

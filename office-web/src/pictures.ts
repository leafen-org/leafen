// The small picture lists show of a file — its first page, slide or the top
// of its first sheet —, which the editor has drawn and gives the drive with
// the file, as Google's API takes one of a client that can draw what the
// drive can't (contentHints.thumbnail). New content leaves the one before it
// behind, so each time what was saved rests a moment another is given.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import type { FileChange } from "./filesWire.generated";
import { withFormulaFont } from "./formulaFont";

/** How wide the drive keeps a picture, and the most of a page's top it shows. */
export const pictureWidth = 560;
const tallest = 560;
/** How long a file rests after a save before its picture is drawn: long enough not to be in a person's way. */
const rest = 4_000;

/** The top of a picture, at the width the drive keeps. */
export async function topOf(source: CanvasImageSource & { width: number; height: number }): Promise<HTMLCanvasElement> {
  const canvas = document.createElement("canvas");
  canvas.width = pictureWidth;
  canvas.height = Math.min(tallest, Math.round((source.height * pictureWidth) / source.width));
  const context = canvas.getContext("2d")!;
  context.imageSmoothingQuality = "high";
  context.fillStyle = "white"; // check-colors: data — the file's own page
  context.fillRect(0, 0, canvas.width, canvas.height);
  context.drawImage(source, 0, 0, pictureWidth, (source.height * pictureWidth) / source.width);
  return canvas;
}

/** An image of these bytes, drawn. */
export async function drawnImage(address: string): Promise<HTMLImageElement> {
  const image = new Image();
  image.src = address;
  await image.decode();
  return image;
}

/** A page of a Hangul file, as rhwp draws it, as an image: with the font of its formulas in it, as it has none of the page's. */
export const drawnPage = async (svg: string) => drawnImage(`data:image/svg+xml;charset=utf-8,${encodeURIComponent(await withFormulaFont(svg))}`);

/** The picture of a Hangul file's page, which rhwp draws as SVG. */
export const pictureOfPage = async (svg: string) => topOf(await drawnPage(svg));

/** Gives the drive a file's picture: whether it took it. */
export async function givePicture(fileId: string, canvas: HTMLCanvasElement): Promise<boolean> {
  const image = canvas.toDataURL("image/jpeg", 0.85).split(",")[1];
  const thumbnail = { image: image.replace(/\+/gu, "-").replace(/\//gu, "_"), mimeType: "image/jpeg" };
  const response = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}?supportsAllDrives=true&fields=id`, {
    method: "PATCH", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ contentHints: { thumbnail } } satisfies FileChange),
  });
  return response.ok;
}

export type Pictures = {
  /** What was saved is in the drive: its picture is drawn once it rests. */
  saved: () => void;
  /** Draws none any more, the one still owed first. */
  stop: () => Promise<void>;
};

/** Those of a file no picture is given of. */
export const noPictures: Pictures = { saved: () => undefined, stop: async () => undefined };

/**
 * Does something of a file — `give` — once what was saved rests `wait` milliseconds, or as its tab goes out of sight;
 * `last` is whether what is owed as the file closes is still done.
 */
export function onceRested(wait: number, give: () => Promise<unknown>, last: boolean): Pictures {
  let timer = 0;
  let owed = false;
  const now = async () => {
    window.clearTimeout(timer);
    if (!owed) return;
    owed = false;
    await give().catch(() => undefined);
  };
  const hidden = () => document.visibilityState === "hidden" && void now();
  document.addEventListener("visibilitychange", hidden);
  return {
    saved() {
      owed = true;
      window.clearTimeout(timer);
      timer = window.setTimeout(() => void now(), wait);
    },
    async stop() {
      document.removeEventListener("visibilitychange", hidden);
      window.clearTimeout(timer);
      if (last) await now();
    },
  };
}

/**
 * Keeps the picture of the file `fileId` names now, `draw` drawing it; a picture that can't be drawn or given is left.
 * `pages` is what else is kept of it (pages.ts).
 */
export function keepPictures(fileId: () => string, draw: () => Promise<HTMLCanvasElement | null>, pages?: Pictures): Pictures {
  const pictures = onceRested(rest, async () => {
    const of = fileId();
    const canvas = await draw();
    if (canvas) await givePicture(of, canvas);
  }, true);
  return {
    saved: () => (pictures.saved(), pages?.saved()),
    stop: async () => void (await pages?.stop(), await pictures.stop()),
  };
}

// The pages of a file whose readers may see it and not take it: the drive
// draws them for such a reader, from a PDF made here, where someone who may
// edit the file has it open or sees it in the drive (PicturePage.tsx). The
// drive asks for them on the file (leafenPagesWanted) and keeps them for the
// version they were made of.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { pdfOfPictures, type PicturedPage } from "./picturePdf";
import type { SheetPages } from "./sheetPages";
import { drawnImage, onceRested, type Pictures } from "./pictures";
import type { HangulFile } from "./read";
import type { FileResource } from "./filesWire.generated";
import type { PagesGiven } from "./previewWire.generated";

/**
 * A Hangul file's pages are drawn at two pixels to a 96th of an inch, or fewer, down to three quarters, where that
 * many pages would be past what the drive takes (internal/pdfpages, BytesMost 64 MB): a long document is all there,
 * less sharp, rather than cut. Past that even at the plainest, it is cut where its pictures reach the budget, and the
 * drive is told how many pages it has (`cut`), which it says to its reader.
 */
const scales = [2, 1.75, 1.5, 1.25, 1, 0.75];
const bytesMost = 56 << 20;
const pagesMost = 5000;

/** A page of a Hangul file drawn at a scale, as a picture of that JPEG quality. */
async function pageOf(file: HangulFile, at: number, scale: number, quality: number, canvas: HTMLCanvasElement): Promise<PicturedPage> {
  const context = canvas.getContext("2d")!;
  const page = await drawnImage(`data:image/svg+xml;charset=utf-8,${encodeURIComponent(file.renderPageSvg(at))}`);
  canvas.width = Math.round(page.width * scale);
  canvas.height = Math.round(page.height * scale);
  context.fillStyle = "white"; // check-colors: data — the file's own page
  context.fillRect(0, 0, canvas.width, canvas.height);
  context.drawImage(page, 0, 0, canvas.width, canvas.height);
  const jpeg = await new Promise<Blob | null>((done) => canvas.toBlob(done, "image/jpeg", quality));
  if (!jpeg) throw new Error("the page couldn't be drawn");
  return { jpeg: new Uint8Array(await jpeg.arrayBuffer()), width: canvas.width, height: canvas.height };
}

/** A Hangul file's pages, each a picture: all of them, as sharp as the drive's size lets them be. */
export async function pagesOfHangul(file: HangulFile): Promise<Paged> {
  const canvas = document.createElement("canvas");
  const total = Math.min(file.pageCount(), pagesMost);
  // The sharpest way all of them fit, by what a few pages spread through the file come to drawn so.
  const sampled = [...new Set([0, Math.floor(total / 2), total - 1])].filter((at) => at >= 0);
  const ways = [...scales.map((scale) => ({ scale, quality: 0.82 })), { scale: scales.at(-1)!, quality: 0.6 }];
  let way = ways.at(-1)!;
  for (const one of ways) {
    const drawn = await Promise.all(sampled.map((at) => pageOf(file, at, one.scale, one.quality, canvas).then((page) => page.jpeg.length, () => 0)));
    const each = drawn.reduce((sum, bytes) => sum + bytes, 0) / Math.max(1, drawn.length);
    if (each * total * 1.1 <= bytesMost) {
      way = one;
      break;
    }
  }
  const pages: PicturedPage[] = [];
  let given = 0;
  for (let at = 0; at < total; at += 1) {
    const page = await pageOf(file, at, way.scale, way.quality, canvas);
    if (given + page.jpeg.length > bytesMost) break;
    pages.push(page);
    given += page.jpeg.length;
  }
  // The drive takes a document's whole count up to a hundred thousand pages.
  const all = Math.min(file.pageCount(), 100_000);
  return { pdf: pdfOfPictures(pages, way.scale), ...(pages.length < all ? { cut: { pages: all } } : {}) };
}

/**
 * A version's pages as a PDF, of a workbook which of them are each sheet's (sheetPages.ts), and where they stop
 * short of it, how many pages a document has or how many sheets a workbook.
 */
export type Paged = { pdf: Uint8Array } & PagesGiven & { sheets?: SheetPages[]; cut?: { pages: number } | { sheets: number } };

/** What a version's pages are sent as: the PDF alone, or after what they are of, which can be more than an address carries on its way. */
function bodyOf({ pdf, sheets, cut }: Paged): { type: string; body: Blob } {
  if (!sheets && !cut) return { type: "application/pdf", body: new Blob([pdf as BlobPart]) };
  const between = `leafen-${crypto.randomUUID()}`;
  return {
    type: `multipart/related; boundary=${between}`,
    body: new Blob([`--${between}\r\nContent-Type: application/json; charset=UTF-8\r\n\r\n${JSON.stringify({ sheets, cut })}\r\n--${between}\r\nContent-Type: application/pdf\r\n\r\n`,
      pdf as BlobPart, `\r\n--${between}--\r\n`]),
  };
}

/** The statuses that refuse pages for what they are: the drive's, and those of a proxy before it that takes no body as long. */
const never = [400, 413, 414, 431];

/**
 * Gives the drive a version's pages, or that none can be made of it (null): whether it took them. Pages
 * refused for what they are — past a size or a count of pages — it is told none can be made of that
 * version instead, so that it doesn't ask for them again.
 */
export async function givePages(fileId: string, revisionId: string, paged: Paged | null): Promise<boolean> {
  const put = ({ type, body }: { type: string; body: Blob }) =>
    fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}/preview/pages?revisionId=${encodeURIComponent(revisionId)}`, { method: "PUT", headers: { "Content-Type": type }, body });
  const none = { pdf: new Uint8Array() };
  const response = await put(bodyOf(paged ?? none));
  if (never.includes(response.status) && paged) await put(bodyOf(none));
  return response.ok;
}

/** What the drive says of a file's pages: whether they are wanted, and of which version. */
export async function pagesWanted(fileId: string): Promise<string | null> {
  const response = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}?supportsAllDrives=true&fields=headRevisionId,leafenPagesWanted`);
  if (!response.ok) return null;
  const file = (await response.json()) as Pick<FileResource, "headRevisionId" | "leafenPagesWanted">;
  return (file.leafenPagesWanted && file.headRevisionId) || null;
}

/** How long a file rests after a save before its pages are made: they take the editor a few seconds. */
const rest = 30_000;

/** Files whose pages are being made here: asked for again meanwhile, as the drive's changes may, they aren't made twice. */
const making = new Set<string>();

/** Gives the drive the open version's pages at once where it asks for them: a file opened by one who may edit it, or one the drive says wants them. */
export async function pagesIfWanted(fileId: string, make: () => Promise<Paged>): Promise<void> {
  if (making.has(fileId)) return;
  making.add(fileId);
  try {
    const revision = await pagesWanted(fileId);
    if (revision) await givePages(fileId, revision, await make());
  } finally {
    making.delete(fileId);
  }
}

/** Gives the drive the pages of the file `fileId` names now where it wants them, `make` making them in its editor; as the file closes, the drive's own page does. */
export function keepPages(fileId: () => string, make: () => Promise<Paged>): Pictures {
  return onceRested(rest, async () => {
    const of = fileId();
    const revision = await pagesWanted(of);
    if (revision) await givePages(of, revision, await make());
  }, false);
}

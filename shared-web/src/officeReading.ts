// A Word, Excel, PowerPoint or Hangul file drawn to read — not to edit — on
// any service's screens, with the office's one reading module: what the
// office's own screens and the drive's preview draw with (/office/read.js,
// office-web/src/read.ts), so what a file someone else sent may draw on a
// page of the server's own origin is judged in one place. Where its packages
// are for the person the server says (/office/engine/info); a page asks once,
// and again where one no longer answers, as after an update. The drive's
// preview reads the same module by its own way (drive-web files/editors.ts).
import type { EngineInfo } from "./engineWire.generated";
import { serviceAnswers } from "./serverServices";
import { fetchSignedIn } from "./signedInRequests";

/** A file's kind as the reading module draws it, and the package it is drawn with. */
export type OfficeReading = { pack: "office" | "hwp"; kind: "docx" | "xlsx" | "pptx" | "hwp" };

const word: OfficeReading = { pack: "office", kind: "docx" };
const sheet: OfficeReading = { pack: "office", kind: "xlsx" };
const deck: OfficeReading = { pack: "office", kind: "pptx" };
const hangul: OfficeReading = { pack: "hwp", kind: "hwp" };

const byType: Record<string, OfficeReading> = {
  "application/vnd.openxmlformats-officedocument.wordprocessingml.document": word,
  "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": sheet,
  "application/vnd.openxmlformats-officedocument.presentationml.presentation": deck,
  "application/x-hwp": hangul,
  "application/hwp+zip": hangul,
  "application/haansofthwp": hangul,
  "application/vnd.hancom.hwp": hangul,
  "application/vnd.hancom.hwpx": hangul,
};
/** The types of the files the office reads. */
export const OFFICE_READ_TYPES = Object.keys(byType);
const byEnding: Record<string, OfficeReading> = { docx: word, xlsx: sheet, pptx: deck, hwp: hangul, hwpx: hangul };

/** How large a file is drawn to read at most, on every service's screens: drawing needs all of it in the page, and
 * what it opens to some times over, so a larger one is downloaded, not drawn. */
export const OFFICE_DRAWN_MOST = 100 << 20;

/** How a file is read, by its type or else its name's ending; null for one the office doesn't read. */
export function officeReadingOf(name: string, mimetype: string): OfficeReading | null {
  const ending = name.includes(".") ? name.split(".").pop()!.toLowerCase() : "";
  return byType[mimetype.split(";")[0]!.trim().toLowerCase()] ?? byEnding[ending] ?? null;
}

type Reader = {
  readInLight: (base: string, kind: string, bytes: Uint8Array, name: string, language: string, root: HTMLElement, tabs: HTMLElement, options?: { password?: string }) => Promise<void>;
  readPages: (base: string, bytes: Uint8Array, root: HTMLElement, password?: string) => Promise<(() => void) | void>;
};

/** How long after the server couldn't say where a package is it is asked again. */
const ASK_AGAIN_MS = 5000;
const asked: Partial<Record<OfficeReading["pack"], Promise<string | null>>> = {};

/** Where a package's files are for the person, or null without it. */
function packBase(pack: OfficeReading["pack"]): Promise<string | null> {
  // A server with the office off has none, and nothing of the office's is asked for (serverServices.ts).
  const asking = (asked[pack] ??= serviceAnswers("office").then((office) => (office
    ? fetchSignedIn(`/office/engine/info?for=${pack}`) : Promise.resolve(Response.json({ available: false }))))
    .then((answer) => (answer.ok ? (answer.json() as Promise<EngineInfo>) : Promise.reject(new Error(`engine info: ${answer.status}`))))
    .then((info) => (info.available && info.base ? info.base : null))
    .catch(() => {
      window.setTimeout(() => asked[pack] === asking && delete asked[pack], ASK_AGAIN_MS);
      return null;
    }));
  return asking;
}

/** The module as it is for a package's address, which names its files by their version. */
const readModule = (base: string) => import(/* @vite-ignore */ new URL(`/office/read.js?for=${base.split("/")[3]}`, window.location.origin).href) as Promise<Reader>;

/**
 * Draws a file to read into root — a workbook's sheets named in tabs — and
 * answers what lets the drawing go, or null where the server has no package
 * for the person. A page open since before the server was updated asks again
 * where the package is when the one it knew no longer answers. One kept shut
 * by a password is drawn by the one given, and fails saying why (shutBy).
 */
export async function drawOfficeFile(reading: OfficeReading, bytes: Uint8Array, name: string, language: string,
  root: HTMLElement, tabs: HTMLElement, password?: string): Promise<(() => void) | null> {
  const ending = reading.kind === "hwp" ? "" : `.${reading.kind}`;
  const named = !ending || name.toLowerCase().endsWith(ending) ? name : `${name}${ending}`;
  const draw = async (base: string) => {
    const reader = await readModule(base);
    if (reading.pack === "hwp") {
      root.classList.add("hwp-pages");
      return (await reader.readPages(base, bytes, root, password)) ?? (() => undefined);
    }
    await reader.readInLight(base, reading.kind, bytes, named, language, root, tabs, { password });
    return () => undefined;
  };
  const before = await packBase(reading.pack);
  if (!before) return null;
  try {
    return await draw(before);
  } catch (failure) {
    delete asked[reading.pack];
    const now = await packBase(reading.pack);
    if (!now || now === before) throw failure;
    return draw(now);
  }
}

/**
 * Why a file kept shut by a password wasn't drawn (office-web read.ts
 * FileShut): it is asked for, the one given isn't its own, it is shut in a
 * way that isn't known here, or it is a Hangul file saved for distribution
 * that no password opens; null for a failure that is another's.
 */
export function shutBy(failure: unknown): "asked" | "wrong" | "unknown" | "distribution" | null {
  const why = (failure as { why?: unknown } | null)?.why;
  return why === "asked" || why === "wrong" || why === "unknown" || why === "distribution" ? why : null;
}

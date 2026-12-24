// The office's editors from the drive: which files they edit, where a file's
// editor is, and whether this server has them. The editors' pages are the
// office's own screens, not the drive's; the drive only links to them.
import { openPlace } from "../shell/openPlace";
import { useEffect, useState } from "react";
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { serviceAnswers, useServiceAnswers } from "@leafen/shared-web/serverServices";
import { windowGoesItself } from "@leafen/shared-web/appWindow";
import type { DriveFile } from "../api";
import type { EngineInfo } from "../engineWire.generated";
import type { t } from "../i18n";
import { forgetInstalledApps, knowInstalledApps, onInstalledApps } from "./apps";
import { forgetOutsideEditors, knowOutsideEditors } from "./outside";

export type OfficeKind = "document" | "spreadsheets" | "presentation" | "hwp";
/** The packages the office's editors come in: Word, Excel and PowerPoint's, and Hangul's. */
export type Pack = "office" | "hwp";

/** `makes`: the type a new file of the kind is of, where that isn't the first of those it opens. */
export const kinds: Record<OfficeKind, { mimeTypes: string[]; makes?: string; ext: string; untitled: Parameters<typeof t>[0]; pack: Pack }> = {
  document: { mimeTypes: ["application/vnd.openxmlformats-officedocument.wordprocessingml.document"], ext: "docx", untitled: "new.untitledDocument", pack: "office" },
  spreadsheets: { mimeTypes: ["application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"], ext: "xlsx", untitled: "new.untitledSpreadsheet", pack: "office" },
  presentation: {
    mimeTypes: ["application/vnd.openxmlformats-officedocument.presentationml.presentation"], ext: "pptx", untitled: "new.untitledPresentation", pack: "office",
  },
  hwp: {
    mimeTypes: ["application/x-hwp", "application/hwp+zip", "application/haansofthwp", "application/vnd.hancom.hwp", "application/vnd.hancom.hwpx"],
    makes: "application/hwp+zip", ext: "hwpx", untitled: "new.untitledHangul", pack: "hwp",
  },
};

/** The editor a file opens in, by its type, or null for a file no editor edits. */
export function editorKind(mimeType: string): OfficeKind | null {
  return (Object.keys(kinds) as OfficeKind[]).find((kind) => kinds[kind].mimeTypes.includes(mimeType)) ?? null;
}

/** The types of the files the editors open. */
export const editorTypes = (): string[] => Object.values(kinds).flatMap((kind) => kind.mimeTypes);

/** The package a kind's editor comes in. */
export const packOf = (kind: OfficeKind): Pack => kinds[kind].pack;

/** A file's editor's address, or null. */
export function editorAddress(file: DriveFile): string | null {
  const kind = editorKind(file.mimeType);
  return kind ? `/office/${kind}/d/${encodeURIComponent(file.id)}/edit` : null;
}

/** What "Open with" calls the editors every kind opens in, Hangul's as Word's: the office, by its name. */
export const editorName: Parameters<typeof t>[0] = "menu.officeEditor";

const checked: Partial<Record<Pack, Promise<string | null>>> = {};
/** Whether the server has the office off, once asked (packBase): its editors are named nowhere then, "Open with" included. */
let officeOff = false;
export const officeIsOff = (): boolean => officeOff;
/** The same for a screen, drawn again as it is known. */
export function useOfficeOff(): boolean {
  const answers = useServiceAnswers("office");
  return officeOff || !answers;
}
const known: Record<Pack, boolean> = { office: false, hwp: false };

/** Forgets what was asked about the editors: the addresses the server gives a package are the person's. */
export function forgetEditors(): void {
  for (const pack of Object.keys(checked) as Pack[]) delete checked[pack];
  known.office = known.hwp = false;
  forgetOutsideEditors();
  forgetInstalledApps();
}

/** The file read with no one signed in, whose link has the server give the packages it is drawn with; "" for a person's own. */
let linked = "";

/** Has the packages asked for by a file anyone with its link may open, for a screen with no one signed in (link/). */
export function readWithLink(id: string): void {
  if (linked === id) return;
  linked = id;
  forgetEditors();
}

/** How long after the server couldn't say where a package is, as while it starts anew, it is asked again. */
const ASK_AGAIN_MS = 5000;

/** Where a package's files are for the person, or null without it: asked once a page, and again while the server couldn't say. */
function packBase(pack: Pack): Promise<string | null> {
  // A server with the office off has none of its editors, and nothing of its is asked for (serverServices.ts).
  const asked = (checked[pack] ??= serviceAnswers("office").then((office) => ((officeOff = !office) === false
    ? fetchSignedIn(`/office/engine/info?for=${pack}${linked && !loadSession() ? `&file=${encodeURIComponent(linked)}` : ""}`)
    : Promise.resolve(Response.json({ available: false }))))
    .then((response) => (response.ok ? (response.json() as Promise<EngineInfo>) : Promise.reject(new Error(`engine info: ${response.status}`))))
    .then((info) => ((known[pack] = info.available && Boolean(info.base)) ? (info.base ?? null) : null))
    .catch(() => {
      window.setTimeout(() => checked[pack] === asked && delete checked[pack], ASK_AGAIN_MS);
      return null;
    }));
  return asked;
}

/** Asks, once a page, whether the server has each of the editors for the person, which there are outside Leafen, and which apps installed on the server open files. */
export function editorsAvailable(): Promise<boolean[]> {
  void knowOutsideEditors();
  void knowInstalledApps();
  return Promise.all((["office", "hwp"] as Pack[]).map((pack) => packBase(pack).then(Boolean)));
}

/** Draws a screen that offers what opens a file again as it is known: the editors, those outside Leafen, the apps installed. */
export function useOpeners(): void {
  const [, told] = useState(0);
  useEffect(() => {
    let live = true;
    const again = () => live && told((times) => times + 1);
    const stop = onInstalledApps(again);
    void Promise.all([editorsAvailable(), knowOutsideEditors(), knowInstalledApps()]).then(again);
    return () => {
      live = false;
      stop();
    };
  }, []);
}

/** Whether a kind's editor is known to be there: false until the answer comes. */
export function editorKnown(kind: OfficeKind | null): boolean {
  if (!kind) return false;
  void packBase(kinds[kind].pack);
  return known[kinds[kind].pack];
}

/** Whether a file opens in its editor: the editor is there, and the person may have the file's content, which the editor takes whole. */
export const opensInEditor = (file: DriveFile): boolean => file.capabilities?.canDownload !== false && editorKnown(editorKind(file.mimeType));

/** Whether a kind's editor is there, false until known. */
export function useEditor(kind: OfficeKind | null): boolean {
  const [available, setAvailable] = useState(false);
  useEffect(() => {
    let live = true;
    if (kind) void packBase(kinds[kind].pack).then((base) => live && setAvailable(Boolean(base)));
    else setAvailable(false);
    return () => {
      live = false;
    };
  }, [kind]);
  return available;
}

/** Opens a file's editor in a new tab. */
export function openEditor(file: DriveFile): void {
  const address = editorAddress(file);
  if (address) openPlace(address);
}

// Reading a file is the office's one reading module (/office/read.js — its
// read.ts), which the editors' pages read with too: what a file someone else
// uploaded may draw on the server's own pages is judged in one place.
type Reader = {
  readInLight: (base: string, kind: string, bytes: Uint8Array, name: string, language: string, root: HTMLElement, tabs: HTMLElement,
    options?: { fileId?: string; password?: string }) => Promise<void>;
  readPages: (base: string, bytes: Uint8Array, root: HTMLElement, password?: string) => Promise<void>;
  readAhead: (base: string, language: string, kinds?: string[], leaves?: boolean) => void;
};
/** The module for a package as it is at its address: it names the package's files by their version, so another package's page gets it anew. */
const readModule = (base: string) => import(/* @vite-ignore */ new URL(`/office/read.js?for=${base.split("/")[3]}`, window.location.origin).href) as Promise<Reader>;

/**
 * Reads with a package's files, or answers false without the package. A page
 * open since before the server was updated knows where they were: where they
 * no longer answer, where they are is asked again, and read from there.
 */
async function withPack(pack: Pack, read: (base: string, reader: Reader) => Promise<void>): Promise<boolean> {
  const before = await packBase(pack);
  if (!before) return false;
  try {
    await read(before, await readModule(before));
  } catch (error) {
    delete checked[pack];
    const now = await packBase(pack);
    if (!now || now === before) throw error;
    await read(now, await readModule(now));
  }
  return true;
}

/**
 * Has the editors read ahead of the first file opened, once the drive has
 * been shown a while: the fonts most files in a language need and the
 * engines, Word's first, and the Hangul editor's engine (the office's read.ts).
 */
export async function readFontsAhead(language: string): Promise<void> {
  const [office, hangul] = await Promise.all([packBase("office"), packBase("hwp")]);
  if (office) (await readModule(office)).readAhead(office, language, undefined, windowGoesItself());
  if (hangul) (await readModule(hangul)).readAhead(hangul, language, ["hwp"], windowGoesItself());
}

/**
 * Draws a Word, Excel or PowerPoint file to read in the preview with the
 * editors' package's light view, the one their pages read with; false where
 * there is no package or the file isn't one of its kinds. One kept shut by a
 * password is by the one given, and fails saying why.
 */
export async function drawLight(file: DriveFile, bytes: Uint8Array, root: HTMLElement, tabs: HTMLElement, password?: string): Promise<boolean> {
  const kind = editorKind(file.mimeType);
  if (!kind || kinds[kind].pack !== "office") return false;
  const ext = kinds[kind].ext;
  const name = file.name.toLowerCase().endsWith(`.${ext}`) ? file.name : `${file.name}.${ext}`;
  // A workbook in the locale the drive keeps with it, as the office's editor opens it.
  return withPack("office", (base, reader) => reader.readInLight(base, ext, bytes, name, document.documentElement.lang, root, tabs, { fileId: file.id, password }));
}

/**
 * Draws a Hangul file's pages to read in the preview with rhwp's core from
 * the Hangul Documents app, as they come near; false without the app. One
 * kept shut by a password is by the one given, and fails saying why.
 */
export async function drawHangul(bytes: Uint8Array, root: HTMLElement, password?: string): Promise<boolean> {
  return withPack("hwp", (base, reader) => {
    root.classList.add("hwp-pages");
    return reader.readPages(base, bytes, root, password);
  });
}

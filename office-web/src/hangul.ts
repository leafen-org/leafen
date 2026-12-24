// The Hangul editor: rhwp's studio from the server's built-in Hangul
// Documents app, the documents' own, in a frame with no origin of its own as
// their app runs it, talked to through rhwp's editor bridge; and rhwp's core
// to read a file's pages where it isn't edited. The studio's and rhwp's code
// are the app's, never changed here.
import { mendQuietFiles, openPageAgainWhole } from "@leafen/shared-web/packageFiles";

import { openStudioFrame } from "./hangulFrame";
import { RHWP_VERSION as VERSION, vendor } from "./read";
/** How long nothing may come of a studio that doesn't answer: not while its engine still comes, on a slow line. */
const STUDIO_WAIT_MS = 30_000;
/** How long a studio says nothing at all before its files are looked at for one cut short. */
const STUDIO_SILENT_MS = 5_000;

export type Studio = {
  element: HTMLIFrameElement;
  loadFile: (buffer: ArrayBuffer, name: string) => Promise<unknown>;
  exportHwpx: () => Promise<Uint8Array>;
  exportHwp: () => Promise<Uint8Array>;
  /** What the file is kept shut by, and the file written shut by a password as it is at that change. */
  getSaveProtectionState: () => Promise<{ documentEpoch: number; changeSeq: number }>;
  exportPasswordProtectedDocument: (request: {
    schemaVersion: 1; format: "hwp" | "hwpx"; password: string; expectedDocumentEpoch: number; expectedChangeSeq: number;
  }) => Promise<{ bytes: Uint8Array }>;
  exportHwpVerify: () => Promise<{ recovered?: boolean; pageCountBefore?: number; pageCountAfter?: number }>;
  getDocumentState: () => Promise<{ changeSeq?: number }>;
  notifySaved: (name?: string) => Promise<unknown>;
  /** A page as SVG, counted from 0. */
  getPageSvg: (page: number) => Promise<string>;
  /** How many pages the studio lays the file out on. */
  pageCount: () => Promise<number>;
  /** The studio's own commands, as its menus run them (its automation surface): the page's menus run them by these. */
  commands: {
    list: () => Promise<{ id: string; label: string; enabled: boolean }[]>;
    execute: (id: string, params?: object, options?: { allowDialog?: boolean }) => Promise<{ ok: boolean; reason?: string }>;
  };
  /** Shows or hides the studio's own menu bar, toolboxes and status bar; its commands and keys stay. */
  chrome: { set: (shown: { menu?: boolean; toolbar?: boolean; statusbar?: boolean }) => Promise<unknown> };
};

// Where the Hangul Documents app's files are (packages.ts).
export { hangulBase } from "./packages";

/**
 * Opens the studio (startStudio). Where it fails by a file this browser kept
 * cut short — the page reads the studio's files for its frame
 * (hangulFrame.ts) —, that is fetched anew and the page opens the file again
 * by itself: no one could write in it yet. The studio starts without its
 * engine, which fails only as it opens the file: that is the same. Those of
 * its files that fail nowhere, cut short (its style, its fonts, its
 * pictures), are measured once the file is open, and come whole the next
 * time.
 */
export async function openStudio(base: string, host: HTMLElement, language: string, come?: (bytes: number) => void): Promise<Studio> {
  let opened = false;
  const mend = () => openPageAgainWhole(base, { opened: () => opened });
  const silent = window.setTimeout(() => void mend(), STUDIO_SILENT_MS);
  try {
    const studio = await startStudio(base, host, language, (bytes) => (window.clearTimeout(silent), come?.(bytes)));
    opened = true;
    const load = studio.loadFile.bind(studio);
    studio.loadFile = async (buffer, name) => {
      const loaded = await load(buffer, name).catch(async (error: unknown) => {
        await openPageAgainWhole(base);
        throw error;
      });
      const idle = window.requestIdleCallback ?? ((then: () => void) => window.setTimeout(then, 1_000));
      idle(() => void mendQuietFiles(base, (path) => path.startsWith(`${base}vendor/rhwp-studio-${VERSION}/`)), { timeout: 5_000 });
      return loaded;
    };
    return studio;
  } catch (error) {
    await mend();
    throw error;
  } finally {
    window.clearTimeout(silent);
  }
}

/**
 * Opens the studio in host, in its embed profile — the page holds the one
 * file, so it opens, makes or takes in no other one its Save would write
 * over the file — with no origin of its own: its bridge takes the handshake
 * from any origin, and everything after travels on the handshake's ports.
 * `come` hears how many bytes of its engine have come while they do.
 */
async function startStudio(base: string, host: HTMLElement, language: string, come: (bytes: number) => void): Promise<Studio> {
  const { RhwpEditor } = (await import(/* @vite-ignore */ vendor(base, `rhwp-editor-${VERSION}/index.js`))) as {
    RhwpEditor: new (frame: HTMLIFrameElement, transport: unknown) => Studio & { _waitReady: () => Promise<void> };
  };
  const { EditorTransport } = (await import(/* @vite-ignore */ vendor(base, `rhwp-editor-${VERSION}/transport.js`))) as {
    EditorTransport: new (frame: HTMLIFrameElement, address: string, options: object) => { _targetOrigin: string; connect: () => Promise<void>; destroy: () => void };
  };
  const address = new URL(vendor(base, `rhwp-studio-${VERSION}/index.html`));
  address.searchParams.set("renderer", "canvas2d");
  address.searchParams.set("chrome", "embed");
  address.searchParams.set("lang", language.toLowerCase().startsWith("ko") ? "ko" : "en");
  const frame = document.createElement("iframe");
  frame.setAttribute("sandbox", "allow-scripts allow-forms");
  frame.className = "studio";
  // Leafen's own editor, which the keys go to as it says (keysBack.ts).
  frame.dataset.ownFrame = "";
  frame.allow = "clipboard-read; clipboard-write";
  host.append(frame);
  await openStudioFrame(frame, address);
  const transport = new EditorTransport(frame, address.href, {});
  transport._targetOrigin = "*";
  let timer = 0;
  let fail: (error: Error) => void = () => undefined;
  const late = new Promise<never>((_, reject) => (fail = reject));
  const wait = () => {
    window.clearTimeout(timer);
    timer = window.setTimeout(() => fail(new Error("the editor didn't start in time")), STUDIO_WAIT_MS);
  };
  const coming = (event: MessageEvent) => {
    const told = event.data as { leafenStudio?: string; bytes?: number } | null;
    if (event.source !== frame.contentWindow || told?.leafenStudio !== "coming") return;
    wait();
    come(told.bytes ?? 0);
  };
  window.addEventListener("message", coming);
  wait();
  try {
    return await Promise.race([
      (async () => {
        await transport.connect();
        const editor = new RhwpEditor(frame, transport);
        await editor._waitReady();
        return editor;
      })(),
      late,
    ]);
  } catch (error) {
    transport.destroy();
    frame.remove();
    throw error;
  } finally {
    window.clearTimeout(timer);
    window.removeEventListener("message", coming);
  }
}

/** An HWPX file starts as a zip does; an HWP doesn't. */
export const isHwpx = (bytes: Uint8Array) => bytes[0] === 0x50 && bytes[1] === 0x4b;

/**
 * What a save writes: an HWPX file as HWPX; an HWP as HWP only when rhwp
 * reads its own writing back whole, else as HWPX, which `asHwpx` says. One
 * opened by a password is shut by it again.
 */
export async function savedBytes(studio: Studio, hwpx: boolean, password?: string): Promise<{ bytes: Uint8Array; asHwpx: boolean }> {
  const as = (format: "hwp" | "hwpx") => (password !== undefined ? shutAgain(studio, format, password) : format === "hwpx" ? studio.exportHwpx() : studio.exportHwp());
  if (hwpx) return { bytes: await as("hwpx"), asHwpx: false };
  const verify = await studio.exportHwpVerify().catch(() => null);
  if (verify?.recovered && verify.pageCountBefore === verify.pageCountAfter) return { bytes: await as("hwp"), asHwpx: false };
  return { bytes: await as("hwpx"), asHwpx: true };
}

/** The file shut by its password: at the change it is at, asked again where another was made meanwhile. */
async function shutAgain(studio: Studio, format: "hwp" | "hwpx", password: string): Promise<Uint8Array> {
  for (let tries = 0; ; tries += 1) {
    const { documentEpoch, changeSeq } = await studio.getSaveProtectionState();
    try {
      return (await studio.exportPasswordProtectedDocument({ schemaVersion: 1, format, password, expectedDocumentEpoch: documentEpoch, expectedChangeSeq: changeSeq })).bytes;
    } catch (error) {
      if (tries >= 9 || (error as { code?: string } | null)?.code !== "STALE_SAVE_REVISION") throw error;
    }
  }
}

/** Tells the studio the password of the file it is given next, which its own window, under the pages, would wait for. */
export const tellPassword = (studio: Studio, password: string | null): void =>
  studio.element.contentWindow?.postMessage({ leafenStudio: "password", password }, "*");

// Reading a file's pages is the one reading module's (read.ts).
export { readPages } from "./read";

/** Prints the pages the studio laid out, each an image on a sheet of its size. */
export function printPages(pages: { svg: string; width: number; height: number }[], title: string): void {
  const frame = document.createElement("iframe");
  frame.style.cssText = "position: fixed; width: 0; height: 0; border: 0; visibility: hidden;";
  document.body.append(frame);
  const doc = frame.contentDocument!;
  doc.title = title;
  const style = doc.createElement("style");
  style.textContent = pages
    .map((page, at) => `@page p${at} { size: ${page.width}mm ${page.height}mm; margin: 0; } .p${at} { page: p${at}; width: ${page.width}mm; height: ${page.height}mm; }`)
    .join("\n") + "\nbody { margin: 0; } img { display: block; width: 100%; height: 100%; } div { break-after: page; }";
  doc.head.append(style);
  pages.forEach((page, at) => {
    const sheet = doc.createElement("div");
    sheet.className = `p${at}`;
    const image = doc.createElement("img");
    image.src = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(page.svg)}`;
    sheet.append(image);
    doc.body.append(sheet);
  });
  const images = [...doc.images].map((image) => image.decode().catch(() => undefined));
  void Promise.all(images).then(() => {
    frame.contentWindow?.print();
    window.setTimeout(() => frame.remove(), 60_000);
  });
}

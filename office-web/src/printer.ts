// Prints a file that is only read here as its editors print it: by the
// editor's engine, open on the file as it is read, in a frame out of sight
// (PrintPage.tsx). The engine is a page of its own there: started in this
// one, it would answer the keys and take the clipboard of who reads.
import type { Coming, Opened, Printed, PrintFrame } from "./PrintPage";
import type { HomeKind } from "./kinds";
import { ownLocale } from "./menus/sheetLocale";

export type Printer = Opened & {
  /** Takes the engine, and what was done to the file in it, away. */
  close: () => void;
};

/** How long the frame's page has to come. */
const comesWithin = 60_000;

/** Opens the file in an engine; fails where this browser or this server can't. */
export async function openPrinter(home: HomeKind, fileId: string, file: Printed, coming: Coming, closed: AbortSignal,
  made?: (name: string, bytes: Uint8Array) => void): Promise<Printer> {
  const frame = document.createElement("iframe");
  frame.src = `/office/${home}/d/${encodeURIComponent(fileId)}/print`;
  frame.title = "";
  frame.tabIndex = -1;
  frame.inert = true;
  frame.setAttribute("aria-hidden", "true");
  // Out of sight, not undisplayed: an engine answers as it draws, and what isn't displayed isn't drawn.
  frame.style.cssText = "position: fixed; left: -2000px; top: 0; width: 1000px; height: 700px; border: 0; visibility: hidden;";
  const close = () => frame.remove();
  closed.addEventListener("abort", close, { once: true });
  try {
    await new Promise<void>((there, fail) => {
      const end = (done: () => void) => {
        window.clearTimeout(late);
        window.removeEventListener("message", hear);
        done();
      };
      const hear = (event: MessageEvent) => {
        const said = event.data as { leafenOffice?: string; fileId?: string } | null;
        if (event.origin === window.location.origin && event.source === frame.contentWindow && said?.leafenOffice === "prints" && said.fileId === fileId) end(there);
      };
      const none = () => fail(new Error("the editor didn't start"));
      const late = window.setTimeout(() => end(none), comesWithin);
      closed.addEventListener("abort", () => end(none), { once: true });
      window.addEventListener("message", hear);
      document.body.append(frame);
    });
    // What the engine makes is copied into this page's own bytes, as the PDF is, so that it stays once the frame has gone.
    const opened = await (frame.contentWindow as PrintFrame).leafenPrints!({ ...file, locale: ownLocale() || "none" }, coming, made && ((name, bytes) => made(name, new Uint8Array(new Uint8Array(bytes)))));
    // The bytes are this page's own, so that they stay once the frame has gone.
    return { control: opened.control, pdf: async (what) => new Uint8Array(await opened.pdf(what)), close };
  } catch (error) {
    close();
    throw error;
  }
}

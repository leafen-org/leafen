// A Word, Excel or PowerPoint file drawn to read where the server has the
// office off: by the pages' own preview, which needs nothing of the office's
// (/api/leafen/v1/document-preview/, internal/app/documentpreview). It draws
// the bytes handed to it in a frame with no origin of its own, so what a file
// someone else uploaded may do is held there, and scrolls, and asks for a
// password, by itself. A Hangul file has no such preview: its reading is the
// office's alone (officeReading.ts).
import { frameLinks } from "./frameLinks";
import { LEADS_OUT } from "./linkOut";
import { officeReadingWords } from "./officeReadingWords";

const PREVIEW_PATH = "/api/leafen/v1/document-preview/index.html";
const SAID = "leafen:document-preview";

/** The kinds the pages' preview draws. */
export type FramedKind = "docx" | "xlsx" | "pptx";

/** What a file kept shut by a password is asked for with, in the service's own words. */
export type ShutWords = { sealedTitle: string; sealedBody: string; sealedWrong: string; sealedPassword: string; sealedOpen: string };

/**
 * Draws a file into `place`, which the frame fills, and answers what takes it
 * away. `onDone` hears how it went: "shown"; "shut", kept shut in a way that
 * isn't known here; or "failed". Escape pressed in the frame, whose keys the
 * screen around it doesn't hear, is `onEscape`'s. The file's links are followed
 * here (frameLinks.ts).
 */
export function drawInPreviewFrame(place: HTMLElement, file: { kind: FramedKind; name: string; bytes: Uint8Array }, how: {
  title: string; language: string; dark: boolean; words: ShutWords; /** How wide a page stands where the frame has the room. */ width: number;
  onDone: (state: "shown" | "shut" | "failed") => void; onEscape: () => void;
}): () => void {
  const frame = document.createElement("iframe");
  frame.setAttribute("sandbox", "allow-scripts");
  frame.referrerPolicy = "no-referrer";
  frame.title = how.title;
  frame.style.cssText = "display:block;flex:1;width:100%;height:100%;border:0";
  frame.src = PREVIEW_PATH;
  const words = officeReadingWords(how.language);
  // The bytes are handed over, not copied: the frame keeps the one copy.
  const data = file.bytes.byteOffset === 0 && file.bytes.byteLength === file.bytes.buffer.byteLength ? file.bytes.buffer : file.bytes.slice().buffer;
  const links = frameLinks(() => frame, how.language);
  const hear = (event: MessageEvent) => {
    if (event.source !== frame.contentWindow) return;
    const said = typeof event.data?.type === "string" ? (event.data.type as string) : "";
    if (said && links.hear(event.data)) return;
    if (said === `${SAID}:ready`) {
      void words.then((own) => frame.contentWindow?.postMessage({ type: SAID, ext: file.kind, data, name: file.name, language: how.language,
        theme: how.dark ? "dark" : "light", width: how.width, links: LEADS_OUT, words: { ...own, ...how.words } }, "*", [data as ArrayBuffer]));
    } else if (said === `${SAID}:shown` || said === `${SAID}:shut` || said === `${SAID}:failed`) how.onDone(said.slice(SAID.length + 1) as "shown" | "shut" | "failed");
    else if (said === `${SAID}:escape` && !links.escape()) how.onEscape();
  };
  window.addEventListener("message", hear);
  place.replaceChildren(frame);
  return () => {
    window.removeEventListener("message", hear);
    links.stop();
    frame.remove();
  };
}

/** Escape pressed in a frame, as pressed on the screen around it, whose own keys then do what they do with it. */
export const escapeHere = (): void => void window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape", bubbles: true, cancelable: true }));

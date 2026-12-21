// What the drive has the office do with a file in a frame out of sight: draw
// its first page (/office/<kind>/d/<file>/picture) or all of them (…/pages),
// or send what was changed in it without the server (…/send). The office's
// page says when it is done, and the frame goes. One at a time.
import type { DriveFile } from "../api";
import { personNow } from "../asPerson";
import { editorKind } from "./editors";

export type OfficeSaid = { leafenOffice: string; fileId: string; given?: boolean; how?: "saved" | "copied" | "failed" };

type Act = "picture" | "pages" | "send";
const words: Record<Act, string> = { picture: "pictured", pages: "paged", send: "sent" };
let last: Promise<unknown> = Promise.resolve();

/**
 * Opens the office's page for a file and an act; what it said, or null where it said nothing for `wait` milliseconds, or
 * where someone else signed in meanwhile: the page goes by whoever is signed in, and does it for who asked alone.
 */
export function askOffice(file: Pick<DriveFile, "id" | "mimeType">, act: Act, wait: number): Promise<OfficeSaid | null> {
  const person = personNow();
  const asked = last.then(() => (person === personNow() ? frameFor(person, file, act, wait) : null));
  last = asked.catch(() => undefined);
  return asked;
}

function frameFor(person: string, file: Pick<DriveFile, "id" | "mimeType">, act: Act, wait: number): Promise<OfficeSaid | null> {
  const word = words[act];
  return new Promise((done) => {
    const frame = document.createElement("iframe");
    frame.src = `/office/${editorKind(file.mimeType)}/d/${encodeURIComponent(file.id)}/${act}`;
    frame.title = "";
    frame.tabIndex = -1;
    frame.inert = true;
    frame.setAttribute("aria-hidden", "true");
    // Out of sight, not undisplayed: what isn't displayed isn't drawn.
    frame.style.cssText = "position:fixed;left:-2000px;top:0;width:1000px;height:700px;border:0;visibility:hidden";
    const end = (said: OfficeSaid | null) => {
      window.clearTimeout(late);
      window.removeEventListener("message", hear);
      window.removeEventListener("storage", changed);
      frame.remove();
      done(said);
    };
    const hear = (event: MessageEvent) => {
      if (event.origin !== window.location.origin || event.source !== frame.contentWindow) return;
      const said = event.data as OfficeSaid | null;
      if (said?.leafenOffice === word && said.fileId === file.id) end(said);
    };
    const changed = () => person !== personNow() && end(null);
    const late = window.setTimeout(() => end(null), wait);
    window.addEventListener("storage", changed);
    window.addEventListener("message", hear);
    document.body.append(frame);
  });
}

// A window of the drive's over an app's screen: the person chooses files of
// their drive for the app, or a folder of it for a file of the app's. The drive
// draws it itself (drive-web's views/Framed.tsx) in a frame that fills the
// window, and tells this page alone what was chosen; the app hears only of what
// comes of it.
import { serverPath } from "@leafen/shared-web/serverOrigin";
import type { Asker } from "./appFiles";
import { openWindow, windowBusy } from "./appWindow";
import { element } from "./parts";
import { currentTheme } from "./theme";
import { wordsIn } from "./words";

/** The one page of the drive's this page may frame (screen.ts keepFrameTo). */
export const drivePicker = "/drive/file/d/pick/view";

/** Something of the drive's, chosen. */
export type Chosen = { id: string; name: string };

type Said = { leafenDrive?: string; shown?: boolean; closed?: boolean; folder?: Chosen; files?: Chosen[] };

/**
 * Opens the drive's window for a dialog of its, and answers what was chosen,
 * null where it was closed. `asked` says the app asks for it, rather than a
 * window of this page's that stood till now.
 */
async function choose(by: Asker, dialog: Record<string, string>, asked: boolean): Promise<Said | null> {
  let came: Said | null = null;
  const text = wordsIn(by.language, "send");
  const frame = element("iframe", undefined, "unseen");
  frame.title = text.fromDrive;
  frame.src = serverPath(`${drivePicker}?${new URLSearchParams({ framed: "1", theme: currentTheme(), ...dialog })}`);
  const origin = new URL(frame.src).origin;
  const waits = element("p", wordsIn(by.language, "main").opening, "muted");
  waits.setAttribute("role", "status");
  const back = by.roomFor?.();
  await openWindow({ asked, language: by.language, label: text.fromDrive, name: { drive: "window" }, first: () => frame, draw: (over) => {
    const heard = (event: MessageEvent) => {
      const said = event.data as Said | null;
      if (event.source !== frame.contentWindow || event.origin !== origin || said?.leafenDrive !== "framed") return;
      if (said.shown) {
        waits.remove();
        frame.classList.remove("unseen");
        frame.focus();
      }
      if (said.folder || said.files) came = said;
      // Closed with nothing chosen, it was let be: an app that asks again and again brings no other by it.
      if (said.closed) over.close(came !== null);
    };
    window.addEventListener("message", heard);
    over.card.addEventListener("close", () => window.removeEventListener("message", heard));
    over.card.classList.add("drive-window");
    over.card.append(waits, frame);
  } });
  back?.();
  return came;
}

/** Has the person choose a folder of their drive to keep a file of the app's in. */
export async function chooseFolder(by: Asker): Promise<Chosen | null> {
  return (await windowBusy()) ? null : (await choose(by, { dialog: "folder", for: "save" }, true))?.folder ?? null;
}

/** Has the person choose up to `most` files of their drive. */
export async function chooseFiles(by: Asker, most: number): Promise<Chosen[] | null> {
  return (await choose(by, { dialog: "file", most: String(most) }, false))?.files ?? null;
}

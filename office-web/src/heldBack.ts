// What whoever made a Hangul file holds back of it, saving it for distribution
// (shared-web hangulShut.js hangulHeld), held back wherever its pages are drawn
// to read — the office's page and version history, the drive's preview and the
// messenger's, which all draw with the one reading module (read.ts): copying,
// its words are there to be found and read out and not picked or copied, nor
// printed as words, which a PDF would keep; printing, its pages stay off the
// paper, whoever prints. No editor opens such a file (heldReading.ts), as what
// one saves of it holds nothing back.
import { hangulHeld, type HangulHeld } from "@leafen/shared-web/hangulShut";

const watched = new WeakSet<HTMLElement>();

/** Holds back in `root`, where pages are drawn, what is held back of any of the files they are of: nothing, for files that hold nothing back. */
export function holdBack(root: HTMLElement, ...files: Uint8Array[]): void {
  const all = files.map(hangulHeld);
  const held = (["copying", "printing"] as const).filter((what) => all.some((each) => each?.[what]));
  if (!held.length) return void delete root.dataset.held;
  root.dataset.held = held.join(" ");
  if (!document.getElementById("leafen-hwp-held")) {
    document.head.append(Object.assign(document.createElement("style"), {
      id: "leafen-hwp-held",
      textContent: '[data-held~="copying"], [data-held~="copying"] * { -webkit-user-select: none !important; user-select: none !important; }\n' +
        '@media print { [data-held~="printing"], [data-held~="copying"] canvas ~ * { display: none !important; } }',
    }));
  }
  if (watched.has(root)) return;
  watched.add(root);
  // Nor are the pages' pictures taken from their menu.
  for (const what of ["copy", "cut", "contextmenu", "dragstart"]) root.addEventListener(what, (event) => root.dataset.held?.includes("copying") && event.preventDefault());
}

// What is held back of the file this page has open: what goes from it elsewhere — a page on the web — is without it.
let open: HangulHeld | null = null;
export const fileHeld = (): HangulHeld | null => open;
export const noteHeld = (now: HangulHeld | null): HangulHeld | null => (open = now);

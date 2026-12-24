// A frame of the drive's screens for the open file, loaded ahead once the editor has had a moment to itself and kept
// out of sight (drive-web views/Framed.tsx, "ahead"): a press on Share, Move, Add shortcut, the activity dashboard or
// one of the drive's panes then finds the drive up and the file read, tells it which to open, and has it drawn at once
// rather than after the drive's whole screen has loaded. One window or pane takes it at a time; let go of, it goes —
// nothing of one is left for the next — and another is loaded the same way for the next press.

/** How long the editor is let be after it opened, or a frame was let go of, before a frame is loaded. */
const AFTER_MS = 2000;

type Ahead = { fileId: string; theme: string; frame: HTMLIFrameElement; ready: boolean };

let ahead: Ahead | null = null;
/** The file the editor open now wants a frame ready for. */
let wanted: string | null = null;
let timer = 0;

const themeNow = () => (document.documentElement.dataset.theme === "dark" ? "dark" : "light");

/** The address of the drive's dialog or pane for the file, framed, in the page's theme, with `more` of what it opens at; `ahead` for a frame loaded ahead. */
export const framedAddress = (fileId: string, dialog: string, more: Record<string, string> = {}) =>
  `/drive/file/d/${encodeURIComponent(fileId)}/view?${new URLSearchParams({ framed: "1", dialog, theme: themeNow(), ...more })}`;

window.addEventListener("message", (event: MessageEvent) => {
  if (!ahead || event.origin !== window.location.origin || event.source !== ahead.frame.contentWindow) return;
  const told = event.data as { leafenDrive?: string; ready?: boolean } | null;
  if (told?.leafenDrive === "framed" && told.ready) ahead.ready = true;
});

function drop(): void {
  ahead?.frame.remove();
  ahead = null;
}

function load(): void {
  if (!wanted || ahead || document.hidden) return;
  const frame = document.createElement("iframe");
  // Unseen and out of the keys' way until a window takes it (DriveDialog.tsx, keysBack.ts).
  frame.className = "drive-frame";
  frame.dataset.waiting = "";
  frame.tabIndex = -1;
  frame.setAttribute("aria-hidden", "true");
  frame.src = framedAddress(wanted, "ahead");
  ahead = { fileId: wanted, theme: themeNow(), frame, ready: false };
  document.body.append(frame);
}

/** Loads one when the page has nothing else to do, a moment from now. */
function later(): void {
  window.clearTimeout(timer);
  const idle = () => (window.requestIdleCallback ? window.requestIdleCallback(() => load(), { timeout: AFTER_MS }) : load());
  timer = window.setTimeout(idle, AFTER_MS);
}

// A tab put away loads nothing; one come back to has its frame loaded then.
document.addEventListener("visibilitychange", () => void (!document.hidden && wanted && !ahead && later()));

/** Keeps a frame of the drive's ready for the file while its editor is open; what it answers stops that. */
export function keepDriveFrame(fileId: string): () => void {
  if (ahead && ahead.fileId !== fileId) drop();
  wanted = fileId;
  later();
  return () => {
    if (wanted !== fileId) return;
    wanted = null;
    window.clearTimeout(timer);
    drop();
  };
}

/** The frame loaded ahead for the file, the caller's now; null where none is ready for it in the page's theme. */
export function takeDriveFrame(fileId: string): HTMLIFrameElement | null {
  if (!ahead || ahead.fileId !== fileId) return null;
  if (ahead.theme !== themeNow()) {
    drop();
    later();
    return null;
  }
  if (!ahead.ready) return null;
  const { frame } = ahead;
  ahead = null;
  frame.removeAttribute("aria-hidden");
  frame.removeAttribute("tabindex");
  return frame;
}

/** A frame taken is done with: it goes, and another is loaded for the next press. */
export function letDriveFrameGo(frame: HTMLIFrameElement): void {
  frame.remove();
  if (wanted) later();
}

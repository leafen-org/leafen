import { type RefObject, useCallback, useEffect, useRef } from "react";
import { keepKeys, wordsOf, type HeldKeys } from "../../../../shared-web/src/keptKeys";

// A file's window shows the moment the file is pressed, and its editor's frame
// a while after: till then the keys come to the window, and what was typed
// went nowhere. So the window keeps it, as the office's editors keep what is
// typed over a file they still open (shared-web keptKeys.js), and gives it to
// the frame with the keys, whose screen has it go in once it has the file
// (builtin-apps/shared-ui/frame-keys.js).

/** What stands in the window and has its own keys. */
const APART = "header, [data-app-file-conflict]";

/** How long after a frame was given the keys one pressed may still come to the window. */
const LATE_MS = 2_000;

/**
 * A key pressed right after a frame of another process was given the focus still comes to the window, at the frame's
 * element or at the field that had it before, and reaches nothing: it is told to the frame.
 */
function tellLateKeys(frame: HTMLIFrameElement) {
  const stop = new AbortController();
  window.setTimeout(() => stop.abort(), LATE_MS);
  window.addEventListener("keydown", (event) => {
    if (!event.isTrusted || document.activeElement !== frame || event.ctrlKey || event.metaKey || event.altKey) return;
    const { key, shiftKey } = event;
    if (key.length > 1 && !["Enter", "Tab", "Backspace", "Delete"].includes(key)) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    frame.contentWindow?.postMessage({ leafenFrame: "typed", kept: [key.length === 1 ? key : { key, shiftKey }], late: true }, "*");
  }, { capture: true, signal: stop.signal });
}

/**
 * Keeps what is typed over the window `root` till its editor's frame has the
 * keys, where the window `holds` an editor that takes it. `typing` says
 * whether anything is kept; `give` hands it to a frame, once, whose the keys
 * are to be next.
 */
export function useTypedToFrame(root: RefObject<HTMLElement | null>, holds: boolean, label: string): {
  typing: () => boolean;
  give: (frame: HTMLIFrameElement) => Promise<void>;
} {
  const keys = useRef<HeldKeys | null>(null), waits = useRef(false);
  const named = useRef(label);
  named.current = label;
  useEffect(() => {
    if (!holds || !root.current) return;
    const held = keepKeys(root.current, () => undefined, {
      over: { apart: APART, within: true }, label: named.current,
      ahead: { keep: (kept) => { waits.current = wordsOf(kept).length > 0; }, done: () => undefined, stop: () => { waits.current = false; keys.current = null; } },
    });
    keys.current = held;
    // The window takes the focus itself as it opens.
    const later = requestAnimationFrame(() => held.focus());
    return () => {
      cancelAnimationFrame(later);
      held.release(true);
    };
    // Once for the window: the frame has the keys from then on, one opened anew after it too.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const give = useCallback(async (frame: HTMLIFrameElement) => {
    let told = false;
    await keys.current?.hand(async (kept) => {
      told = true;
      frame.contentWindow?.postMessage({ leafenFrame: "typed", kept: kept.splice(0) }, "*");
      tellLateKeys(frame);
      return { there: true, left: [] };
    });
    // The screen waits to be told, where nothing was typed too.
    if (!told) frame.contentWindow?.postMessage({ leafenFrame: "typed", kept: [] }, "*");
  }, []);
  return { typing: () => waits.current, give };
}

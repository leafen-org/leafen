// The drive's dialogs for the file — Share, Move, Version history, picking a
// folder — over the editor's page, as the original's editors show Drive's
// share dialog: in a frame of the drive's own screens covering the page,
// see-through but for the dialog and its scrim (drive-web views/Framed.tsx).
// The frame is the one loaded ahead for the file where it is ready
// (driveFrame.ts), told which dialog to open, which it draws at once; else
// one of its own, which loads the drive first. It goes when the drive says
// the dialog closed; a notice its action left stands at the foot of the page
// with the drive's Undo where it has one, which the frame, kept unseen until
// then, does. Till the drive says the dialog shows, the frame is unseen too —
// the drive's screens, starting in it, are opaque before they know they are
// framed, and covered the whole editor — and the page is dimmed at once
// instead, as the original's is while its dialog comes, with a spinner where
// the dialog takes more than a moment; Escape or a press on it closes it meanwhile.
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { framedAddress, letDriveFrameGo, takeDriveFrame } from "./driveFrame";
import { t } from "./i18n";
import { toastFor } from "./motion";
import "./drive-dialog.css";

/** How long a frame loaded may say nothing of its dialog before it is shown anyway. */
const SILENT_MS = 5000;

export type DriveDialogKind = "share" | "request" | "letter" | "move" | "shortcut" | "versions" | "activity" | "folder";
export type Folder = { id: string; name: string };

type Told = { leafenDrive?: string; shown?: boolean; closed?: boolean; undone?: boolean; notice?: string; undo?: boolean; folder?: Folder };

export function DriveDialog({ fileId, which, onClose, onFolder }: {
  fileId: string;
  which: DriveDialogKind;
  /** The dialog and its notice are gone. */
  onClose: () => void;
  onFolder?: (folder: Folder) => void;
}) {
  const frame = useRef<HTMLIFrameElement | null>(null);
  const wait = useRef<HTMLDivElement>(null);
  // The frame loaded ahead, taken as the dialog comes; "own" where none was ready.
  const [ahead, setAhead] = useState<HTMLIFrameElement | "own" | null>(null);
  const [notice, setNotice] = useState<{ text: string; undo: boolean } | null>(null);
  const [shown, setShown] = useState(false);
  const [loaded, setLoaded] = useState(false);
  useLayoutEffect(() => {
    const taken = takeDriveFrame(fileId);
    if (!taken) return setAhead("own");
    frame.current = taken;
    taken.contentWindow?.postMessage({ leafenDrive: "open", dialog: which }, window.location.origin);
    setAhead(taken);
    setLoaded(true);
    return () => letDriveFrameGo(taken);
    // Taken once, as the dialog comes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  // A frame taken is the page's own element: unseen till the dialog shows, and out of sight with its notice.
  useLayoutEffect(() => {
    if (!(ahead instanceof HTMLIFrameElement)) return;
    ahead.title = which;
    ahead.toggleAttribute("data-waiting", !shown);
    ahead.hidden = notice !== null;
  }, [ahead, which, shown, notice]);
  useEffect(() => {
    const heard = (event: MessageEvent) => {
      if (event.origin !== window.location.origin || event.source !== frame.current?.contentWindow) return;
      const told = (event.data ?? {}) as Told;
      if (told.leafenDrive !== "framed") return;
      if (told.shown) setShown(true);
      if (told.folder) onFolder?.(told.folder);
      if (!told.closed && !told.undone) return;
      if (told.notice) setNotice({ text: told.notice, undo: Boolean(told.undo) });
      else onClose();
    };
    window.addEventListener("message", heard);
    return () => window.removeEventListener("message", heard);
  }, [onClose, onFolder]);
  useEffect(() => {
    if (!notice) return;
    const timer = window.setTimeout(onClose, toastFor);
    return () => window.clearTimeout(timer);
  }, [notice, onClose]);
  // Keys go to the dialog as soon as it's there; till then the dimmed page has them, and Escape closes it.
  useEffect(() => {
    if (shown) {
      frame.current?.focus();
      return;
    }
    wait.current?.focus({ preventScroll: true });
    const escape = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || event.isComposing) return;
      event.preventDefault();
      event.stopPropagation();
      onClose();
    };
    window.addEventListener("keydown", escape, true);
    return () => window.removeEventListener("keydown", escape, true);
  }, [shown, onClose]);
  // A drive that says nothing of its dialog, or doesn't open one, isn't waited for long.
  useEffect(() => {
    if (!loaded || shown) return;
    const timer = window.setTimeout(() => setShown(true), SILENT_MS);
    return () => window.clearTimeout(timer);
  }, [loaded, shown]);
  const undo = () => {
    // Pressed once; the frame tells when it is undone, or why it wasn't.
    setNotice({ text: notice?.text ?? "", undo: false });
    frame.current?.contentWindow?.postMessage({ leafenDrive: "undo" }, window.location.origin);
  };
  return (
    <>
      {!shown && !notice && (
        <div ref={wait} className="drive-wait" tabIndex={-1} aria-busy="true" aria-label={t("app.loading")} onClick={onClose}>
          <span className="drive-wait-spinner" />
        </div>
      )}
      {ahead === "own" && (
        <iframe
          ref={frame}
          className="drive-frame"
          hidden={notice !== null}
          data-waiting={shown ? undefined : ""}
          src={framedAddress(fileId, which)}
          title={which}
          onLoad={() => setLoaded(true)}
        />
      )}
      {notice && (
        <div className="toast" role="status">
          {notice.text}
          {notice.undo && <button onClick={undo}>{t("home.undo")}</button>}
        </div>
      )}
    </>
  );
}

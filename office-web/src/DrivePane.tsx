// The drive's panes for the file beside an editor — its approvals, its labels
// and the limits on it, File › Approvals, Labels and Security limitations —,
// where the original's editors open them: a frame of the drive's own screens
// (drive-web views/Framed.tsx) in the comments' place, which tells the page
// when the pane shows and when its × closed it. The frame is the one loaded
// ahead for the file where it is ready (driveFrame.ts), laid over the pane's
// place and told which pane to open; else one of its own in that place, which
// loads the drive first. Till the pane shows, its place says it is coming.
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { framedAddress, letDriveFrameGo, takeDriveFrame } from "./driveFrame";
import { t, type MessageKey } from "./i18n";
import "./drive-dialog.css";

export type DrivePaneKind = "approvals" | "labels" | "restrictions";
const titles: Record<DrivePaneKind, MessageKey> = { approvals: "menu.approvals", labels: "menu.labels", restrictions: "menu.restrictions" };

/** How long a frame loaded may say nothing of its pane before it is shown anyway. */
const SILENT_MS = 5000;

export function DrivePane({ fileId, which, onClose }: { fileId: string; which: DrivePaneKind; onClose: () => void }) {
  const place = useRef<HTMLDivElement>(null);
  const frame = useRef<HTMLIFrameElement | null>(null);
  const [ahead, setAhead] = useState<HTMLIFrameElement | "own" | null>(null);
  const [shown, setShown] = useState(false);
  const [loaded, setLoaded] = useState(false);
  useLayoutEffect(() => {
    const taken = takeDriveFrame(fileId);
    if (!taken) return setAhead("own");
    frame.current = taken;
    taken.className = "drive-pane drive-pane-over";
    taken.title = t(titles[which]);
    // Over the pane's place wherever that is, as the page about it moves.
    const fit = () => {
      const box = place.current?.getBoundingClientRect();
      if (box) Object.assign(taken.style, { top: `${box.top}px`, left: `${box.left}px`, width: `${box.width}px`, height: `${box.height}px` });
    };
    fit();
    const watcher = new ResizeObserver(fit);
    if (place.current) watcher.observe(place.current);
    window.addEventListener("resize", fit);
    taken.contentWindow?.postMessage({ leafenDrive: "open", dialog: which }, window.location.origin);
    setAhead(taken);
    setLoaded(true);
    return () => {
      watcher.disconnect();
      window.removeEventListener("resize", fit);
      letDriveFrameGo(taken);
    };
    // Taken once, as the pane comes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  useLayoutEffect(() => {
    if (ahead instanceof HTMLIFrameElement) ahead.toggleAttribute("data-waiting", !shown);
  }, [ahead, shown]);
  useEffect(() => {
    const heard = (event: MessageEvent) => {
      if (event.origin !== window.location.origin || event.source !== frame.current?.contentWindow) return;
      const told = (event.data ?? {}) as { leafenDrive?: string; shown?: boolean; closed?: boolean };
      if (told.leafenDrive !== "framed") return;
      if (told.shown) setShown(true);
      if (told.closed) onClose();
    };
    window.addEventListener("message", heard);
    return () => window.removeEventListener("message", heard);
  }, [onClose]);
  // The keys go to the pane as it shows, as they went to its frame once loaded.
  useEffect(() => void (shown && frame.current?.focus()), [shown]);
  useEffect(() => {
    if (!loaded || shown) return;
    const timer = window.setTimeout(() => setShown(true), SILENT_MS);
    return () => window.clearTimeout(timer);
  }, [loaded, shown]);
  return (
    <div ref={place} className="drive-pane drive-pane-place" aria-busy={!shown} aria-label={shown ? undefined : t("app.loading")}>
      {!shown && <span className="drive-wait-spinner" />}
      {ahead === "own" && (
        <iframe ref={frame} className="drive-pane" title={t(titles[which])} data-waiting={shown ? undefined : ""} onLoad={() => setLoaded(true)}
          src={framedAddress(fileId, which)} />
      )}
    </div>
  );
}

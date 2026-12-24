// The drive's panes for the file beside an editor — its approvals, its labels
// and the limits on it, File › Approvals, Labels and Security limitations —, at
// the page's side: a frame of the drive's own screens (drive-web
// views/Framed.tsx), which tells the page when the pane shows and when its ×
// closed it. The frame lies over the whole page, cut to the comments' place,
// where the pane stands in it (drive-web views/framedPane.ts); a window opened
// in the pane, which is the page's, has it shown whole. It is the one loaded
// ahead for the file where it is ready (driveFrame.ts), told which pane to
// open; else one of its own, which loads the drive first. Till the pane shows, its place says it is coming. The approvals open at
// the one the band over the file was pressed for (approvalBand.tsx), told again
// where they show already, and tell the page which of them is open.
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { framedAddress, letDriveFrameGo, takeDriveFrame } from "./driveFrame";
import { t, type MessageKey } from "./i18n";
import { toastFor } from "./motion";
import "./drive-dialog.css";

export type DrivePaneKind = "approvals" | "labels" | "restrictions";
const titles: Record<DrivePaneKind, MessageKey> = { approvals: "menu.approvals", labels: "menu.labels", restrictions: "menu.restrictions" };

/** The approval the approvals' pane opens at, and the answer asked first of it, null for none: a new one each press. */
export type ApprovalAt = { approval: string; ask: "approve" | "decline" | null };
const said = (at: ApprovalAt | null): Record<string, string> => (at ? { approval: at.approval, ...(at.ask ? { ask: at.ask } : {}) } : {});

/** How long a frame loaded may say nothing of its pane before it is shown anyway. */
const SILENT_MS = 5000;

export function DrivePane({ fileId, which, at = null, onApproval, onClose }: {
  fileId: string; which: DrivePaneKind; at?: ApprovalAt | null; /** Hears which approval is open in it, null for none. */ onApproval?: (approval: string | null) => void; onClose: () => void;
}) {
  const place = useRef<HTMLDivElement>(null);
  const frame = useRef<HTMLIFrameElement | null>(null);
  const [ahead, setAhead] = useState<HTMLIFrameElement | "own" | null>(null);
  const [shown, setShown] = useState(false);
  // As it was first pressed for: a later press is told to the frame, not loaded anew.
  const [address] = useState(() => framedAddress(fileId, which, said(at)));
  const [loaded, setLoaded] = useState(false);
  const [past, setPast] = useState(false);
  const [notice, setNotice] = useState("");
  const fit = useCallback(() => {
    const [at, its] = [place.current, frame.current];
    if (!at || !its) return;
    const { left, top } = at.getBoundingClientRect();
    const box = { left: left + at.clientLeft, top: top + at.clientTop, width: at.clientWidth, height: at.clientHeight };
    its.style.setProperty("--pane", `${box.top}px calc(100% - ${box.left + box.width}px) calc(100% - ${box.top + box.height}px) ${box.left}px`);
    its.contentWindow?.postMessage({ leafenDrive: "place", box }, window.location.origin);
  }, []);
  useLayoutEffect(() => {
    const taken = takeDriveFrame(fileId);
    if (!taken) return setAhead("own");
    frame.current = taken;
    taken.className = "drive-pane drive-pane-over";
    taken.title = t(titles[which]);
    fit();
    taken.contentWindow?.postMessage({ leafenDrive: "open", dialog: which, ...said(at) }, window.location.origin);
    setAhead(taken);
    setLoaded(true);
    return () => letDriveFrameGo(taken);
    // Taken once, as the pane comes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  useLayoutEffect(() => {
    if (!(ahead instanceof HTMLIFrameElement)) return;
    ahead.toggleAttribute("data-waiting", !shown);
    ahead.toggleAttribute("data-past", past);
  }, [ahead, shown, past]);
  // Where the pane stands, wherever that is as the page about it moves.
  useLayoutEffect(() => {
    fit();
    const watcher = new ResizeObserver(fit);
    if (place.current) watcher.observe(place.current);
    window.addEventListener("resize", fit);
    return () => {
      watcher.disconnect();
      window.removeEventListener("resize", fit);
    };
  }, [fit, ahead]);
  useEffect(() => {
    const heard = (event: MessageEvent) => {
      if (event.origin !== window.location.origin || event.source !== frame.current?.contentWindow) return;
      const told = (event.data ?? {}) as { leafenDrive?: string; ready?: boolean; shown?: boolean; closed?: boolean; past?: boolean; notice?: string; approval?: string | null };
      if (told.leafenDrive !== "framed") return;
      if (told.ready) fit();
      if (told.past !== undefined) setPast(told.past);
      if (told.notice && !told.closed) setNotice(told.notice);
      if (told.shown) setShown(true);
      if (told.approval !== undefined) onApproval?.(told.approval);
      if (told.closed) onClose();
    };
    window.addEventListener("message", heard);
    return () => window.removeEventListener("message", heard);
  }, [fit, onApproval, onClose]);
  useEffect(() => {
    if (!notice) return;
    const timer = window.setTimeout(() => setNotice(""), toastFor);
    return () => window.clearTimeout(timer);
  }, [notice]);
  // Gone, none is open in it.
  useEffect(() => () => onApproval?.(null), [onApproval]);
  // Pressed for again while it shows: the pane opens at it, and the keys go there.
  const opened = useRef(at);
  useEffect(() => {
    if (!at || at === opened.current) return;
    opened.current = at;
    frame.current?.contentWindow?.postMessage({ leafenDrive: "open", dialog: which, ...said(at) }, window.location.origin);
    if (shown) frame.current?.focus();
  }, [at, which, shown]);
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
      {notice && <div className="toast" role="status">{notice}</div>}
      {ahead === "own" && (
        <iframe ref={frame} className="drive-pane drive-pane-over" title={t(titles[which])} data-waiting={shown ? undefined : ""} data-past={past ? "" : undefined} onLoad={() => setLoaded(true)}
          src={address} />
      )}
    </div>
  );
}

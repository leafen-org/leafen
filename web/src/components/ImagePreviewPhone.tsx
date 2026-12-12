import { useEffect, useRef } from "react";
import { PictureCloseIcon, PictureDownloadIcon, PictureShareIcon } from "@/icons/leafen";
import styles from "./ImagePreviewDialog.module.css";

/**
 * A phone's picture view's head and foot:
 * on the page's ground, a head 56 high over a line with its × at the start
 * and where the picture stands among the page's in the middle ("3개 중 1번째",
 * bold), and a foot 44 high under a line with share and download spaced
 * evenly. A tap hides both and another brings them back.
 */
export function ImagePreviewPhoneBars({ title, closeLabel, shareLabel, downloadLabel, onClose, onShare, onDownload }: {
  title: string;
  closeLabel: string;
  shareLabel: string;
  downloadLabel: string;
  onClose(): void;
  /** Absent where the device has no share sheet: the foot keeps download alone. */
  onShare?: () => void;
  onDownload?: () => void;
}) {
  return <>
    <div className={styles.phoneHead} data-image-preview-head>
      <button type="button" className={styles.phoneClose} aria-label={closeLabel} data-image-preview-control="close"
        onClick={onClose}><PictureCloseIcon size="regular" /></button>
      <span className={styles.phoneTitle} data-image-preview-place>{title}</span>
    </div>
    <div className={styles.phoneFoot} role="group" data-image-preview-toolbar>
      {onShare ? <button type="button" className={styles.phoneControl} aria-label={shareLabel} data-image-preview-control="share"
        onClick={onShare}><PictureShareIcon size="regular" /></button> : null}
      {onDownload ? <button type="button" className={styles.phoneControl} aria-label={downloadLabel} data-image-preview-control="download"
        onClick={onDownload}><PictureDownloadIcon size="regular" /></button> : null}
    </div>
  </>;
}

// A second tap this soon after the first is a double tap, as Android's.
const DOUBLE_TAP_MS = 300;

/**
 * A phone's taps in its picture view: one alone, once no second follows, and
 * two in a row at the second's place.
 */
export function usePhonePictureTaps(on: { single(): void; double(x: number, y: number): void }) {
  const last = useRef<{ at: number; timer: number } | null>(null);
  const handlers = useRef(on);
  handlers.current = on;
  useEffect(() => () => { if (last.current) window.clearTimeout(last.current.timer); }, []);
  return (x: number, y: number) => {
    const now = performance.now();
    const before = last.current;
    if (before && now - before.at < DOUBLE_TAP_MS) {
      window.clearTimeout(before.timer);
      last.current = null;
      handlers.current.double(x, y);
      return;
    }
    last.current = { at: now, timer: window.setTimeout(() => { last.current = null; handlers.current.single(); }, DOUBLE_TAP_MS) };
  };
}

/** A double tap's zoom: 100% to 175%, on to 300%, and back to 100% (seen twice from the middle). */
export function phoneTappedZoom(zoom: number) {
  return zoom < 175 ? 175 : zoom < 300 ? 300 : 100;
}

/**
 * The picture's shift on a phone, in the screen's pixels: held so its edges
 * come no further in than the screen's, and none while it fits.
 */
export function phoneHeldShift(shift: { x: number; y: number }, zoom: number, box: { width: number; height: number }, room: { width: number; height: number }) {
  const scale = zoom / 100;
  const x = Math.max(0, (box.width * scale - room.width) / 2);
  const y = Math.max(0, (box.height * scale - room.height) / 2);
  return { x: Math.max(-x, Math.min(x, shift.x)), y: Math.max(-y, Math.min(y, shift.y)) };
}

/** Whether this device can hand a file to its share sheet. */
export function canSharePictures() {
  return typeof navigator !== "undefined" && typeof navigator.share === "function";
}

/**
 * Hands the shown picture to the device's share sheet as a file; where files can't be shared, its address.
 */
export async function sharePicture(src: string, name: string) {
  try {
    const blob = await fetch(src).then((response) => response.blob());
    const extension = blob.type.startsWith("image/") ? `.${blob.type.slice(6).split("+")[0]}` : "";
    const file = new File([blob], /\.[a-z0-9]+$/i.test(name) || !extension ? name : name + extension, { type: blob.type });
    if (navigator.canShare?.({ files: [file] })) {
      await navigator.share({ files: [file] });
      return;
    }
  } catch (error) {
    // The person closed the sheet: nothing more to do.
    if (error instanceof DOMException && error.name === "AbortError") return;
  }
  const address = new URL(src, window.location.href);
  if (address.protocol !== "http:" && address.protocol !== "https:") return;
  try {
    await navigator.share({ url: address.href });
  } catch {
    // Closed, or nothing to share it to.
  }
}

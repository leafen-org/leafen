"use client";

import { type CSSProperties, type ReactNode, useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { downloadLink } from "@/lib/linkDownload";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { CollapseIcon, DownloadCircleIcon, type GlyphFrame, ZoomInIcon, ZoomOutIcon } from "@/icons/leafen";
import styles from "./ImagePreviewDialog.module.css";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { CoverCredit } from "./page/CoverCredit";
import { ImagePreviewSteps, type PictureSteps, usePictureStepKeys } from "./ImagePreviewSteps";
import {
  canSharePictures, ImagePreviewPhoneBars, phoneHeldShift, phoneTappedZoom, sharePicture, usePhonePictureTaps,
} from "./ImagePreviewPhone";
import { phoneScreen } from "@/lib/screenKind";
import { keepRightPress } from "@/lib/desktopTextMenu";
import { inlineEndKey } from "@/lib/readingDirection";
import {
  heldShift, heldZoom, maximumZoom, minimumZoom, type PictureShift, pressedShift, pressedZoom, unshifted, wheelZoomBy,
  zoomedIn, zoomedOut,
} from "./imagePreviewZoom";

// Where the bar's marks lie in their 20px boxes: the zoom's magnifiers 15.25
// across, a little up from the middle (their glass over their handle), the
// download's circle 15.3 across and the way out 13.5 across.
const MAGNIFIER_MARK: GlyphFrame = { drawn: [1.858, 1.858, 16.267, 16.267], target: [2.38, 2.625, 15.25, 15.25] };
const DOWNLOAD_MARK: GlyphFrame = { drawn: [1.875, 1.875, 16.25, 16.25], target: [2.37, 2.37, 15.26, 15.26] };
const CLOSE_MARK: GlyphFrame = { drawn: [3.125, 3.125, 13.75, 13.75], target: [3.24, 3.24, 13.53, 13.53] };

export function ImagePreviewDialog({
  src,
  credit,
  alt,
  label,
  closeLabel,
  downloadLabel,
  downloadText,
  toolbarLabel,
  zoomInLabel,
  zoomOutLabel,
  zoomLevelLabel,
  restoreFocusOnClose = true,
  fills = false,
  square = false,
  downloads = true,
  steps,
  picture,
  shape,
  failure,
  onClose,
  onDownload,
}: {
  src: string;
  /** The picture's own address, by which an Unsplash photo is credited, where it shows at another. */
  credit?: string;
  alt: string;
  label: string;
  closeLabel: string;
  /** The view has no way to open the original; kept for callers. */
  openLabel?: string;
  openText?: string;
  downloadLabel: string;
  downloadText: string;
  toolbarLabel: string;
  zoomInLabel: string;
  zoomOutLabel: string;
  zoomLevelLabel: string;
  restoreFocusOnClose?: boolean;
  /**
   * A files value's picture grows to the view, small ones too, where an
   * image block's stays at most its own size.
   */
  fills?: boolean;
  /**
   * A comment's picture stays within a square of the view's shorter side as
   * well as at most its own size, holding one
   * whose shape it doesn't yet know.
   */
  square?: boolean;
  /** A picture not yet sent with its comment has no download. */
  downloads?: boolean;
  /** The other pictures it steps to, as a comment's (ImagePreviewSteps). */
  steps?: PictureSteps;
  /**
   * Drawn in place of an image at src: a diagram drawn on the page, sized
   * by its caller, in the middle of its room.
   */
  picture?: ReactNode;
  /** The room's shape (width over height) where it isn't the picture's own, as a diagram's, which has room about it. */
  shape?: number;
  /** Said in a box of its own in place of a picture that isn't to be had, with nothing to zoom or download. */
  failure?: ReactNode;
  onClose: () => void;
  onOpen?: () => void;
  onDownload?: () => void;
}) {
  const { t } = useTranslation("blockItem");
  const backdropRef = useRef<HTMLDivElement>(null);
  const pictureRef = useRef<HTMLDivElement>(null);
  // A phone's view (ImagePreviewPhone): a head and a foot a tap hides and brings back.
  const [phone] = useState(phoneScreen);
  const [barsHidden, setBarsHidden] = useState(false);
  const [zoom, setZoom] = useState(100);
  // The zoom typed in its field while the field is open, null while shut;
  // kept in a ref as well for the field's own events of the same moment.
  const [typedZoom, setTypedZoom] = useState<string | null>(null);
  const typed = useRef<string | null>(null);
  const zoomField = useRef<HTMLInputElement>(null);
  // Its controls show while the pointer moves and go after it rests; a key's
  // focus in them keeps them.
  const [controlsShown, setControlsShown] = useState(false);
  const controlsTimer = useRef<number | null>(null);
  const showControls = () => {
    setControlsShown(true);
    if (controlsTimer.current !== null) window.clearTimeout(controlsTimer.current);
    controlsTimer.current = window.setTimeout(() => setControlsShown(false), 2000);
  };
  useEffect(() => () => { if (controlsTimer.current !== null) window.clearTimeout(controlsTimer.current); }, []);

  // The picture's shift (imagePreviewZoom), and the zoom read by the view's own listeners of the same moment.
  const [pan, setPan] = useState<PictureShift>(unshifted);
  const zoomNow = useRef(zoom);
  zoomNow.current = zoom;
  const panNow = useRef(pan);
  panNow.current = pan;
  // A wheel's zoom goes between whole steps; it reads whole (160%).
  const shownZoom = Math.round(zoom);
  // A new zoom from the buttons, the keys, the wheel or the field keeps the shift and drops it at 100% or under, and
  // shows the bars (150% shifted, + to 200% and − back to 150% kept it, − to 100% dropped it).
  function zoomTo(to: number) {
    const held = heldZoom(to);
    zoomNow.current = held;
    setZoom(held);
    if (held <= 100) setPan(panNow.current = unshifted);
    showControls();
  }

  // The picture's shape, which its room in the view takes (.picture).
  const [ratio, setRatio] = useState<number | null>(null);
  // Another picture stepped to comes at 100%.
  const shownSrc = useRef(src);
  useLayoutEffect(() => {
    if (shownSrc.current === src) return;
    shownSrc.current = src;
    setZoom(100);
    setPan(unshifted);
    setRatio(null);
    typed.current = null;
    setTypedZoom(null);
  }, [src]);
  usePictureStepKeys(steps);
  const stepping = Boolean(steps && steps.count > 1);

  // A zoomed picture follows a drag over it at the drag's pace over the zoom, from where it was pressed:
  // the place pressed
  // over the zoom less the shift is held, and whatever the hold (heldShift) keeps off moves that place, so a drag
  // back moves it at once. No ease while it is held down.
  const pressedAt = useRef<{ x: number; y: number } | null>(null);
  const pressBegunHere = useRef(false);
  const dragFrom = useRef<PictureShift | null>(null);
  const [held, setHeld] = useState(false);
  function shiftTo(asked: PictureShift) {
    if (phone) { setPan(panNow.current = phoneShift(asked, zoomNow.current)); return; }
    const shift = heldShift(asked);
    const from = dragFrom.current;
    if (from) dragFrom.current = { x: from.x + asked.x - shift.x, y: from.y + asked.y - shift.y };
    setPan(panNow.current = shift);
  }
  function pressPicture(x: number, y: number) {
    pressedAt.current = { x, y };
    // A phone's drag moves it with the finger.
    const scale = phone ? 1 : zoomNow.current / 100;
    dragFrom.current = { x: x / scale - panNow.current.x, y: y / scale - panNow.current.y };
    setHeld(true);
  }
  function dragImage(x: number, y: number) {
    const from = dragFrom.current;
    if (!pressedAt.current || !from || zoomNow.current <= 100) return;
    const scale = phone ? 1 : zoomNow.current / 100;
    shiftTo({ x: x / scale - from.x, y: y / scale - from.y });
  }
  function letGo() {
    dragFrom.current = null;
    setHeld(false);
  }

  // The shift a phone holds a zoomed picture to: its edges no further in than the view's.
  function phoneShift(asked: PictureShift, at: number) {
    const picture = pictureRef.current, room = backdropRef.current;
    if (!picture || !room || at <= 100) return unshifted;
    return phoneHeldShift(asked, at, { width: picture.offsetWidth, height: picture.offsetHeight },
      { width: room.clientWidth, height: room.clientHeight });
  }
  // A phone's tap hides the head and foot or brings them back, and a double tap zooms about where it lands, the
  // place under it staying there.
  const phoneTap = usePhonePictureTaps({
    single: () => setBarsHidden((hidden) => !hidden),
    double: (x, y) => {
      const from = zoomNow.current / 100, to = phoneTappedZoom(zoomNow.current);
      const middle = { x: window.innerWidth / 2, y: window.innerHeight / 2 };
      const held = panNow.current;
      zoomNow.current = to;
      setZoom(to);
      setPan(panNow.current = phoneShift({
        x: x - middle.x - (to / 100 / from) * (x - middle.x - held.x),
        y: y - middle.y - (to / 100 / from) * (y - middle.y - held.y),
      }, to));
    },
  });
  // A phone's swipe across a picture that fits steps to the next or the one before.
  const swipeFrom = useRef<{ x: number; y: number } | null>(null);
  function swiped(x: number, y: number) {
    const from = swipeFrom.current;
    swipeFrom.current = null;
    if (!from || !steps || steps.count < 2 || zoomNow.current > 100) return;
    const dx = x - from.x, dy = y - from.y;
    if (Math.abs(dx) < 50 || Math.abs(dx) < Math.abs(dy)) return;
    const towardEnd = inlineEndKey(document.documentElement) === "ArrowRight" ? dx < 0 : dx > 0;
    const to = steps.at + (towardEnd ? 1 : -1);
    if (to >= 0 && to < steps.count) steps.go(towardEnd ? 1 : -1);
  }

  // A press on the picture zooms it toward where it lands (pressedZoom, pressedShift), and shows the bars; a drag over it keeps the zoom (150 stayed).
  function pressImage(x: number, y: number) {
    const from = pressedAt.current;
    pressedAt.current = null;
    if (from && Math.hypot(x - from.x, y - from.y) > 4) return;
    if (phone) { phoneTap(x, y); return; }
    const to = pressedZoom(zoomNow.current);
    zoomNow.current = to;
    setZoom(to);
    setPan(panNow.current = pressedShift(to, x, y));
    showControls();
  }

  // The keys + and = zoom in, - and _ out, Space closes the view as it opens it from the page (held down, it does so
  // once), and a wheel over the view zooms or moves the picture (wheelZoomBy), the page under it staying still.
  const closeNow = useRef(onClose);
  closeNow.current = onClose;
  useEffect(() => {
    const key = (event: KeyboardEvent) => {
      if (event.defaultPrevented || imeComposing(event) || event.altKey || event.ctrlKey || event.metaKey) return;
      const target = event.target instanceof HTMLElement ? event.target : null;
      if (target && (target.isContentEditable || target.closest("input, textarea, select"))) return;
      if (event.key === " " && !event.shiftKey) {
        event.preventDefault();
        if (!event.repeat) closeNow.current();
        return;
      }
      const step = event.key === "+" || event.key === "=" ? zoomedIn : event.key === "-" || event.key === "_" ? zoomedOut : null;
      if (!step) return;
      event.preventDefault();
      zoomTo(step(zoomNow.current));
    };
    document.addEventListener("keydown", key);
    return () => document.removeEventListener("keydown", key);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- zoomTo reads only setters and the zoom's ref
  }, []);
  const wheelOn = useRef<(event: WheelEvent) => void>(() => undefined);
  wheelOn.current = (event: WheelEvent) => {
    event.preventDefault();
    const by = wheelZoomBy(event);
    if (by !== null) { if (by) zoomTo(zoomNow.current + by); return; }
    if (zoomNow.current > 100) shiftTo({ x: panNow.current.x - event.deltaX, y: panNow.current.y - event.deltaY });
  };
  useEffect(() => {
    const backdrop = backdropRef.current;
    if (!backdrop) return;
    const wheel = (event: WheelEvent) => wheelOn.current(event);
    backdrop.addEventListener("wheel", wheel, { passive: false });
    return () => backdrop.removeEventListener("wheel", wheel);
  }, []);

  /**
   * Its zoom pressed opens a field with the number chosen whole: Enter or leaving the field
   * takes a number typed there, held between 50% and 200% (500 is 200, 10 is
   * 50), and keeps the zoom for anything else; Escape keeps it and leaves the
   * view open.
   */
  function typeZoom(text: string | null) {
    typed.current = text;
    setTypedZoom(text);
  }
  function closeZoomField(take: boolean) {
    const text = typed.current?.trim();
    if (text === undefined) return;
    typeZoom(null);
    const asked = Number(text);
    if (take && text && Number.isFinite(asked)) zoomTo(Math.round(asked));
  }
  const zoomFieldOpen = typedZoom !== null;
  useEffect(() => {
    if (!zoomFieldOpen) return;
    zoomField.current?.focus();
    zoomField.current?.select();
  }, [zoomFieldOpen]);

  // A modal layer: the page stays still, Escape closes it while nothing
  // opened over it takes the key, and the focus goes back where asked. It
  // takes no focus as it opens, and Tab moves none while it is open — the
  // focus stays off it, on the page's body, and its controls are no Tab
  // stops.
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: backdropRef, modalOwned: () => [backdropRef.current], restoreFocus: restoreFocusOnClose, onEscape: () => onClose(),
    initialFocus: "opener",
  });
  useEffect(() => {
    // Ahead of the modal's Tab ring (overlayLayer), which leaves a prevented key.
    const stay = (event: KeyboardEvent) => { if (event.key === "Tab" && !event.altKey && !event.ctrlKey && !event.metaKey) event.preventDefault(); };
    document.addEventListener("keydown", stay, true);
    return () => document.removeEventListener("keydown", stay, true);
  }, []);

  const dialog = (
    // The backdrop click is a pointer shortcut; the close button and Escape
    // provide equivalent keyboard paths.
    // eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions
    <div
      ref={backdropRef}
      // Idle, its bars gone, by a class: the view's marks are what sweeps of its kind read.
      className={controlsShown || phone ? styles.backdrop : `${styles.backdrop} ${styles.idle}`}
      style={{ zIndex }}
      role="dialog"
      aria-modal="true"
      aria-label={label}
      data-attachment-image-preview
      data-image-preview-zoom={shownZoom}
      data-bars-hidden={phone && barsHidden ? "true" : undefined}
      tabIndex={-1}
      // Drawn into the body but still inside its opener's React tree, a
      // press in it goes no further: a press on the shade closes the view
      // alone — before, it went on to the files value that opened it, whose
      // list or "파일 속성" screen opened under it.
      onPointerDown={(event) => {
        event.stopPropagation();
        if (phone) swipeFrom.current = { x: event.clientX, y: event.clientY };
      }}
      onPointerUp={(event) => { if (phone) swiped(event.clientX, event.clientY); }}
      // The second of two quick presses whose first opened the view does nothing in it.
      onClickCapture={(event) => {
        if (event.detail <= 1) pressBegunHere.current = true;
        if (pressBegunHere.current) return;
        pressedAt.current = null;
        event.stopPropagation();
      }}
      onMouseDown={(event) => event.stopPropagation()}
      onClick={(event) => {
        event.stopPropagation();
        if (event.target !== event.currentTarget) return;
        if (phone) phoneTap(event.clientX, event.clientY);
        else onClose();
      }}
      onPointerMove={showControls}
      onAuxClick={(event) => event.stopPropagation()}
      onContextMenu={keepRightPress}
    >
      {/* Its bars, centred together over the foot: a comment's back and next first, 10 before the rest, whose
          place stays empty with no other picture. */}
      {phone ? <ImagePreviewPhoneBars
        title={steps && stepping ? steps.placeNote(steps.at + 1, steps.count) : t("image.place", { position: 1, count: 1 })}
        closeLabel={closeLabel} shareLabel={t("image.share")} downloadLabel={downloadLabel} onClose={onClose}
        onShare={canSharePictures() && src && !failure ? () => { void sharePicture(src, alt); } : undefined}
        onDownload={downloads && !failure ? onDownload ?? (() => { void downloadLink(src, alt); }) : undefined} /> : (
      <div className={styles.bars} data-shown={controlsShown ? "true" : undefined} data-steps={stepping || undefined}>
      {steps && stepping ? <ImagePreviewSteps steps={steps} /> : null}
      <div
        className={styles.toolbar}
        role="group"
        aria-label={toolbarLabel}
        data-attachment-image-preview-actions
        data-image-preview-toolbar
      >
        {failure ? null : <>
          <button
            type="button"
            className={styles.control}
            aria-label={zoomOutLabel}
            data-image-preview-control="zoom-out"
            disabled={zoom <= minimumZoom}
            onClick={() => zoomTo(zoomedOut(zoom))}
          >
            <ZoomOutIcon size="regular" frame={MAGNIFIER_MARK} aria-hidden="true" />
          </button>
          {typedZoom === null ? (
            <button type="button" className={`${styles.control} ${styles.zoom}`} aria-label={zoomLevelLabel}
              data-image-preview-control="zoom-level" onClick={() => typeZoom(String(shownZoom))}>
              {shownZoom}%
            </button>
          ) : (
            <span className={styles.zoomField} data-image-preview-control="zoom-level">
              <input ref={zoomField} className={styles.zoomInput} value={typedZoom} aria-label={zoomLevelLabel} spellCheck={false}
                onChange={(event) => typeZoom(event.currentTarget.value)}
                onBlur={() => closeZoomField(true)}
                onKeyDown={(event) => {
                  if (imeComposing(event) || (!fieldEnter(event) && event.key !== "Escape")) return;
                  // Escape shuts the field alone, the view staying open (the overlay leaves a prevented key).
                  event.preventDefault();
                  closeZoomField(fieldEnter(event));
                  // The focus goes to the view itself, so a key typed next lands nowhere (the page's body).
                  backdropRef.current?.focus();
                }} />
              <span aria-hidden="true">%</span>
            </span>
          )}
          <button
            type="button"
            className={styles.control}
            aria-label={zoomInLabel}
            data-image-preview-control="zoom-in"
            disabled={zoom >= maximumZoom}
            onClick={() => zoomTo(zoomedIn(zoom))}
          >
            <ZoomInIcon size="regular" frame={MAGNIFIER_MARK} aria-hidden="true" />
          </button>
          {downloads ? <>
            <span className={styles.separator} aria-hidden="true" />
            {/* Saved the one way downloads go (lib/browserFileDownload): an app's
                window, which a bare download link leaves doing nothing, saves it too. */}
            <button type="button" className={styles.control} aria-label={downloadLabel} title={downloadText}
              data-image-preview-control="download" onClick={onDownload ?? (() => { void downloadLink(src, alt); })}>
              <DownloadCircleIcon size="regular" frame={DOWNLOAD_MARK} aria-hidden="true" /></button>
          </> : null}
          <span className={styles.separator} aria-hidden="true" />
        </>}
        {/* The way out is the last control, with no ×. Its tip is "닫기" and its key,
            half white. */}
        <button type="button" className={styles.control} aria-label={closeLabel} title={t("common.close")}
          data-tip-note={t("image.closeKey")} data-tip-note-half
          data-image-preview-control="close" onClick={onClose}><CollapseIcon size="regular" frame={CLOSE_MARK} aria-hidden="true" /></button>
      </div>
      </div>)}
      {/* A photo from Unsplash names its photographer and Unsplash in the window's top end corner while the
          controls show (CoverCredit). */}
      <CoverCredit cover={credit || src} place="top" shown={controlsShown} />
      {/* The picture's room: the view's room
          at the picture's shape — square for a comment's, whose shape it holds unknown — which the picture
          fills or stands in the middle of, at most its own size; a press anywhere in it zooms as on the
          picture, and only one beside it closes the view. It zooms whole, and its pointer says what a press
          does: zoom-in at 100% and under, zoom-out over it. A pointer shortcut: the zoom buttons are the
          keyboard's way. */}
      {/* eslint-disable-next-line jsx-a11y/no-static-element-interactions, jsx-a11y/click-events-have-key-events */}
      {failure ? <div className={styles.failure}>{failure}</div> : src || picture ? <div
        ref={pictureRef}
        className={styles.picture}
        data-image-preview-picture
        data-zoomed={zoom > 100 ? "true" : undefined}
        data-held={held ? "true" : undefined}
        style={{
          transform: `translate(${pan.x}px, ${pan.y}px) scale(${zoom / 100})`,
          "--picture-ratio": square ? 1 : shape ?? ratio ?? 1,
        } as CSSProperties}
        onPointerDown={(event) => {
          if (event.button !== 0) return;
          pressPicture(event.clientX, event.clientY);
          event.currentTarget.setPointerCapture?.(event.pointerId);
        }}
        onPointerMove={(event) => { if (event.buttons & 1) dragImage(event.clientX, event.clientY); }}
        onPointerUp={letGo}
        onPointerCancel={letGo}
        onClick={(event) => pressImage(event.clientX, event.clientY)}
      >
        {picture ?? <img
          className={styles.image}
          src={src}
          alt={alt}
          data-image-preview-image
          data-fills={fills ? "true" : undefined}
          onLoad={(event) => {
            const { naturalWidth, naturalHeight } = event.currentTarget;
            if (naturalWidth > 0 && naturalHeight > 0) setRatio(naturalWidth / naturalHeight);
          }}
          draggable={false}
        />}
      </div> : null}
    </div>
  );

  return typeof document === "undefined" ? dialog : createPortal(dialog, document.body);
}

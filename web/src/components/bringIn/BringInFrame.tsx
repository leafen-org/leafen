import { X } from "@/icons/leafen";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { useEffect, useId, useRef, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import styles from "./BringIn.module.css";

/**
 * The one window an import by a link goes through: what is pasted, what is in
 * it, how far it is and what came in off each stand in its middle in turn,
 * their buttons at its foot. Its title and its foot stay in sight while the
 * middle scrolls. On a phone it is the whole screen.
 */
export function BringInFrame({ title, step, wide = false, foot, onClose, children, returnFocus }: {
  title: string;
  /** What the window is at, its middle back at the top as it changes. */
  step: string;
  /** Wider, for the list of what came in off. */
  wide?: boolean;
  foot?: ReactNode;
  onClose(): void;
  children: ReactNode;
  returnFocus?: HTMLElement | null;
}) {
  const { t } = useTranslation("bringIn");
  const titleId = useId();
  const dialog = useRef<HTMLElement>(null);
  const middle = useRef<HTMLDivElement>(null);
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialog, modalOwned: () => [dialog.current?.parentElement], onEscape: onClose,
  });
  const back = useRef(returnFocus);
  useEffect(() => {
    const to = back.current;
    return () => to?.focus();
  }, []);
  useEffect(() => {
    middle.current?.scrollTo({ top: 0 });
    // The keys go on in the window as what held them goes.
    if (dialog.current && !dialog.current.contains(document.activeElement)) dialog.current.focus({ preventScroll: true });
  }, [step]);
  return createPortal(
    <div className={styles.overlay} style={{ zIndex }} data-bring-in={step}>
      <Backdrop className={styles.backdrop} onClick={onClose} />
      <section ref={dialog} tabIndex={-1} className={styles.dialog} data-wide={wide || undefined} role="dialog" aria-modal="true" aria-labelledby={titleId}>
        <header className={styles.head}>
          <h2 id={titleId}>{title}</h2>
          <button type="button" className={styles.close} aria-label={t("close")} onClick={onClose}><X size="small" aria-hidden="true" /></button>
        </header>
        <div ref={middle} className={styles.middle}>{children}</div>
        {foot ? <footer className={styles.foot}>{foot}</footer> : null}
      </section>
    </div>,
    document.body,
  );
}

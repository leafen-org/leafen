import { useEffect, useRef } from "react";
import { createPortal } from "react-dom";
import { useTakeLinkWords } from "../../../../shared-web/src/takeLinkWords";
import { X } from "@/icons/leafen";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { TakeGuideOf } from "./TakePage";
import styles from "./TakeGuideWindow.module.css";

/** "가져오기" on a published page: the guide over it (TakeGuide), as the page of its own the link opens has it. */
export function TakeGuideWindow({ token, elsewhere, onClose }: { token: string; elsewhere: boolean; onClose: () => void }) {
  const say = useTakeLinkWords(), dialog = useRef<HTMLDivElement>(null);
  const { zIndex } = useOverlayLayer(true, { kind: "dialog", ref: dialog, modalOwned: () => [dialog.current], restoreFocus: true, onEscape: onClose });
  useEffect(() => { dialog.current?.focus({ preventScroll: true }); }, []);
  return createPortal(<>
    <Backdrop className={styles.shade} style={{ zIndex }} onClick={onClose} />
    <div ref={dialog} className={styles.window} style={{ zIndex }} role="dialog" aria-modal="true" aria-labelledby="take-window-heading" tabIndex={-1} data-take-guide-window>
      {say ? <>
        <button type="button" className={styles.close} aria-label={say("page.close")} title={say("page.close")} onClick={onClose}><X size="small" aria-hidden="true" /></button>
        <TakeGuideOf token={token} say={say} heading="take-window-heading" elsewhere={elsewhere} />
      </> : null}
    </div>
  </>, document.body);
}

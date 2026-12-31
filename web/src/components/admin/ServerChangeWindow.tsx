import { useId, useRef, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { openConfirm } from "@/components/ConfirmActionDialog";
import { Backdrop, useOverlayLayer } from "../../lib/overlayLayer";
import dialogStyles from "../WorkspaceCreateDialog.module.css";
import { styles as settingsStyles } from "../account/accountSettingsStyles";

/**
 * The window a step that changes the whole server is confirmed in — a restore,
 * a takeover, a move to another server: its words at the start, its answers at
 * the foot's end, "취소" first and holding the focus as it opens. What such a
 * step does takes more than a line to say, so it isn't asked in the small card
 * a delete is (ConfirmActionDialog).
 */
export function ServerChangeWindow({ title, wordsId, busy = false, onClose, action, children, ...data }: {
  title: string;
  /** The element that says what it does, read out with the title as the window opens. */
  wordsId: string;
  busy?: boolean;
  onClose: () => void;
  /** The button that goes on, null where there is nothing to go on with. */
  action: ReactNode;
  children: ReactNode;
} & Record<`data-${string}`, string | undefined>) {
  const { t } = useTranslation("common");
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const cancelRef = useRef<HTMLButtonElement>(null);
  const { zIndex } = useOverlayLayer(true, { kind: "alertdialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: onClose,
    initialFocus: cancelRef });
  const dialog = (
    <div ref={overlayRef} className={dialogStyles.overlay} style={{ zIndex }}>
      <Backdrop className={dialogStyles.backdrop} onClick={onClose} disabled={busy} />
      <section ref={dialogRef} className={dialogStyles.dialog} role="alertdialog" aria-modal="true"
        aria-labelledby={titleId} aria-describedby={wordsId} aria-busy={busy || undefined} tabIndex={-1} {...data}>
        <header className={dialogStyles.header}>
          <h2 id={titleId}>{title}</h2>
        </header>
        <div className={dialogStyles.body}>
          {children}
          <div className={dialogStyles.actions}>
            <button ref={cancelRef} type="button" className={dialogStyles.cancel} onClick={onClose} disabled={busy} data-server-change-cancel>
              {t("actions.cancel")}
            </button>
            {action}
          </div>
        </div>
      </section>
    </div>
  );
  return typeof document === "undefined" ? dialog : createPortal(dialog, document.body);
}

/** Asks in that window, over the page: true once the step is confirmed. */
export function confirmServerChange({ title, body, confirmLabel }: { title: string; body: ReactNode; confirmLabel: string }): Promise<boolean> {
  return openConfirm(false, (answer) => (
    <ServerChangeWindow title={title} wordsId="server-change-words" onClose={() => answer(false)} data-confirm-action-dialog="" action={
      <button type="button" className={settingsStyles.dangerButton} onClick={() => answer(true)} data-lead="true" data-server-change-confirm>{confirmLabel}</button>
    }>
      <div id="server-change-words" className={dialogStyles.message}>{body}</div>
    </ServerChangeWindow>
  ));
}

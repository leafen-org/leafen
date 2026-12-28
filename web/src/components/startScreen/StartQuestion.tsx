import { useId, useRef, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import dialog from "@/components/WorkspaceCreateDialog.module.css";
import { styles as settings } from "@/components/account/accountSettingsStyles";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import own from "./StartQuestion.module.css";

/**
 * A question before something that reaches everyone on the server — a
 * service turned off, an app removed —, on "취소" as it opens, its answer in
 * red; one that takes nothing from anyone, a service turned on, is on its
 * answer (`tone` "primary"). It stays up while the server answers, and says
 * why where it refused.
 */
export function StartQuestion({ title, action, tone = "danger", busy, error, onConfirm, onClose, children, data }: {
  title: string;
  action: string;
  tone?: "danger" | "primary";
  busy: boolean;
  error: string;
  onConfirm(): void;
  onClose(): void;
  children: ReactNode;
  data: Record<`data-${string}`, string>;
}) {
  const { t } = useTranslation("common");
  const titleId = useId();
  const layer = useRef<HTMLDivElement>(null), panel = useRef<HTMLElement>(null), cancel = useRef<HTMLButtonElement>(null), confirm = useRef<HTMLButtonElement>(null);
  const primary = tone === "primary";
  const { zIndex } = useOverlayLayer(true, { kind: primary ? "dialog" : "alertdialog", ref: panel, modalOwned: () => [layer.current],
    onEscape: () => { if (!busy) onClose(); }, initialFocus: primary ? confirm : cancel });
  return createPortal(
    <div ref={layer} className={dialog.overlay} style={{ zIndex }}>
      <Backdrop className={dialog.backdrop} onClick={onClose} disabled={busy} />
      <section ref={panel} className={dialog.dialog} role={primary ? "dialog" : "alertdialog"} aria-modal="true" aria-labelledby={titleId} aria-busy={busy || undefined}
        tabIndex={-1} {...data}>
        <header className={dialog.header}><h2 id={titleId}>{title}</h2></header>
        <div className={`${dialog.body} ${own.body}`}>
          {children}
          {error ? <p className={dialog.error} role="alert">{error}</p> : null}
          <div className={dialog.actions}>
            <button ref={cancel} type="button" className={dialog.cancel} onClick={onClose} disabled={busy}>{t("actions.cancel")}</button>
            <button ref={confirm} type="button" className={primary ? dialog.primary : settings.dangerButton} onClick={onConfirm} disabled={busy} data-start-question-confirm="">{action}</button>
          </div>
        </div>
      </section>
    </div>,
    document.body,
  );
}

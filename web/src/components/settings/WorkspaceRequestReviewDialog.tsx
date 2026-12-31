import { type ReactNode, useId, useRef } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import dialogs from "@/components/settings/DeveloperSettings.module.css";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import requestStyles from "./WorkspaceRequests.module.css";

/**
 * A request looked at before it is answered: a press on its row opens it over
 * the settings, headed by who asked, with what they asked
 * and when it came; "거부" and the filled "승인" answer it at its foot. One
 * step between the list and a decision that adds a seat or opens a page, so a
 * stray press in the list changes nothing — the keys start on "거부", the
 * answer that changes nothing, and Escape puts it away unanswered.
 */
export function WorkspaceRequestReviewDialog({ title, sentence, message, received, role, busy, error, onDecide, onClose }: {
  /** Who asked. */
  title: string;
  /** What they asked, as the row says it. */
  sentence: string;
  /** Why they ask, when they said. */
  message?: string;
  /** When it came, as the row says it. */
  received: string;
  /** A page request's role to approve it with (TopBarSharePermissionPicker). */
  role?: ReactNode;
  busy: boolean;
  /** An answer the server refused, said over the buttons. */
  error?: string;
  onDecide(approve: boolean): void;
  onClose(): void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const declineRef = useRef<HTMLButtonElement>(null);
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current],
    onEscape: () => { if (!busy) onClose(); }, initialFocus: declineRef,
  });
  return createPortal(
    <div ref={overlayRef} className={dialogs.overlay} style={{ zIndex }}>
      <Backdrop className={dialogs.backdrop} disabled={busy} onClick={onClose} />
      <section ref={dialogRef} className={`${dialogs.dialog} ${requestStyles.review}`} role="dialog" aria-modal="true"
        aria-labelledby={titleId} aria-busy={busy || undefined} data-request-review-dialog>
        <h2 id={titleId} className={requestStyles.reviewTitle}>{title}</h2>
        <p className={requestStyles.reviewText}>{sentence}</p>
        <dl className={requestStyles.reviewFacts}>
          <dt>{t("requestReceivedLabel")}</dt>
          <dd>{received}</dd>
          {message ? <>
            <dt>{t("requestNoteLabel")}</dt>
            <dd><q className={requestStyles.message} data-access-request-message>{message}</q></dd>
          </> : null}
        </dl>
        {error ? <p className={requestStyles.reviewError} role="alert">{error}</p> : null}
        <div className={requestStyles.reviewActions}>
          {role ? <span className={requestStyles.reviewRole}>{role}</span> : null}
          <button ref={declineRef} type="button" className={requestStyles.reviewDecline} disabled={busy} data-request-decline
            onClick={() => onDecide(false)}>{t("requestDecline")}</button>
          <button type="button" className={requestStyles.reviewApprove} disabled={busy} data-request-approve
            onClick={() => onDecide(true)}>{t("requestApprove")}</button>
        </div>
      </section>
    </div>,
    document.body,
  );
}

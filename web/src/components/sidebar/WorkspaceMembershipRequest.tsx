import { useCallback, useEffect, useId, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { Trans, useTranslation } from "react-i18next";
import { api } from "@/api";
import type { Session } from "@/types";
import { accessRequestBounds, type WorkspaceMembershipRequestStatus } from "@/accessRequestWire.generated";
import { ComposeIcon, Copy, LightningIcon, RoundCloseIcon } from "@/icons/leafen";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { useClosedForLink } from "@/lib/productWindows";
import { useAccessRevision } from "@/lib/workspaceChangeCheck";
import { useSidebarLayout } from "../shell/AppShell";
import { MembershipAskPicture } from "./MembershipAskPicture";
import { useMembershipRequestSend } from "./membershipRequestSend";
import { WorkspaceMembershipRequestSheet } from "./WorkspaceMembershipRequestSheet";
import styles from "./WorkspaceMembershipRequest.module.css";

// The person's own request state in each workspace, one for every place that
// asks (the sidebar's "새로", a phone page's guest band), so a request sent
// from one shows as waiting in the other.
const statuses = new Map<string, WorkspaceMembershipRequestStatus>();
const statusListeners = new Set<() => void>();
let statusVersion = 0;
const subscribeStatuses = (listener: () => void) => {
  statusListeners.add(listener);
  return () => { statusListeners.delete(listener); };
};
const statusesVersion = () => statusVersion;
function keepStatus(key: string, status: WorkspaceMembershipRequestStatus) {
  statuses.set(key, status);
  statusVersion += 1;
  for (const listener of statusListeners) listener();
}

/**
 * Whether a guest may ask to become a member of the workspace, and the
 * window that asks, as a guest's "새로" opens it where the workspace
 * takes such requests; where it
 * takes none "새로" stays the new workspace's menu. On a phone it asks in a
 * short sheet instead (WorkspaceMembershipRequestSheet), the same request
 * and state. Only the person's own request state is read, again wherever it
 * is asked from; the workspace roster stays closed to guests.
 */
export function useWorkspaceMembershipAsk(session: Session, workspaceId: string | null): {
  asks: boolean;
  /** Something in the workspace is shared with them, as a guest's is; not one
   * reading a page by its web link alone. A server from before it said so
   * leaves them a guest. */
  guest: boolean;
  open(): void;
  dialog: ReactNode;
} {
  const key = workspaceId ? `${session.user.id}:${workspaceId}` : null;
  useSyncExternalStore(subscribeStatuses, statusesVersion, statusesVersion);
  const status = key ? statuses.get(key) ?? null : null;
  const [shown, setShown] = useState(false);
  const { phone } = useSidebarLayout(true);
  useEffect(() => setShown(false), [session, workspaceId]);
  // Read again as the person's access changes: a guest taken out while reading is one no more.
  const accessRevision = useAccessRevision();
  useEffect(() => {
    if (!workspaceId || !key) return undefined;
    const request = new AbortController();
    void api.workspaceMembershipRequestStatus(session, workspaceId, request.signal).then((value) => {
      if (!request.signal.aborted) keepStatus(key, value);
    }, () => undefined);
    return () => request.abort();
  }, [session, workspaceId, key, accessRevision]);
  const open = useCallback(() => setShown(true), []);
  const asks = Boolean(workspaceId && (status?.canRequest || status?.pending));
  const Window = phone ? WorkspaceMembershipRequestSheet : WorkspaceMembershipRequestDialog;
  const dialog = shown && workspaceId && key && status ? (
    <Window session={session} workspaceId={workspaceId} status={status}
      onStatus={(value) => keepStatus(key, value)} onClose={() => setShown(false)} />
  ) : null;
  return { asks, guest: status?.guest !== false, open, dialog };
}

// The grey part of a line, and the rest (a particle after the grey part
// stays in the rest, scripts/check-korean-copy.mjs).
const muted = { muted: <span className={styles.muted} />, plain: <span /> };

function WorkspaceMembershipRequestDialog({ session, workspaceId, status, onStatus, onClose }: {
  session: Session;
  workspaceId: string;
  status: WorkspaceMembershipRequestStatus;
  onStatus(status: WorkspaceMembershipRequestStatus): void;
  onClose(): void;
}) {
  const { t } = useTranslation(["sidebar", "workspaceSettingsDialog", "common"]);
  // Why the person asks ("메시지 추가 — 이유(선택 사항)"); it goes with the request.
  const { busy, error, message, setMessage, send } = useMembershipRequestSend(session, workspaceId, status, onStatus);
  const dialogRef = useRef<HTMLDivElement>(null);
  const titleId = useId();
  const messageId = useId();
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [dialogRef.current?.parentElement], onEscape: onClose,
  });
  // A link going to a place here closes it as Escape does (closeWindowsForLink), unless it is sending.
  useClosedForLink(() => { if (!busy) onClose(); });

  return createPortal(
    <div className={styles.overlay} style={{ zIndex }}>
      <Backdrop className={styles.backdrop} onClick={onClose} />
      <div ref={dialogRef} className={styles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId}
        data-workspace-membership-request={status.pending ? "pending" : "open"}>
        <button type="button" className={styles.close} aria-label={t("common:actions.close")} onClick={onClose}>
          <RoundCloseIcon size="small" aria-hidden="true" />
        </button>
        <div className={styles.body}>
          <MembershipAskPicture />
          <h2 id={titleId} className={styles.title}>{t("membershipAskTitle")}</h2>
          <ul className={styles.points}>
            <li><ComposeIcon size="regular" aria-hidden="true" /><span><Trans t={t} i18nKey="membershipAskCreate" components={muted} /></span></li>
            <li><Copy size="regular" aria-hidden="true" /><span><Trans t={t} i18nKey="membershipAskPages" components={muted} /></span></li>
            <li><LightningIcon size="regular" aria-hidden="true" /><span><Trans t={t} i18nKey="membershipAskFeatures" components={muted} /></span></li>
          </ul>
        </div>
        <div className={styles.foot}>
          <label className={styles.messageLabel} htmlFor={messageId}>{t("membershipAskMessage")}</label>
          <div className={styles.messageField}>
            <textarea id={messageId} className={styles.message} value={message} placeholder={t("membershipAskReason")}
              maxLength={accessRequestBounds.messageRunes} disabled={busy || status.pending} data-membership-request-message
              onChange={(event) => setMessage(event.target.value)} />
          </div>
          {error ? <p className={styles.error} role="alert">{error}</p> : null}
          <div className={styles.actions}>
            <button type="button" className={styles.guest} data-membership-continue-guest onClick={onClose}>{t("membershipAskContinue")}</button>
            <button type="button" className={styles.send} data-membership-request-send disabled={busy || status.pending}
              onClick={() => void send()}>
              {t(status.pending ? "workspaceSettingsDialog:membershipRequestPending" : "membershipAskSend")}
            </button>
          </div>
        </div>
      </div>
    </div>,
    document.body,
  );
}

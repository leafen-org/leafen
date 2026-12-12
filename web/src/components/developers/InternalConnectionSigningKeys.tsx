import { useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { Copy, Plus, X } from "@/icons/leafen";
import { copyText } from "@/lib/copyText";
import { activeDateLocale } from "@/lib/i18n";
import {
  addInternalConnectionSigningKey, revokeInternalConnectionSigningKey, type InternalConnection,
} from "@/lib/internalConnections";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import dialogStyles from "@/components/settings/DeveloperSettings.module.css";
import { NewMark } from "./InternalConnectionTokenCard";
import styles from "./DeveloperTools.module.css";
import own from "./InternalConnection.module.css";
import rotation from "./InternalConnectionRotation.module.css";

/**
 * "프로그래밍 방식 토큰 교체": the public keys a scheduled job's
 * token exchange is signed with ("서명 키"), each with its key ID to copy,
 * and "+ 서명 키 추가" at the row's end. A key is revoked, asked first, and
 * stays listed as revoked: a revoked key isn't added again.
 */
export function InternalConnectionSigningKeys({ session, workspaceId, connection, onConnection }: {
  session: Session; workspaceId: string; connection: InternalConnection; onConnection(connection: InternalConnection): void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const [adding, setAdding] = useState(false);
  const [error, setError] = useState("");
  const keys = connection.signingKeys ?? [];
  const day = (value: number) => new Intl.DateTimeFormat(activeDateLocale(), { dateStyle: "medium" }).format(value);
  async function revoke(id: string) {
    const asked = await confirmAction({
      message: t("developerTools.internal.rotation.revokeConfirm"), detail: t("developerTools.internal.rotation.revokeDetail"),
      confirmLabel: t("developerTools.internal.rotation.revokeAction"), danger: "filled",
    });
    if (!asked) return;
    setError("");
    try {
      onConnection(await revokeInternalConnectionSigningKey(session, workspaceId, connection.id, id));
    } catch (failure) {
      setError(settingsErrorMessage(failure, t("appFailed")));
    }
  }
  return (
    <section className={styles.card} data-connection-card="rotation">
      <h2 className={`${styles.cardTitle} ${rotation.marked}`}>{t("developerTools.internal.rotation.title")}<NewMark /></h2>
      <p className={styles.description}>{t("developerTools.internal.rotation.description")}</p>
      <div className={rotation.keysHead}>
        <h3 className={rotation.keysTitle}>{t("developerTools.internal.rotation.keys")}</h3>
        <button type="button" className={own.link} data-connection-signing-key-add onClick={() => setAdding(true)}>
          <Plus size="small" aria-hidden="true" />{t("developerTools.internal.rotation.add")}</button>
      </div>
      {keys.length ? <table className={rotation.keys} data-connection-signing-keys>
        <thead><tr>
          <th>{t("developerTools.internal.rotation.keyId")}</th><th>{t("developerTools.internal.rotation.algorithm")}</th>
          <th>{t("developerTools.internal.rotation.added")}</th><th>{t("developerTools.internal.rotation.lastUsed")}</th><th />
        </tr></thead>
        <tbody>{keys.map((key) => (
          <tr key={key.id} data-connection-signing-key={key.keyId} data-revoked={key.revokedAt ? "true" : undefined}>
            <td><span className={rotation.keyId}><code>{key.keyId}</code>
              <button type="button" className={styles.icon} aria-label={t("developerTools.connection.copy")} title={t("developerTools.connection.copy")}
                onClick={() => void copyText(key.keyId)}><Copy size="small" aria-hidden="true" /></button></span></td>
            <td>{key.algorithm}</td>
            <td>{day(key.createdAt)}</td>
            <td>{key.lastUsedAt ? day(key.lastUsedAt) : t("developerTools.internal.rotation.neverUsed")}</td>
            <td className={rotation.keyAction}>{key.revokedAt ? <span className={own.note}>{t("developerTools.internal.rotation.revoked")}</span>
              : <button type="button" className={rotation.revoke} data-connection-signing-key-revoke onClick={() => void revoke(key.id)}>
                {t("developerTools.internal.rotation.revoke")}</button>}</td>
          </tr>
        ))}</tbody>
      </table> : null}
      {error ? <p className={styles.error} role="alert">{error}</p> : null}
      {adding ? <SigningKeyDialog session={session} workspaceId={workspaceId} connection={connection}
        onAdded={onConnection} onClose={() => setAdding(false)} /> : null}
    </section>
  );
}

/**
 * "서명 키 추가": "공개 키 또는 JWK" — a
 * PEM public key or a JWK, never the private one — and "키 ID (선택 사항)",
 * made from the key when left empty, then "서명 키 추가".
 */
function SigningKeyDialog({ session, workspaceId, connection, onAdded, onClose }: {
  session: Session; workspaceId: string; connection: InternalConnection; onAdded(connection: InternalConnection): void; onClose(): void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null), dialogRef = useRef<HTMLElement>(null), keyRef = useRef<HTMLTextAreaElement>(null);
  const [publicKey, setPublicKey] = useState("");
  const [keyId, setKeyId] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: () => { if (!busy) onClose(); }, initialFocus: keyRef,
  });
  async function add() {
    if (busy || !publicKey.trim()) return;
    setBusy(true);
    setError("");
    try {
      onAdded(await addInternalConnectionSigningKey(session, workspaceId, connection.id, publicKey.trim(), keyId.trim()));
      onClose();
    } catch (failure) {
      setError(settingsErrorMessage(failure, t("appFailed")));
    } finally {
      setBusy(false);
    }
  }
  return createPortal(
    <div ref={overlayRef} className={dialogStyles.overlay} style={{ zIndex }} data-connection-signing-key-dialog>
      <Backdrop className={dialogStyles.backdrop} disabled={busy} onClick={onClose} />
      <section ref={dialogRef} className={dialogStyles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId} aria-busy={busy || undefined}>
        <div className={dialogStyles.dialogHead}>
          <h2 id={titleId} className={dialogStyles.dialogTitle}>{t("developerTools.internal.rotation.add")}</h2>
          <button type="button" className={dialogStyles.dialogClose} aria-label={t("common:actions.close")} disabled={busy}
            onClick={onClose}><X size="small" aria-hidden="true" /></button>
        </div>
        <div className={dialogStyles.dialogBody}>
          <p className={dialogStyles.dialogNote}>{t("developerTools.internal.rotation.addDescription")}</p>
          <label className={dialogStyles.field}>
            <span className={dialogStyles.fieldLabel}>{t("developerTools.internal.rotation.publicKey")}</span>
            <textarea ref={keyRef} className={rotation.publicKey} value={publicKey} rows={6} spellCheck={false} data-connection-signing-key-public
              placeholder="-----BEGIN PUBLIC KEY-----" onChange={(event) => setPublicKey(event.target.value)} />
            <span className={dialogStyles.fieldNote}>{t("developerTools.internal.rotation.publicKeyNote")}</span>
          </label>
          <label className={dialogStyles.field}>
            <span className={dialogStyles.fieldLabel}>{t("developerTools.internal.rotation.keyIdOptional")}</span>
            <input type="text" value={keyId} maxLength={256} data-connection-signing-key-id onChange={(event) => setKeyId(event.target.value)} />
            <span className={dialogStyles.fieldNote}>{t("developerTools.internal.rotation.keyIdNote")}</span>
          </label>
          {error ? <div className={dialogStyles.error} role="alert">{error}</div> : null}
          <div className={dialogStyles.dialogActions}>
            <button type="button" className={dialogStyles.primary} disabled={busy || !publicKey.trim()} data-connection-signing-key-submit
              onClick={() => void add()}>{t("developerTools.internal.rotation.submit")}</button>
          </div>
        </div>
      </section>
    </div>,
    document.body,
  );
}

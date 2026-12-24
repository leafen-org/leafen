import { useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { WarningCircleIcon } from "@/icons/leafen";
import styles from "./TeamspaceSettings.module.css";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { typedNameMatches } from "../../../../shared-web/src/typedName";

/**
 * "이 팀스페이스를 보관하시겠습니까?": the teamspace's name typed in its own
 * box archives it, as a keyboard types it (typedNameMatches); another name
 * says what to type and stays.
 */
export function TeamspaceArchiveConfirm({ name, onArchive, onClose }: {
  name: string; onArchive(): Promise<boolean>; onClose(): void;
}) {
  const { t } = useTranslation(["teamspaceDialog", "common"]);
  const dialogRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const titleId = useId();
  const [typed, setTyped] = useState("");
  const [mismatch, setMismatch] = useState(false);
  const [busy, setBusy] = useState(false);
  const { zIndex } = useOverlayLayer(true, {
    kind: "alertdialog", ref: dialogRef, modalOwned: () => [dialogRef.current?.parentElement], onEscape: () => { if (!busy) onClose(); },
    initialFocus: inputRef,
  });

  async function archive() {
    if (busy) return;
    if (!typedNameMatches(typed, name)) {
      setMismatch(true);
      inputRef.current?.focus();
      return;
    }
    setBusy(true);
    const archived = await onArchive();
    setBusy(false);
    if (archived) onClose();
  }

  return createPortal(
    <div className={styles.confirmOverlay} style={{ zIndex }}>
      <Backdrop className={styles.confirmBackdrop} onClick={() => { if (!busy) onClose(); }} />
      <div ref={dialogRef} className={styles.confirm} role="alertdialog" aria-modal="true" aria-labelledby={titleId} data-teamspace-archive-confirm>
        <span className={styles.confirmMark} aria-hidden="true"><WarningCircleIcon size="card" /></span>
        <h2 id={titleId}>{t("teamspaceDialog:archiveConfirm.title")}</h2>
        <p>{t("teamspaceDialog:archiveConfirm.body")}</p>
        <input ref={inputRef} value={typed} placeholder={name} aria-label={t("teamspaceDialog:archiveConfirm.nameLabel")} disabled={busy}
          aria-invalid={mismatch || undefined} data-typed-confirmation=""
          onChange={(event) => { setTyped(event.target.value); setMismatch(false); }}
          onKeyDown={(event) => {
            if (!fieldEnter(event)) return;
            event.preventDefault();
            void archive();
          }} />
        {mismatch ? <p className={styles.confirmError} role="alert">{t("teamspaceDialog:archiveConfirm.mismatch", { name })}</p> : null}
        <button type="button" className={styles.confirmDanger} disabled={busy} onClick={() => void archive()}>
          {t("teamspaceDialog:archiveConfirm.confirm")}
        </button>
        <button type="button" className={styles.confirmCancel} disabled={busy} onClick={onClose}>{t("common:actions.cancel")}</button>
      </div>
    </div>,
    document.body,
  );
}

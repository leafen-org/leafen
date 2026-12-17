import { useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { platformRefusalText } from "./platformRefusals";
import type { PlatformGroup } from "./platformAppsApi";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppRows.module.css";

/**
 * The company groups whose people may use an app on the app platform, chosen
 * and saved together; none chosen saves nothing, so a choice never opens the
 * app to everyone. A group chosen before that the server no longer has is
 * said, and leaves with the save. A refusal keeps the window and its choice.
 */
export function PlatformAppGroupsDialog({ name, groups, chosen, onSave, onClose }: {
  name: string;
  groups: readonly PlatformGroup[];
  chosen: readonly string[];
  onSave(groups: string[]): Promise<void>;
  onClose(): void;
}) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const firstRef = useRef<HTMLInputElement>(null);
  const [picked, setPicked] = useState<ReadonlySet<string>>(() => new Set(chosen.filter((id) => groups.some((group) => group.ID === id))));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: () => { if (!busy) onClose(); }, initialFocus: firstRef,
  });
  const gone = chosen.some((id) => !groups.some((group) => group.ID === id));

  async function save() {
    if (!picked.size) {
      setError(t("apps.platform.pickGroup"));
      return;
    }
    setBusy(true);
    setError("");
    try {
      await onSave([...picked]);
    } catch (failure) {
      setError(platformRefusalText(failure, t, t("apps.changeFailed")));
      setBusy(false);
    }
  }

  return createPortal(
    <div ref={overlayRef} className={styles.overlay} style={{ zIndex }} data-platform-app-groups>
      <Backdrop className={styles.backdrop} disabled={busy} onClick={onClose} />
      <section ref={dialogRef} className={styles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId} aria-busy={busy || undefined}>
        <h2 id={titleId} className={styles.dialogTitle}>{t("apps.platform.groupsTitle", { name })}</h2>
        <p className={styles.note}>{t("apps.platform.groupsNote")}</p>
        <ul className={own.groups}>
          {groups.map((group, index) => (
            <li key={group.ID}>
              <label>
                <input ref={index === 0 ? firstRef : undefined} type="checkbox" checked={picked.has(group.ID)} disabled={busy} data-platform-app-group={group.ID}
                  onChange={(event) => setPicked((current) => {
                    const next = new Set(current);
                    if (event.target.checked) next.add(group.ID);
                    else next.delete(group.ID);
                    return next;
                  })} />
                {group.Name}
              </label>
            </li>
          ))}
        </ul>
        {gone ? <p className={styles.note}>{t("apps.platform.goneGroups")}</p> : null}
        {error ? <div className={styles.error} role="alert">{error}</div> : null}
        <div className={styles.dialogActions}>
          <button type="button" className={styles.cancel} disabled={busy} onClick={onClose}>{t("common:actions.cancel")}</button>
          <button type="button" className={styles.primary} disabled={busy} data-platform-app-groups-save onClick={() => void save()}>
            {t("common:actions.save")}
          </button>
        </div>
      </section>
    </div>,
    document.body,
  );
}

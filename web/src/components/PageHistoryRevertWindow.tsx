import { useId, useRef, type ReactNode, type RefObject } from "react";
import { Trans, useTranslation } from "react-i18next";
import { X, type FileText } from "@/icons/leafen";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import panelStyles from "./PageHistoryRestorePanel.module.css";
import styles from "./PageHistoryRevertPanel.module.css";

/** One line of what a revert does: its count or what goes, by its name, and what else it says. */
export type PageHistoryRevertLine = { key: string; icon: typeof FileText; text: string; hint?: string; more?: string };

export function PageHistoryRevertLines({ lines, kind }: { lines: readonly PageHistoryRevertLine[]; kind: string }) {
  return (
    <ul className={panelStyles.historyRestoreItems} data-page-history-revert-list={kind}>
      {lines.map(({ key, icon: Icon, text, hint, more }) => (
        <li key={key} className={panelStyles.historyRestoreItem} data-page-history-revert-item={key}>
          <Icon size="regular" aria-hidden="true" />
          <span>
            <span className={panelStyles.historyRestoreItemName}>{text}</span>
            {hint ? <span className={`${panelStyles.historyRestoreItemHint} ${styles.names}`}>{hint}</span> : null}
            {more ? <span className={panelStyles.historyRestoreItemHint}>{more}</span> : null}
          </span>
        </li>
      ))}
    </ul>
  );
}

/**
 * The window "〈connection〉 변경 되돌리기" asks in, as "복원 시작" does in its
 * own (PageHistoryRestorePanel): what is undone and what stays, counted
 * before anything changes, and the press that does it. Over a page's history
 * it stands beside the version's preview; `compact` is the column alone.
 */
export function PageHistoryRevertWindow({ connection, time, compact = false, busy, ready, error, initialFocus, preview, onClose, onConfirm, children }: {
  connection: string;
  time?: string;
  compact?: boolean;
  /** It is being undone. */
  busy: boolean;
  /** It was counted, and there is something to undo. */
  ready: boolean;
  error: string | null;
  /** What takes the focus as it opens; its close button when none. */
  initialFocus?: RefObject<HTMLElement | null>;
  preview?: ReactNode;
  onClose: () => void;
  onConfirm: () => void;
  children: ReactNode;
}) {
  const { t } = useTranslation(["updatesPanel", "common"]);
  const titleId = useId();
  const panelRef = useRef<HTMLDivElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const { zIndex } = useOverlayLayer(true, { kind: "alertdialog", ref: panelRef, modalOwned: () => [panelRef.current?.parentElement],
    onEscape: () => { if (!busy) onClose(); }, initialFocus: initialFocus ?? closeRef, restoreFocus: true });
  return (
    <div className={panelStyles.historyRestoreLayer} style={{ zIndex }}>
      <Backdrop className={panelStyles.historyRestoreBackdrop} disabled={busy} onClick={onClose} />
      <div ref={panelRef} className={panelStyles.historyRestorePanel} data-column={compact ? "alone" : undefined}
        role="alertdialog" aria-modal="true" aria-labelledby={titleId} data-page-history-revert-panel>
        <section className={panelStyles.historyRestoreSide}>
          <header className={panelStyles.historyRestoreHead}>
            <h2 id={titleId} className={panelStyles.historyRestoreTitle}>
              <Trans t={t} i18nKey="updatesPanel:versions.revertTitle" values={{ connection }} components={{ name: <strong /> }} />
            </h2>
            {time ? <p className={panelStyles.historyRestoreTime}>
              <Trans t={t} i18nKey="updatesPanel:versions.revertFrom" values={{ time }} components={{ time: <strong /> }} />
            </p> : null}
          </header>
          <div className={`${panelStyles.historyRestoreScroll} nscroll`}>{children}</div>
          <div className={panelStyles.historyRestoreFooter}>
            {error ? <p className={panelStyles.historyRestoreError} role="alert">{error}</p> : null}
            <button type="button" className={panelStyles.historyRestoreButton} disabled={busy || !ready}
              data-page-history-revert-confirm onClick={onConfirm}>
              {t(busy ? "updatesPanel:versions.reverting" : "updatesPanel:versions.revertConfirm")}
            </button>
            <p className={panelStyles.historyRestoreNote}>{t("updatesPanel:versions.revertNote")}</p>
          </div>
        </section>
        {preview}
        <button ref={closeRef} type="button" className={panelStyles.historyRestoreClose} disabled={busy} onClick={onClose} aria-label={t("updatesPanel:versions.closeRevert")}>
          <X size="regular" />
        </button>
      </div>
    </div>
  );
}

import { useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { ButtonClickIcon, X } from "@/icons/leafen";
import type { GraphProperty } from "@/contentGraph";
import type { DbProperty, DbView, Page } from "@/lib/types";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { DatabaseButtonActionsEditor } from "./DatabaseButtonActionsEditor";
import styles from "./DatabaseAutomationDialog.module.css";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { databaseButtonLabel } from "@/lib/databaseButtonConfig";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { PhoneButtonAutomationScreen } from "./PhoneButtonAutomationScreen";

/**
 * A button property's "자동화 편집", as Notion's (seen 2026-11-02 at 1280px):
 * the automation dialog's 500×600 window in the middle, its head the
 * button's name ("이름 입력" while empty), which also names the window
 * (Notion's, seen 2026-11-09). That name is the one the button shows, never
 * the property's: Notion's kept its column's name through a new name and a
 * taken one alike, its cells showing the new (seen 2026-12-06 from the column
 * and the row page). "다음 경우에 사용:" over one
 * "버튼 클릭" card, the line, "작업" and its actions, and a blue "저장" across
 * its foot. What changes holds, so "×" keeps it too: its actions save as
 * their editor does (DatabaseButtonActionsEditor). On a phone it is
 * Notion's sheet step instead (PhoneButtonAutomationScreen), "완료" and "←"
 * back to the column's sheet under it.
 */
export function DatabaseButtonAutomationDialog({ property, current, properties, pages, views, readOnly, returnsFocus = true, onSave, onClose }: {
  property: GraphProperty;
  /** The property as it is now, which its actions are saved onto. */
  current(): GraphProperty | undefined;
  properties: DbProperty[];
  pages: Page[];
  views?: DbView[];
  readOnly: boolean;
  /** Whether it gives the focus back as it closes; not where its opener takes it itself (a column menu, its row lit). */
  returnsFocus?: boolean;
  onSave(property: GraphProperty): void;
  onClose(): void;
}) {
  const name = databaseButtonLabel(property);
  const { t } = useTranslation(["databaseView", "common"]);
  const ref = useRef<HTMLDivElement>(null);
  const phone = useSidebarLayout(true).phone;
  const layer = useOverlayLayer(!phone, { kind: "dialog", ref, onEscape: onClose, shouldRestoreFocus: returnsFocus ? undefined : () => false });
  const [draftName, setDraftName] = useState(name);
  const actions = (
    <DatabaseButtonActionsEditor key={property.id} property={property} current={current} onSave={onSave}
      properties={properties} pages={pages} views={views} newWhenEmpty />
  );
  const rename = () => {
    const live = current() ?? property;
    const next = draftName.trim();
    if (!next || readOnly) { setDraftName(databaseButtonLabel(live)); return; }
    if (next !== databaseButtonLabel(live)) onSave({ ...live, config: { ...live.config, buttonLabel: next } });
  };
  if (typeof document === "undefined") return null;
  if (phone) return <PhoneButtonAutomationScreen property={property} current={current} readOnly={readOnly} actions={actions} onSave={onSave} onDone={onClose} />;
  return createPortal(
    <>
      <Backdrop className={styles.backdrop} style={layer.zIndex === undefined ? undefined : { zIndex: layer.zIndex - 1 }} onClick={onClose} />
      <div ref={ref} className={styles.dialog} role="dialog" aria-modal="true" aria-label={draftName.trim() || name || t("databaseView:buttonNamePlaceholder")}
        style={layer.zIndex === undefined ? undefined : { zIndex: layer.zIndex }} data-automation-dialog data-button-automation-dialog onKeyDown={layer.onKeyDown}>
        <button type="button" className={`${styles.close} ${styles.buttonClose}`} aria-label={t("common:actions.close")} onClick={() => { rename(); onClose(); }}>
          <X size="tiny" aria-hidden="true" />
        </button>
        <header className={`${styles.head} ${styles.buttonHead}`}>
          <input className={`${styles.name} ${styles.buttonName}`} value={draftName} maxLength={100} readOnly={readOnly}
            aria-label={t("databaseView:buttonAutomationName")} placeholder={t("databaseView:buttonNamePlaceholder")}
            onChange={(event) => setDraftName(event.currentTarget.value)} onBlur={rename}
            onKeyDown={(event) => { if (fieldEnter(event)) event.currentTarget.blur(); }} />
        </header>
        <div className={`${styles.body} ${styles.buttonBody}`}>
          <section className={`${styles.section} ${styles.buttonTrigger}`} aria-label={t("databaseView:automationTrigger")}>
            <p className={styles.sectionLabel}>{t("databaseView:automationUseWhen")}</p>
            <div className={styles.card} data-automation-condition="button">
              {/* Notion's pointer with rays round its tip, as a page button's "버튼 클릭" (seen 2026-11-15 in a database
                  button's automation, Chrome 1440: its "cursorClick" mark). */}
              <span className={styles.cardIcon} aria-hidden="true"><ButtonClickIcon size="small" /></span>
              <span className={styles.cardLabel}>{t("databaseView:buttonClicked")}</span>
            </div>
          </section>
          <span className={`${styles.line} ${styles.buttonLine}`} aria-hidden="true" />
          <section className={styles.section} aria-label={t("databaseView:automationAction")}>
            <p className={styles.sectionLabel}>{t("databaseView:automationAction")}</p>
            <fieldset className={styles.actions} disabled={readOnly}>{actions}</fieldset>
          </section>
        </div>
        <footer className={`${styles.foot} ${styles.wideFoot}`}>
          <button type="button" className={`${styles.save} ${styles.wideSave}`} data-button-automation-save onClick={() => { rename(); onClose(); }}>
            {t("common:actions.save")}
          </button>
        </footer>
      </div>
    </>,
    document.body,
  );
}

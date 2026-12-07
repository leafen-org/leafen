import { useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { ArrowLeft, ButtonClickIcon, XCircleIcon } from "@/icons/leafen";
import type { GraphProperty } from "@/contentGraph";
import { AutomationPhoneSheets } from "@/components/automation/AutomationActionMenus";
import { databaseButtonLabel } from "@/lib/databaseButtonConfig";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { PhoneSheet, PhoneSheetHeadButton, usePhoneSheetHead } from "../shell/PhoneSheet";
import editorStyles from "./DatabaseAutomationPhone.module.css";
import own from "./PhoneButtonAutomationScreen.module.css";
import { mergeStyleModules } from "@/lib/styleModules";
import "./automationPhoneSheet.css";

const styles = mergeStyleModules(editorStyles, own);

/**
 * A button property's "자동화 편집" on a phone, as Notion's Android (seen
 * 2026-12-06 on the A90's Chrome at 411 in two tabs): a step of its sheet, not
 * a window — its head a grey "←", "자동화 편집" and a blue "완료", either one
 * back to where it opened; the button's name across the white sheet with its
 * ⓧ, "다음 경우에 사용:" over the one "버튼 클릭" card, the line, and "작업"
 * over its actions and "새 작업". Inside a sheet (a database page's "속성
 * 편집") it takes that sheet's place at its height; from a column's sheet it
 * is a whole sheet of its own over it. Its name is the one the button shows,
 * kept as the window's (DatabaseButtonAutomationDialog); its actions save as
 * their editor does, so "←" keeps them too.
 */
export function PhoneButtonAutomationScreen({ property, current, readOnly, actions, onSave, onDone }: {
  property: GraphProperty;
  /** The property as it is now, which a new name is saved onto. */
  current(): GraphProperty | undefined;
  readOnly: boolean;
  /** Its actions' editor (DatabaseButtonActionsEditor), drawn with a phone's sheets. */
  actions: ReactNode;
  onSave(property: GraphProperty): void;
  onDone(): void;
}) {
  const { t } = useTranslation(["databaseView", "tableView", "common"]);
  const name = databaseButtonLabel(property);
  const [draftName, setDraftName] = useState(name);
  const draft = useRef(draftName);
  draft.current = draftName;
  const rename = () => {
    const live = current() ?? property;
    const next = draft.current.trim();
    if (!next || readOnly) { setDraftName(databaseButtonLabel(live)); return; }
    if (next !== databaseButtonLabel(live)) onSave({ ...live, config: { ...live.config, buttonLabel: next } });
  };
  const done = () => { rename(); onDone(); };
  const title = t("tableView:editAutomation");
  const inSheet = usePhoneSheetHead({ title, onBack: done, arrow: true, plain: true, action: { label: t("common:actions.done"), onPress: done } });
  const screen = (
    // Its actions drawn as the automation editor's ("새 작업" a 46px ringed row), by the mark the editor's styles follow.
    <div className={`${styles.editor} ${styles.step}`} data-button-automation-step="" data-phone-automation-editor="">
      <label className={styles.name}>
        <input value={draftName} maxLength={100} readOnly={readOnly} aria-label={t("databaseView:buttonAutomationName")}
          placeholder={t("databaseView:buttonNamePlaceholder")} onChange={(event) => setDraftName(event.currentTarget.value)} onBlur={rename}
          onKeyDown={(event) => { if (fieldEnter(event)) event.currentTarget.blur(); }} />
        {draftName && !readOnly ? (
          <button type="button" className={styles.clear} aria-label={t("databaseView:clearValue")} onClick={() => setDraftName("")}>
            <XCircleIcon size="small" aria-hidden="true" />
          </button>
        ) : null}
      </label>
      <section className={`${styles.section} ${styles.trigger}`} aria-label={t("databaseView:automationTrigger")}>
        <p className={styles.sectionLabel}>{t("databaseView:automationUseWhen")}</p>
        <div className={styles.card} data-automation-condition="button">
          <div className={styles.cardHead}>
            <span className={styles.cardIcon} aria-hidden="true"><ButtonClickIcon size="small" /></span>
            <span className={styles.cardLabel}>{t("databaseView:buttonClicked")}</span>
          </div>
        </div>
      </section>
      <span className={styles.line} aria-hidden="true" />
      <section className={`${styles.section} ${styles.actionsSection}`} aria-label={t("databaseView:automationAction")}>
        <p className={styles.sectionLabel}>{t("databaseView:automationAction")}</p>
        <fieldset className={styles.actions} disabled={readOnly}>
          <AutomationPhoneSheets.Provider value={true}>{actions}</AutomationPhoneSheets.Provider>
        </fieldset>
      </section>
    </div>
  );
  return inSheet ? screen : (
    <PhoneSheet title={title} onClose={done} plain data={{ "data-phone-automation-editor": "", "data-button-automation-dialog": "" }}
      start={<PhoneSheetHeadButton label={t("common:actions.back")} onPress={done}><ArrowLeft size="regular" aria-hidden="true" /></PhoneSheetHeadButton>}
      action={{ label: t("common:actions.done"), onPress: done }}>
      {screen}
    </PhoneSheet>
  );
}

"use client";

import { useTranslation } from "react-i18next";
import { FollowedInput } from "@/components/FollowedField";
import type { AutomationAction, DbProperty, Page } from "@/lib/types";
import { useRuntimeConfig } from "@/lib/useRuntimeConfig";
import { AutomationMessageField } from "./AutomationMessageField";
import type { AutomationEditorSurface } from "./automationActionModel";
import type { AutomationVariableList } from "./automationFormulaNames";
import editStyles from "./AutomationEditProperty.module.css";
import styles from "./AutomationWebhookVariables.module.css";
import cardStyles from "./automationActionEditor.module.css";

type EmailAction = Extract<AutomationAction, { type: "send_email" }>;

/**
 * An email step's fields, each named over its box as the other steps' are
 * (2026-12-02: three bare boxes, named only for a screen reader): to whom,
 * its subject, its message. It goes out through the server's own mail, so on
 * a server whose mail isn't set up the step says so in red, and the
 * automation isn't turned on there (automationEditorActionsValid; the server's
 * database_automation_email.go refuses it too).
 */
export function AutomationEmailFields({ action, number, surface, properties, pages, variables, onChange }: {
  action: EmailAction;
  number: number;
  surface: AutomationEditorSurface;
  properties: DbProperty[];
  pages: Page[];
  variables: AutomationVariableList;
  onChange(next: AutomationAction): void;
}) {
  const { t } = useTranslation("databaseView");
  const serverMail = useRuntimeConfig()?.emailRecoveryAvailable !== false;
  return (
    <>
      <p className={`${editStyles.fieldName} ${styles.urlName}`}>{t("emailToLabel")}</p>
      <span className={styles.box}>
        <input className={styles.input} type="email" aria-label={t("emailForAction", { number })} value={action.recipientEmail}
          onChange={(event) => onChange({ ...action, recipientEmail: event.target.value })} />
      </span>
      <p className={`${editStyles.fieldName} ${styles.urlName}`}>{t("emailSubjectLabel")}</p>
      <span className={styles.box}>
        <FollowedInput className={styles.input} aria-label={t("subjectForAction", { number })} words={action.subject}
          onWords={(subject) => onChange({ ...action, subject })} />
      </span>
      <p className={editStyles.fieldName}>{t("actionMessageLabel")}</p>
      <AutomationMessageField action={action} label={t("messageForAction", { number })} properties={properties}
        surface={surface} variables={variables} pages={pages} onChange={(next) => onChange(next)} />
      {serverMail ? null : <p className={cardStyles.actionWarning} data-automation-warning="email-server">{t("emailServerOff")}</p>}
    </>
  );
}

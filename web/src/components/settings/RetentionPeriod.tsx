import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { AppSelect } from "@/components/AppSelect";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { useOptionalProductToast } from "@/lib/productToast";
import { useTypedOver } from "../../../../shared-web/src/typedOver";
import rows from "./SettingsRows.module.css";
import { styles } from "./workspaceSettingsOverviewStyles";
import { useSettingsUnsaved } from "./settingsUnsaved";

export const RETENTION_YEAR = 365;

/** What the organization keeps for as long as it sets, by the row of it. */
export type RetentionKind = "auditLog" | "feed" | "analytics";

export type RetentionMode = "year" | "period" | "keep";

/** `usual` is the period it is kept for until one is set: a year, or 0, for good. */
export function retentionMode(days: number, usual: number = RETENTION_YEAR): RetentionMode {
  return days === 0 ? "keep" : days === usual ? "year" : "period";
}

/** Why a number of days typed can't be kept, by the words' key; "" for one that can. */
function daysProblem(typed: string) {
  const days = Number(typed);
  // A number field with no number in it, letters included, is blank.
  return !typed.trim() || !Number.isFinite(days) ? "daysBlank" : !Number.isInteger(days) ? "daysWhole" : days < 1 ? "daysMin" : "";
}

/**
 * How long something of the organization's is kept: its usual period, one of
 * a number of days, or for good. A choice is saved as it is made and the days
 * by their button, which says why not of days that can't be kept, under them,
 * and "저장했습니다." of what was. The audit log's period and the updates'
 * and the analytics' were two forms: one pressed "저장" to be told "1 이상"
 * of 2.5, the other never let it be pressed nor said why, and saved without
 * a word (2026-12-28).
 *
 * A shorter period lets go of what is past it, and no longer one set later
 * brings that back, so it asks first and says what goes — an agent's person
 * was told, one at this page not (2026-12-31). A longer one saves as before.
 */
export function RetentionPeriod({ kind, days, usual = RETENTION_YEAR, title, help, disabled, save }: {
  kind: RetentionKind;
  /** As it is kept; 0 for good. */
  days: number;
  usual?: number;
  title: string;
  help: string;
  disabled: boolean;
  /** Whether it was saved; a refusal is said by whoever saves it. */
  save(days: number): Promise<boolean>;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const toast = useOptionalProductToast();
  const [mode, setMode] = useState<RetentionMode>(retentionMode(days, usual));
  const [draft, setDraft, given] = useTypedOver(String(days || RETENTION_YEAR));
  const [problem, setProblem] = useState("");
  // As it stands: what was saved here last, until the settings are read again.
  const [stands, setStands] = useState(days);
  // Kept otherwise elsewhere: not while a number of days is being typed here.
  useEffect(() => {
    if (mode !== "period" || draft === String(stands || RETENTION_YEAR) || draft === String(days)) setMode(retentionMode(days, usual));
    setStands(days);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- as it is kept, not at each key
  }, [days]);
  const keep = async (next: number) => {
    const shorter = next > 0 && (stands === 0 || next < stands);
    if (shorter && !await confirmAction({
      message: t("activityRetention.shorterConfirm"), detail: t(`activityRetention.gone.${kind}`, { count: next }),
      confirmLabel: t("activityRetention.shorter"), danger: true,
    })) return false;
    if (!await save(next)) return false;
    setStands(next);
    toast?.notify(t("enterpriseSaved"));
    return true;
  };
  const choose = async (next: RetentionMode) => {
    setMode(next);
    setProblem("");
    if (next === "period") return;
    const chosen = next === "keep" ? 0 : usual;
    // Not kept, it stands as it is kept.
    if (chosen !== stands && !await keep(chosen)) setMode(retentionMode(stands, usual));
  };
  // 0 is for good, which the days don't say.
  const unchanged = stands > 0 && draft === String(stands);
  useSettingsUnsaved(mode === "period" && !unchanged);
  return (
    <>
      <div className={styles.securityRow} data-retention-kind={kind} data-retention-days={stands}>
        <div className={styles.securityInstruction}>
          <strong>{title}</strong>
          <span>{help}</span>
        </div>
        <AppSelect aria-label={title} look="setting" value={mode} disabled={disabled} onChange={(event) => void choose(event.target.value as RetentionMode)}>
          {usual ? <option value="year">{t("activityRetention.year")}</option> : <option value="keep">{t("activityRetention.keepUsual")}</option>}
          <option value="period">{t("activityRetention.period")}</option>
          {usual ? <option value="keep">{t("activityRetention.keep")}</option> : null}
        </AppSelect>
      </div>
      {mode === "period" ? (
        <form className={rows.retentionDays} noValidate onSubmit={(event) => {
          event.preventDefault();
          // Said under the field in the page's own words, not by the browser's bubble.
          const wrong = daysProblem(draft);
          setProblem(wrong);
          if (wrong) return;
          // "1e2" is a hundred days.
          const whole = String(Number(draft));
          setDraft(whole);
          given(whole);
          void keep(Number(whole));
        }}>
          <div className={rows.inlineField}>
            <label>
              {t("activityRetention.days")}
              <input type="number" min={1} step={1} required value={draft} data-arrows="none" data-retention-input aria-invalid={problem ? true : undefined}
                onChange={(event) => { setDraft(event.target.value); setProblem(""); }} />
            </label>
            <button type="submit" className={rows.rowButton} disabled={disabled || unchanged}>{t("enterpriseSave")}</button>
          </div>
          {problem ? <div className={rows.fieldError} role="alert">{t(`activityRetention.${problem}`)}</div> : null}
        </form>
      ) : null}
    </>
  );
}

import { useTranslation } from "react-i18next";
import { WarningCircleIcon } from "@/icons/leafen";
import styles from "./FormulaErrorValue.module.css";

/**
 * What a formula's cell, card or page row shows where it reads itself, by
 * itself or through other formulas, and so has no value on any page: "오류"
 * after a red mark (evaluateFormulaRun's "cycle").
 */
export function FormulaErrorValue() {
  const { t } = useTranslation("propValue");
  return <span className={styles.formulaError} data-formula-error=""><WarningCircleIcon size="small" aria-hidden="true" />{t("formulaError")}</span>;
}

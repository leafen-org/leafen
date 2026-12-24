import { useTranslation } from "react-i18next";
import { WarningTriangleIcon } from "@/icons/leafen";
import { WarningIcon } from "@/icons/leafen/automationIcons";
import type { PropertyWarning } from "./propertyWarnings";
import styles from "./RollupTargetWarning.module.css";

/**
 * The yellow ⚠ after a rollup's name, in a table's head and a row page's
 * property list, while it has no value to show for the reason its name's tip
 * gives (propertyWarnings.ts): 20px, 6px after the name. A formula worked out
 * with a closed database read as empty has a value: only its column's head is
 * marked, by a filled orange ⚠ of 16px at its end.
 */
export function PropertyWarningMark({ warning, place }: { warning: PropertyWarning | undefined; place: "head" | "row" }) {
  if (!warning || warning === "formulaClosed" && place === "row") return null;
  return <span className={styles.mark} data-place={place} data-warning={warning} aria-hidden="true"
    data-rollup-target-type-changed={warning === "rollupTargetType" ? "" : undefined}>
    {warning === "formulaClosed" ? <WarningTriangleIcon size="small" /> : <WarningIcon size="regular" />}
  </span>;
}

/**
 * The band at the top of a rollup's settings while its rolled-up property's
 * type changed: a yellow box 12px in from the panel's sides, a 16px ⚠ and one
 * line cut short, 14px at 500.
 */
export function RollupTargetTypeBand() {
  const { t } = useTranslation("propertyTypeConfig");
  return <div className={styles.band} role="alert" data-rollup-target-type-band="">
    <span className={styles.bandIcon} aria-hidden="true"><WarningIcon size="small" /></span>
    <span className={styles.bandWords}>{t("rollupTargetTypeChangedBand")}</span>
  </div>;
}

/** What a marked rollup's or formula's name tip says; empty without a mark. */
export function usePropertyWarningTip(warning: PropertyWarning | undefined) {
  const { t } = useTranslation(["propertyTypeConfig", "propertyCell"]);
  if (!warning) return "";
  return warning === "rollupTargetType" ? t("propertyTypeConfig:rollupTargetTypeChangedTip")
    : t(warning === "rollupClosed" ? "propertyCell:relationDatabaseClosed" : "propertyCell:formulaDatabaseClosed");
}

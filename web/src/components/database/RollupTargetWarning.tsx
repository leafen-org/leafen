import { useTranslation } from "react-i18next";
import { WarningIcon } from "@/icons/leafen/automationIcons";
import styles from "./RollupTargetWarning.module.css";

/**
 * The yellow ⚠ after a rollup's name, in a table's head and a row page's
 * property list, while its rolled-up property has another type than the one
 * it was set up against (rollupTargetType.ts): 20px, 6px after the name.
 */
export function RollupTargetTypeMark({ place }: { place: "head" | "row" }) {
  return <span className={styles.mark} data-place={place} data-rollup-target-type-changed="" aria-hidden="true">
    <WarningIcon size="regular" />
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

/** What a rollup's name tip says while its rolled-up property's type changed. */
export function useRollupTargetTypeTip(warned: boolean) {
  const { t } = useTranslation("propertyTypeConfig");
  return warned ? t("rollupTargetTypeChangedTip") : "";
}

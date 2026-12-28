import { useTranslation } from "react-i18next";
import styles from "./databaseSheet";

/**
 * Where a formula's or rollup's value goes once worked out: a grey bar while
 * a database it is worked out from is on its way (computedReach.ts), so what
 * stands there reads as no value yet rather than as 0 or nothing. In a
 * table's cell it stands where the value will, a number's at the end; `short`
 * after a calculation's name, in the table's foot.
 */
export function ComputedWaitMark({ short }: { short?: boolean }) {
  const { t } = useTranslation("propValue");
  return <span className={styles.computedWaitMark} role="img" aria-label={t("computing")} data-computed-waiting data-short={short || undefined} />;
}

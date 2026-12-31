import { useTranslation } from "react-i18next";
import { displayDateTime } from "@/lib/displayDate";
import styles from "./AppHookOrganizations.module.css";

/**
 * How many calls a webhook's address refused in the last days, and when and
 * why the last of them (internal/outbound/hook_refusals.go): a sender given the
 * wrong secret hears it alone, so the administrator reads it here. A reason a
 * newer server has says its code.
 */
export function AppHookRefused({ count, last, why }: { count?: number; last?: string | number; why?: string }) {
  const { t } = useTranslation("serverConsole");
  if (!count || !last) return null;
  return (
    <span className={styles.failed} data-app-hook-refused={why}>
      {t("apps.hooks.refused", { count, date: displayDateTime(last), reason: t(`apps.hooks.refusedWhy.${why}`, { defaultValue: why ?? "" }) })}
    </span>
  );
}

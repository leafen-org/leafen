import { useTranslation } from "react-i18next";
import styles from "./MyTasksPage.module.css";

/** Over "내 작업"'s view, on its page and in Home's widget: the person's own views couldn't be read, the one shown is in their place (myTaskViewsKept.ts). */
export function MyTaskViewsFailed({ inCard, onRead }: { inCard: boolean; onRead(): void }) {
  const { t } = useTranslation("myTasks");
  return (
    <p className={styles.viewsFailed} role="status" data-my-tasks-views-failed data-in-card={inCard || undefined}>
      <span>{t("viewsFailed")}</span>
      <button type="button" className={styles.emptyLink} onClick={onRead}>{t("tryAgain")}</button>
    </p>
  );
}

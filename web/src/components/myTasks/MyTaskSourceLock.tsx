import { LockIcon } from "@/icons/leafen";
import styles from "./MyTasksPage.module.css";

/**
 * The small filled lock at the foot of a task's source icon, for a database
 * on a page only the reader opens.
 */
export function MyTaskSourceLock() {
  return <span className={styles.sourceLock} data-my-task-source-lock>
    <LockIcon size="badge" weight="fill" aria-hidden="true" />
  </span>;
}

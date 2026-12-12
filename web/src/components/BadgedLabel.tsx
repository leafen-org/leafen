import type { ReactNode } from "react";
import styles from "./BadgedLabel.module.css";

/**
 * A row's name with a mark after it, "프레젠테이션 모드 [베타]": the name and the mark each a box of its own in a
 * row. Read out, the row says them as two words ("프레젠테이션 모드 베타"); a
 * mark set inline after the name ran into it in the desktop app ("הצגהבטא").
 * A long name gives way alone and the mark stays whole. Without a mark, the name.
 */
export function BadgedLabel({ label, badge, badgeClassName }: {
  label: ReactNode;
  badge?: string;
  /** The mark's look, the menu's own (RowMenu's itemBadge, the phone sheet's badge). */
  badgeClassName: string;
}) {
  if (!badge) return <span>{label}</span>;
  return (
    <span className={styles.badged}>
      <span className={styles.name}>{label}</span>
      <span className={`${styles.mark} ${badgeClassName}`}>{badge}</span>
    </span>
  );
}

import type { MouseEvent, ReactNode } from "react";
import { ArrowUpRightIcon, ChevronDown, ChevronRight } from "@/icons/leafen";
import { dimmedRowTip } from "@/lib/dimmedRowTips";
import styles from "./viewSettingsSheet";

/** A row of a view's settings: its mark, its name, its value in gray and, where it opens more, "›". */
export function DatabaseViewSettingsItem({ icon, label, meta, metaIcon, metaLinked = false, next = true, disabled, dimmed, marker, expanded, onClick }: {
  /** A map's "높이" has none, an empty one keeping its place. */
  icon?: ReactNode;
  label: string;
  meta?: string;
  /** Its value's own icon before it: "데이터베이스"'s source icon (✅ 작업 트래커). */
  metaIcon?: ReactNode;
  /** Its value is another database's source, "↗" before it. */
  metaLinked?: boolean;
  next?: boolean;
  disabled?: boolean;
  /** Why it is dimmed, said in the tip beside it (dimmedRowTips.ts); a key finds it there, and a press does nothing. */
  dimmed?: string;
  marker?: string; /** Its menu is open: the row stays lit and its "›" turns down. */ expanded?: boolean;
  onClick?(event: MouseEvent<HTMLButtonElement>): void;
}) {
  return (
    <button type="button" className={styles.item} disabled={disabled} aria-disabled={dimmed ? true : undefined} {...dimmedRowTip(dimmed)}
      data-view-setting={marker} aria-expanded={expanded} onClick={dimmed ? undefined : onClick}>
      {icon ? <span className={styles.itemIcon} aria-hidden="true">{icon}</span> : null}
      <span className={styles.itemLabel} data-view-setting-name={meta ? marker === "database" ? "one-line" : "beside-value" : undefined}>{label}</span>
      {meta ? <span className={styles.itemMeta} data-sheet-value={next ? "" : undefined}>
        {metaLinked ? <ArrowUpRightIcon size="page" className={styles.itemMetaArrow} aria-hidden="true" /> : null}
        {metaIcon ? <span className={styles.itemMetaIcon} aria-hidden="true">{metaIcon}</span> : null}{meta}</span> : null}
      {next && !disabled && !dimmed /* a dimmed row has no "›", for a locked database and a read-only guest alike */ ? expanded ? <ChevronDown size="small" aria-hidden="true" /> : <ChevronRight size="small" aria-hidden="true" /> : null}
    </button>
  );
}

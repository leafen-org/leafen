import type { CSSProperties, ReactNode } from "react";
import { StatusCompleteIcon, StatusInProgressIcon, StatusToDoIcon } from "@/icons/leafen";
import { chipStyle } from "./colors";
import type { StatusStage } from "./propertyStatusPolicy";
import styles from "./StatusGroupLabel.module.css";
import { ownWords } from "@/lib/textDirection";

const MARKS = { todo: StatusToDoIcon, inProgress: StatusInProgressIcon, complete: StatusCompleteIcon };

const accent = (color?: string) => `var(--c-accent-${color && color !== "default" ? color : "gray"})`;

/**
 * A status group's name where a view shows a status by its groups, board
 * and grouping settings do: no chip, the group's 20px mark and then its
 * name, both in the group's colour, weight 500.
 */
export function StatusGroupLabel({ stage, color, label }: { stage: StatusStage; color?: string; label: string }) {
  const Mark = MARKS[stage];
  return (
    <span className={styles.label} style={{ "--status-group-color": accent(color) } as CSSProperties} data-status-group={stage}>
      <Mark size="regular" aria-hidden="true" data-status-mark="" />
      <span className={styles.name}>{label}</span>
    </span>
  );
}

/**
 * A status option's group title: a 20px pill with an 8px dot in the option's
 * colour 7px in, the name 5px after it.
 */
function StatusOptionChip({ color, label }: { color?: string; label: string }) {
  return (
    <span className={styles.option} style={{ ...chipStyle(color), "--status-group-color": accent(color) } as CSSProperties}
      data-status-option-chip="" {...ownWords()}>{label}</span>
  );
}

/**
 * A group's name a person gave it — an option's, a page's — where a view's
 * head shows it: its words read their own way under a right-to-left screen
 * and are cut at their own end (ownWords), as a cell's.
 */
export function GroupWords({ className, children }: { className?: string; children: ReactNode }) {
  return <span className={className} {...ownWords()}>{children}</span>;
}

/** A group's title when it is a status's group or option, else null for the caller's own. */
export function statusGroupTitle(group: { statusStage?: StatusStage; statusOption?: boolean; color?: string }, label: string): ReactNode {
  if (group.statusStage) return <StatusGroupLabel stage={group.statusStage} color={group.color} label={label} />;
  if (group.statusOption) return <StatusOptionChip color={group.color} label={label} />;
  return null;
}

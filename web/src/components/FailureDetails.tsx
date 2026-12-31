import type { HTMLAttributes } from "react";
import styles from "./FailureDetails.module.css";

/**
 * What went wrong in the words of the program that said so — English, for
 * whoever looks into it — folded under a "자세히" (`label`). The screen's own
 * words, with what the person can do, are never this line: they stand above it.
 */
export function FailureDetails({ failure, label, ...data }: {
  failure: string;
  label: string;
} & HTMLAttributes<HTMLDetailsElement>) {
  return (
    <details {...data} className={styles.details}>
      <summary>{label}</summary>
      <code lang="en" dir="ltr">{failure}</code>
    </details>
  );
}

import { useState, type ReactNode } from "react";
import styles from "./BackupFailureNotice.module.css";

/**
 * A band's words. On a phone they keep to three lines (BackupFailureNotice.module.css):
 * words longer still end there in "…", and a press on them shows them whole, as
 * another takes them back. Elsewhere they are whole already, and their title says
 * them under the pointer.
 */
export function BandWords({ text }: { text: string }) {
  const [whole, setWhole] = useState(false);
  return (
    <span className={styles.text} title={text} data-whole={whole ? "" : undefined} onClick={() => setWhole((shown) => !shown)}>
      {text}
    </span>
  );
}

/** A band's buttons and its close, kept together: on a phone they go under its words as one when they would crowd them. */
export function BandControls({ children }: { children: ReactNode }) {
  return <span className={styles.controls}>{children}</span>;
}

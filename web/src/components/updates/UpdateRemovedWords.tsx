import type { PageUpdateRemovedWords } from "@/lib/pageUpdateWords";
import { RichTextLine } from "../database/RichTextCellText";
import styles from "./UpdateRemovedWords.module.css";

/** The words a changed line took out, before those it put in (lib/pageUpdateWords.ts). */
export function UpdateRemovedWords({ removed, removedSpans }: PageUpdateRemovedWords) {
  if (!removed) return null;
  return <span className={styles.removed} data-removed=""><RichTextLine text={removed} spans={removedSpans} /></span>;
}

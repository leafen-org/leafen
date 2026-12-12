import { ReturnKeyIcon } from "@/icons/leafen";
import styles from "./SearchRowEnter.module.css";

/**
 * The Enter sign "↵" at a search row's end. Search keeps its room on
 * every row and never shows it on a found or visited page — not on the chosen
 * row, under the pointer or after the arrows: the room only ends the title and its place 50px
 * before the row's end. It points back as the screen reads (styles.css,
 * `arrow-elbow-down-left`).
 */
export function SearchRowEnter() {
  return (
    <span className={styles.enter} data-search-row-enter="" aria-hidden="true">
      <ReturnKeyIcon size="tiny" />
    </span>
  );
}

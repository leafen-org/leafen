// Which way a list is ordered, beside the name of what it goes by.
import { Icon } from "../icons";

export function SortArrow({ descending }: { descending: boolean }) {
  return (
    <span className={`sort-arrow${descending ? " down" : ""}`} aria-hidden>
      <Icon name="back" size={18} />
    </span>
  );
}

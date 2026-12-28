import type { ViewType } from "@/lib/types";
import { viewTypesInParts } from "@/lib/menuChoiceParts";
import { MenuPartTitle } from "../MenuPartTitle";
import styles from "./viewTypeParts.module.css";

/**
 * The shapes a grid of them offers, in their parts (viewTypesInParts): the
 * tiles in order, and what stands over each part's first, across the grid:
 * its name. A part with none goes on in the row of the part before it.
 */
export function viewTypeTiles<Type extends ViewType>(types: readonly Type[]) {
  const parts = viewTypesInParts(types);
  return {
    items: parts.flatMap((part) => part.rows),
    over(type: Type) {
      const part = parts.findIndex(({ rows }) => rows[0] === type);
      if (part < 0) return null;
      const title = parts[part].title;
      return title ? <MenuPartTitle name={title} className={`${styles.over} ${part > 0 ? styles.later : ""}`} /> : null;
    },
  };
}

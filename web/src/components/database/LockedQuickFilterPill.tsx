import type { ReactNode } from "react";
import { i18next } from "@/i18n";
import type { DbProperty, ViewFilter } from "@/lib/types";
import { ownWords } from "@/lib/textDirection";
import { isDateFilterProperty } from "./DateFilterEditor";
import { PropertyIcon } from "./PropertyIcon";
import styles from "./DatabaseQuickFilterBar.module.css";

/**
 * A filter the view keeps as its own rule, as the Sprint board's current
 * sprint: dimmed and opening nothing, and saying why in the dark tip under it
 * as the pointer rests on it or presses it.
 */
export function LockedQuickFilterPill({ filter, property, summary }: {
  filter: ViewFilter;
  property: DbProperty;
  /** What it keeps, as a pill says it. */
  summary: ReactNode;
}) {
  return (
    // Its own tip, no browser title over its cut words beside it (overflowTitles.ts): the tip alone.
    <span className={styles.pill} data-locked-rule={filter.propertyId} data-date-words={isDateFilterProperty(property) || undefined} role="button" aria-disabled="true"
      data-icon-tip={i18next.t("databaseView:lockedFilterTip")} data-tip-on-press data-own-tip>
      <PropertyIcon property={property} size="small" />
      <span><span {...ownWords()}>{property.name}</span>{summary}</span>
    </span>
  );
}

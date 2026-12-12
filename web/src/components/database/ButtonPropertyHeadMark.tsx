import type { GraphProperty } from "@/contentGraph";
import type { DbProperty } from "@/lib/types";
import { WarningTriangleIcon } from "@/icons/leafen";
import { automationActionsProblem } from "@/components/automation/automationActionsProblem";
import { databaseButtonActions } from "@/lib/databaseButtonConfig";
import styles from "./ButtonPropertyHeadMark.module.css";

/**
 * Whether a button property's column head ends in "⚠": while any of its
 * actions lacks what it needs — a formula that can't run among them, read
 * against its database's properties where they are given. Its editor saves an
 * added or removed action at once (DatabaseButtonActionsEditor), so the mark
 * comes as the action does.
 */
export function buttonPropertyUnfinished(property: GraphProperty, properties?: readonly DbProperty[]) {
  const actions = property.type === "button" ? databaseButtonActions(property) : [];
  return actions.length > 0 && automationActionsProblem(actions, "database_button", properties) !== null;
}

/** That "⚠" after the column's name. */
export function ButtonPropertyHeadMark() {
  return <span className={styles.mark} aria-hidden="true" data-button-property-unfinished><WarningTriangleIcon size="regular" /></span>;
}

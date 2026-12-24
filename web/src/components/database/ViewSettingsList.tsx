import { Fragment, type ReactNode } from "react";
import { arrangeMenu, type MenuLine } from "@/lib/menuOrder";
import { StructureIcon } from "@/icons/leafen/databaseIcons";
import { MenuPartTitle, menuPartTitle } from "../MenuPartTitle";
import { DatabaseViewSettingsItem } from "./DatabaseViewSettingsItem";
import styles from "./viewSettingsSheet";

/** A row of a view's settings, by its line's name; nothing where the view has no such row now. */
export type ViewSettingsRow = readonly [line: MenuLine, row: ReactNode];

const shownRows = (rows: readonly ViewSettingsRow[]) => rows.filter(([, row]) => Boolean(row));

/** The lines "구조와 원본 ›" holds. */
const STRUCTURE: ReadonlySet<MenuLine> = new Set(["convert-type", "more-settings", "source", "data-sources", "lock"]);

/** The rows of a database's structure and sources among a view's settings, in their order. */
export function structureRows(rows: readonly ViewSettingsRow[]): ViewSettingsRow[] {
  return arrangeMenu("viewStructure", shownRows(rows).filter(([line]) => STRUCTURE.has(line)), ([line]) => line).flatMap((part) => part.rows);
}
/**
 * A view's settings as its panel, popover and phone's sheet list them
 * (menuOrder's "viewSettings"): what changes in this view alone, then what
 * changes in every view of the database, whose structure and sources stand
 * behind one row, "구조와 원본 ›" (`onStructure`) — a lone one of them in its
 * place, there being nothing to fold.
 */
export function ViewSettingsList({ rows, onStructure }: { rows: readonly ViewSettingsRow[]; onStructure(): void }) {
  const folded = structureRows(rows);
  const listed = folded.length < 2 ? shownRows(rows) : [
    ...shownRows(rows).filter(([line]) => !STRUCTURE.has(line)),
    ["structure", <DatabaseViewSettingsItem icon={<StructureIcon size="regular" />} label={menuPartTitle("structure")} marker="structure" onClick={onStructure} />] as const,
  ];
  const parts = arrangeMenu("viewSettings", listed, ([line]) => line);
  return parts.map(({ title, rows: own }, part) => (
    <Fragment key={own[0][0]}>
      {part > 0 ? <div className={styles.divider} /> : null}
      {title && parts.length > 1 ? <MenuPartTitle name={title} className={styles.section} /> : null}
      {own.map(([line, row]) => <Fragment key={line}>{row}</Fragment>)}
    </Fragment>
  ));
}

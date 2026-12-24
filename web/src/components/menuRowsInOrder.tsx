import { Fragment, isValidElement, type ReactElement, type ReactNode } from "react";
import { arrangeMenu, type MenuLayoutName, type MenuLine } from "@/lib/menuOrder";
import { NativeMenuSeparator } from "@/lib/nativeActionMenu";
import styles from "./RowMenu.module.css";

/** A menu's rows, each an element named by its line (its key), as its layout lists them, a divider between its parts. */
export function menuRowsInOrder(menu: MenuLayoutName, rows: readonly ReactNode[]): ReactNode {
  const shown = rows.filter((row): row is ReactElement => isValidElement(row));
  return arrangeMenu(menu, shown, (row) => row.key as MenuLine).map((part, index) => (
    <Fragment key={part.rows[0].key}>
      {index > 0 ? <NativeMenuSeparator className={styles.divider} /> : null}
      {part.rows}
    </Fragment>
  ));
}

/** A menu's rows drawn part by part, `divider` between two. */
export function MenuPartRows<Row>({ parts, divider, children }: {
  parts: readonly { rows: readonly Row[] }[]; divider: ReactNode; children(row: Row): ReactNode;
}) {
  return <>{parts.map((part, index) => <Fragment key={index}>{index > 0 ? divider : null}{part.rows.map(children)}</Fragment>)}</>;
}

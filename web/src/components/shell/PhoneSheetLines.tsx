import { Fragment, isValidElement, type ReactNode } from "react";
import { arrangeMenu, type MenuLayoutName, type MenuLine } from "@/lib/menuOrder";
import { PhoneSheetGroup } from "./PhoneSheet";

/** A row of a menu's sheet, by its line's name; nothing where the menu has no such row now. */
export type PhoneSheetLine = readonly [line: MenuLine, row: ReactNode];

/**
 * A menu's rows in a phone's sheet: in the order its menu on a computer has
 * (menuOrder), each part a group of the sheet, `label` over the first. A row
 * that is a group of its own, as the fonts' tiles, stands as it is.
 */
export function PhoneSheetLines({ menu, label, lines }: { menu: MenuLayoutName; label?: ReactNode; lines: readonly PhoneSheetLine[] }) {
  const shown = lines.filter(([, row]) => Boolean(row));
  return arrangeMenu(menu, shown, ([line]) => line).map(({ rows }, index) => {
    const [line, first] = rows[0];
    if (rows.length === 1 && isValidElement(first) && first.type === PhoneSheetGroup) return <Fragment key={line}>{first}</Fragment>;
    return (
      <PhoneSheetGroup key={line} label={index === 0 ? label : undefined}>
        {rows.map(([name, row]) => <Fragment key={name}>{row}</Fragment>)}
      </PhoneSheetGroup>
    );
  });
}

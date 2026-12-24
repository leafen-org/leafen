// A menu's rows drawn as its layout lists them, and a row of buttons or a
// window's rows in theirs (menuOrder.ts): the screens say what each row is,
// never where it stands.
import { Fragment, type ReactNode } from "react";
import { listInParts, type ListPart } from "@leafen/shared-web/menuOrder";

import { arrangeMenu, type MenuLine, type MenuName } from "./menuOrder";
import type { Words } from "./words";

/** The line between two parts of a menu. */
export const MenuLineBetween = () => <div className="m-menu-line" role="separator" />;

/** What can stand there, those that aren't (false, null, "") left out. */
const there = <Name extends string>(shown: { readonly [name in Name]?: ReactNode }) =>
  (Object.entries(shown) as [Name, ReactNode][]).filter(([, row]) => row !== undefined && row !== null && typeof row !== "boolean" && row !== "");

/** A menu's rows, each by its line, a line between its parts and a part's own name over it. */
export function MenuParts({ t, menu, rows }: { t: Words; menu: MenuName; rows: { readonly [line in MenuLine]?: ReactNode } }) {
  return arrangeMenu(menu, there(rows), ([line]) => line).map((part, at) => (
    <Fragment key={part.rows[0][0]}>
      {at > 0 && <MenuLineBetween />}
      {part.title && <div className="m-menu-group">{t(part.title)}</div>}
      {part.rows.map(([line, row]) => <Fragment key={line}>{row}</Fragment>)}
    </Fragment>
  ));
}

/** What is shown by its name, in the order `list` names it. */
export function inOrder<Item extends string>(list: readonly Item[], shown: { readonly [item in Item]: ReactNode }): ReactNode[] {
  return list.map((item) => <Fragment key={item}>{shown[item]}</Fragment>);
}

/** The same in the parts `list` names, a part with nothing in it left out, `between` drawn between two. */
export function InParts<Item extends string>({ list, shown, between }: { list: readonly ListPart<Item, never>[]; shown: { readonly [item in Item]: ReactNode }; between: ReactNode }) {
  return partsOf(list, shown).map((part, at) => <Fragment key={part.key}>{at > 0 && between}{part.rows}</Fragment>);
}

/** The parts themselves, each with its first item's name for its key. */
export function partsOf<Item extends string>(list: readonly ListPart<Item, never>[], shown: { readonly [item in Item]: ReactNode }): { key: Item; rows: ReactNode[] }[] {
  return listInParts<[Item, ReactNode], Item>(list, there(shown), ([item]) => item)
    .map((part) => ({ key: part.rows[0][0], rows: part.rows.map(([item, row]) => <Fragment key={item}>{row}</Fragment>) }));
}

// What can be done with a field from an item's "필드 옵션": how the table
// shows it — the items ordered by it, filtered and grouped by it, the name
// kept in sight as it scrolls across (the primary field's alone, which can't
// be hidden or moved), hidden, its words wrapped —, its window and a new one
// beside it, being told when it changes — and the task tracking taken off.
import { useState, type ReactNode } from "react";

import * as I from "../icons";
import { MenuParts } from "../MenuParts";
import { Submenu, SubmenuRow } from "../Submenu";
import { useList } from "./Cell";
import "./fieldDialog.css";
import { canTell, tells } from "./fieldKinds";
import { isTask, type Column } from "./model";

/** What the list's screen does for a field's menu; those it can't are left out. */
export type FieldActions = {
  edit?: (column: Column) => void;
  sort: (column: Column, descending: boolean) => void;
  frozen: boolean;
  freeze?: (on: boolean) => void;
  wrapped: (column: Column) => boolean;
  wrap: (column: Column, on: boolean) => void;
  hide: (column: Column) => void;
  // Grouping by it, for a field items can be grouped by.
  canGroup: (column: Column) => boolean;
  group: (column: Column) => void;
  removeTasks?: () => void;
  // A new field put beside it, to its right or left; the view filtered by it.
  insert?: (column: Column, right: boolean) => void;
  filter: (column: Column) => void;
  notify?: (column: Column, where: "channel" | "mine" | "manage") => void;
  // Whether the people put in it hear of it, for a field of people.
  tell?: (column: Column, on: boolean) => void;
  // Deleting it, from its head, for a field that can go.
  remove?: () => void;
};

/** A field's lines, in a submenu at the item's menu and under its head. The
 * column that tracks what is done has those that fit it alone: being told, the order, the grouping
 * and taking the tracking off. */
export function FieldLines(props: { column: Column; fields: FieldActions; run: (then: () => void) => void }) {
  const { t } = useList();
  const { column, fields, run } = props;
  const [sub, setSub] = useState("");
  const line = <div className="m-menu-line" role="separator" />;
  const one = (words: string, then: () => void, icon?: ReactNode, checked?: boolean, danger = false) => (
    <button type="button" role={checked === undefined ? "menuitem" : "menuitemcheckbox"} aria-checked={checked} className={danger ? "m-danger" : undefined} onClick={(event) => (event.stopPropagation(), run(then))}>
      {icon}
      <span>{words}</span>
      {checked && <I.Check size={16} />}
    </button>
  );
  const nested = (key: string, words: string, icon: ReactNode, lines: ReactNode) => (
    <SubmenuRow open={sub === key} onOpen={() => setSub(key)} onClose={() => setSub("")} row={<>{icon}<span>{words}</span><I.CaretRight size={14} /></>}>
      <Submenu>{lines}</Submenu>
    </SubmenuRow>
  );
  const primary = column.is_primary_column;
  const notify = fields.notify;
  const done = column.type === "todo_completed";
  return (
    <>
      <MenuParts t={t} menu="field" rows={{
        sort: nested("sort", t("sortField"), <I.Sort size={16} />, (
          <>
            {one(t("sortUp"), () => fields.sort(column, false), <I.ArrowUp size={16} />)}
            {one(t("sortDown"), () => fields.sort(column, true), <I.ArrowDown size={16} />)}
          </>
        )),
        filter: !primary && !done && one(t("filterField"), () => fields.filter(column), <I.Sliders size={16} />),
        group: !primary && fields.canGroup(column) && one(t("groupByField"), () => fields.group(column), <I.Board size={16} />),
        freeze: primary && fields.freeze && one(t("freezeField"), () => fields.freeze!(!fields.frozen), <I.Pin size={16} />, fields.frozen),
        "hide-field": !primary && !done && one(t("hideField"), () => fields.hide(column), <I.EyeOff size={16} />),
        wrap: !done && one(t("wrapField"), () => fields.wrap(column, !fields.wrapped(column)), <I.Undo size={16} />, fields.wrapped(column)),
        edit: !done && fields.edit && one(t("editField"), () => fields.edit!(column), <I.Edit size={16} />),
        insert: !primary && !done && fields.insert && nested("insert", t("insertField"), <I.Plus size={16} />, (
          <>
            {one(t("insertFieldLeft"), () => fields.insert!(column, false), <I.ArrowLeft size={16} />)}
            {one(t("insertFieldRight"), () => fields.insert!(column, true), <I.ArrowRight size={16} />)}
          </>
        )),
        notify: notify && nested("notify", t("fieldNotify"), <I.Bell size={16} />, (
          <>
            {one(t("fieldNotifyChannel"), () => notify(column, "channel"), <I.Hash size={16} />)}
            {one(t("fieldNotifyMine"), () => notify(column, "mine"), <I.Bell size={16} />)}
            {line}
            {one(t("fieldNotifyManage"), () => notify(column, "manage"))}
          </>
        )),
        tells: fields.tell && canTell(column) && (
          <div className="m-field-tells">
            <label>
              <I.Bell size={16} /><span>{t("notifyNamed")}</span>
              <input type="checkbox" role="switch" checked={tells(column)} onClick={(event) => event.stopPropagation()} onChange={(event) => fields.tell!(column, event.target.checked)} />
            </label>
            <small>{t("notifyNamedHelp")}</small>
          </div>
        ),
        remove: !primary && isTask(column) && fields.removeTasks && one(t("removeTaskField"), fields.removeTasks, <I.Trash size={16} />, undefined, true),
        delete: !primary && !isTask(column) && fields.remove && one(t("deleteField"), fields.remove, <I.Trash size={16} />, undefined, true),
      }} />
      {primary && (
        <>
          {line}
          <p className="m-menu-note">{t("primaryFieldNote")}</p>
        </>
      )}
    </>
  );
}

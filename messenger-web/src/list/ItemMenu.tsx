// What can be done with an item, as Slack's menu has it: at the pointer that
// asked (a right-click on its line) and in its own window — opening it, a
// comment, its link, sharing it | a copy, its history | what the reader hears
// of it and a reminder about it (ItemNotes) | the cell copied and pasted |
// moving it up or down among its own, the field of the cell it was asked on
// (FieldMenu) | putting it away or deleting it.
import { useState, type ReactNode } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import * as I from "../icons";
import { Submenu, SubmenuRow } from "../Submenu";
import { AtPointer } from "../Under";
import { useList } from "./Cell";
import { FieldLines, type FieldActions } from "./FieldMenu";
import { NotifyRow, RemindRow, useItemNotes } from "./ItemNotes";
import { textOf, type Column, type Item } from "./model";
import { askTalk } from "./talkAsk";
import type { ListEdits } from "./useListData";

export function ItemMenu(props: {
  item: Item;
  edits: ListEdits;
  open?: (item: Item) => void;
  at?: { x: number; y: number };
  // Those it moves among, in order: the list's items, or its parent's subtasks.
  siblings?: Item[];
  column?: Column;
  fields?: FieldActions;
  // What is on the clipboard put in the cell, or in the cells from it on.
  paste?: (item: Item, column: Column, across: boolean) => void;
  onClose: () => void;
}) {
  const { item, edits, open, onClose, column } = props;
  const list = useList();
  const { t } = list;
  const [sub, setSub] = useState("");
  const notes = useItemNotes(item.id, onClose);
  const one = (words: string, run: () => void, Icon?: typeof I.Plus, danger = false) => (
    <button type="button" role="menuitem" className={danger ? "m-danger" : undefined} onClick={(event) => (event.stopPropagation(), onClose(), run())}>
      {Icon && <Icon size={16} />}
      <span>{words}</span>
    </button>
  );
  const line = <div className="m-menu-line" role="separator" />;
  const nested = (key: string, words: string, lines: ReactNode, className = "") => (
    <SubmenuRow open={sub === key} onOpen={() => setSub(key)} onClose={() => setSub("")} row={<><span>{words}</span><I.CaretRight size={14} /></>}>
      <Submenu className={`m-submenu-right ${className}`.trim()}>{lines}</Submenu>
    </SubmenuRow>
  );
  const siblings = props.siblings ?? [];
  const place = siblings.findIndex((other) => other.id === item.id);
  // Up: after the one two above it, or first; down: after the one below it.
  const up = place > 0 ? () => void edits.move(item, siblings[place - 2]?.id ?? "", item.parent_record_id ?? undefined) : null;
  const down = place >= 0 && place < siblings.length - 1 ? () => void edits.move(item, siblings[place + 1]!.id, item.parent_record_id ?? undefined) : null;
  const link = `${list.link}${list.link.includes("?") ? "&" : "?"}record_id=${encodeURIComponent(item.id)}`;
  const copy = (of: Column) => void copyText(textOf(of, item, list.named)).then((copied) => copied && list.say(t("cellCopied")));
  const paste = props.paste;
  const lines = (
    <>
      {open && one(t("openItem"), () => open(item), I.SidePane)}
      {open && one(t("addComment"), () => (askTalk(item.id), open(item)), I.Thread)}
      {one(t("copyItemLink"), () => void copyText(link).then((copied) => copied && list.say(t("linkCopied"))), I.LinkIcon)}
      {one(t("shareItemMenu"), () => list.shareItem(item), I.Forward)}
      {line}
      {one(t("duplicateItem"), () => void edits.addItem([], { copy: item.id }))}
      {one(t("seeItemHistory"), () => list.historyOf(item))}
      {line}
      <NotifyRow notes={notes} open={sub === "notify"} onOpen={() => setSub("notify")} onClose={() => setSub("")} />
      <RemindRow item={item} notes={notes} open={sub === "remind"} onOpen={() => setSub("remind")} onClose={() => setSub("")} />
      {column && (
        <>
          {line}
          {one(t("copy"), () => copy(column))}
          {paste && nested("paste", t("pasteWord"), (
            <>
              {one(t("pasteIntoCell"), () => paste(item, column, false))}
              {one(t("pasteAcrossCells"), () => paste(item, column, true))}
            </>
          ))}
        </>
      )}
      {(up || down || (column && props.fields)) && line}
      {(up || down) && nested("move", t("moveItemTo"), (
        <>
          {up && one(t("itemMoveUp"), up, I.ArrowUp)}
          {down && one(t("itemMoveDown"), down, I.ArrowDown)}
        </>
      ))}
      {column && props.fields && nested("field", t("itemFieldOptions"), <FieldLines column={column} fields={props.fields} run={(then) => (onClose(), then())} />, "m-field-menu")}
      {line}
      {one(t("archiveItem"), () => void edits.archive([item.id], true))}
      {one(t("deleteItem"), () => void edits.remove([item.id]), undefined, true)}
    </>
  );
  // "사용자 지정..." asks for its time in a window of its own, the menu gone.
  if (notes.asking) return notes.asking;
  if (props.at) return <AtPointer at={props.at} label={t("itemMenu")} className="m-item-menu" onClose={onClose}>{lines}</AtPointer>;
  return (
    <>
      <div className="m-menu-catch" role="presentation" onClick={(event) => (event.stopPropagation(), onClose())} />
      <div className="m-menu m-item-menu" role="menu">{lines}</div>
    </>
  );
}

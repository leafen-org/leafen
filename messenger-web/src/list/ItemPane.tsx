// An item in a window of its own at the list's right: its name, its task done
// or not, "코멘트 추가" (its thread, ItemTalk), every field of it, its
// subtasks, and the items before and after it.
import { useState } from "react";

import type { useComments } from "../Comments";
import * as I from "../icons";
import { CellEditor, CellView, editable, pressed, useList } from "./Cell";
import { FieldDialog } from "./FieldDialog";
import { ItemTalk } from "./ItemTalk";
import { takeTalk } from "./talkAsk";
import { ItemMenu } from "./ItemMenu";
import { HOLDS, isTask, primaryOf, type Column, type Item } from "./model";
import type { ListEdits } from "./useListData";

export function ItemPane(props: {
  item: Item;
  // Opened to have its name written, as one just made is.
  naming?: boolean;
  parent?: Item;
  columns: Column[];
  tasks: boolean;
  subtasks: Item[];
  edits: ListEdits;
  at: number;
  count: number;
  onStep: (by: number) => void;
  open: (item: Item) => void;
  // A field more, made in a small window at "필드 추가".
  onAddField?: (column: Partial<Column>) => Promise<boolean>;
  // The list's comments, those of this item among them.
  file: string;
  owner: boolean;
  comments: ReturnType<typeof useComments>;
  onClose: () => void;
}) {
  const list = useList();
  const { t } = list;
  const { item, columns, edits } = props;
  const [menu, setMenu] = useState<"" | "head" | "talk">("");
  const [talking, setTalking] = useState(() => takeTalk(props.item.id));
  const [editing, setEditing] = useState(() => (props.naming ? primaryOf(props.columns).id : ""));
  const [adding, setAdding] = useState(false);
  const name = primaryOf(columns);
  const completed = props.tasks ? columns.find((column) => column.type === "todo_completed") : undefined;
  const done = completed && item.cells[completed.id] !== undefined;
  const fields = columns.filter((column) => !column.is_primary_column && column.type !== "todo_completed" && (props.tasks || !isTask(column)));
  const field = (column: Column) => {
    const may = list.writes && editable(column);
    if (editing === column.id) return <CellEditor column={column} item={item} onDone={() => setEditing("")} />;
    if (pressed(column))
      return <input
        type="checkbox"
        checked={item.cells[column.id] !== undefined}
        disabled={!list.writes}
        aria-label={column.name}
        onChange={(event) => void list.save(item, column, { checkbox: event.target.checked }, event.target.checked ? true : undefined)}
      />;
    const empty = item.cells[column.id] === undefined && HOLDS[column.type] !== "" && HOLDS[column.type] !== "vote";
    return (
      <div
        className="m-item-value"
        role={may ? "button" : undefined}
        tabIndex={may ? 0 : undefined}
        onClick={() => may && setEditing(column.id)}
        onKeyDown={(event) => may && event.key === "Enter" && event.target === event.currentTarget && setEditing(column.id)}
      >
        {empty ? <span className="m-cell-blank">{t("emptyField")}</span> : <CellView column={column} item={item} whole />}
      </div>
    );
  };
  if (talking)
    return <ItemTalk item={item} columns={columns} file={props.file} owner={props.owner} comments={props.comments} onBack={() => setTalking(false)} onClose={props.onClose} />;
  const talks = props.comments.at(item.id)[0];
  return (
    <aside className="m-item-pane" aria-label={t("itemWord")}>
      <div className="m-dialog-head">
        <h2>{t("itemWord")}</h2>
        {list.writes && (
          <span className="m-menu-holder">
            <button type="button" className="m-icon-button" aria-label={t("itemMenu")} aria-expanded={menu === "head"} onClick={() => setMenu(menu === "head" ? "" : "head")}><I.Kebab size={18} /></button>
            {menu === "head" && <ItemMenu item={item} edits={edits} onClose={() => setMenu("")} />}
          </span>
        )}
        <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
      </div>
      <div className="m-item-body">
        {props.parent && <button type="button" className="m-cell-link" onClick={() => props.open(props.parent!)}><I.CaretLeft size={12} /> <CellView column={name} item={props.parent} /></button>}
        <div className="m-item-name" data-done={done ? "" : undefined}>
          {editing === name.id ? (
            <CellEditor column={name} item={item} onDone={() => setEditing("")} />
          ) : (
            <h3 onClick={() => list.writes && setEditing(name.id)}>{item.cells[name.id] === undefined ? <span className="m-cell-blank">{t("untitledItem")}</span> : <CellView column={name} item={item} whole />}</h3>
          )}
        </div>
        {completed && list.writes && (
          <button type="button" className={`m-item-wide ${done ? "m-green" : "m-outline"}`} aria-pressed={Boolean(done)} onClick={() => void list.save(item, completed, { checkbox: !done }, done ? undefined : true)}>
            <I.CheckCircle size={16} /> {t(done ? "completedWord" : "markComplete")}
          </button>
        )}
        <div className="m-item-talk-row">
          <button type="button" className="m-item-wide m-outline" onClick={() => setTalking(true)}>
            <I.Thread size={16} /> {talks ? t("commentCount", { count: 1 + talks.replies.length }) : t("addComment")}
          </button>
          {list.writes && (
            <span className="m-menu-holder">
              <button type="button" className="m-outline m-item-talk-menu" aria-label={t("itemMenu")} aria-expanded={menu === "talk"} onClick={() => setMenu(menu === "talk" ? "" : "talk")}><I.Kebab size={16} /></button>
              {menu === "talk" && <ItemMenu item={item} edits={edits} onClose={() => setMenu("")} />}
            </span>
          )}
        </div>
        <dl className="m-item-fields">
          {fields.map((column) => (
            <div key={column.id}>
              <dt>{column.name}</dt>
              <dd>{field(column)}</dd>
            </div>
          ))}
        </dl>
        {props.onAddField && (
          <span className="m-menu-holder m-item-more-holder">
            <button type="button" className="m-plain m-item-more" aria-expanded={adding} onClick={() => setAdding(!adding)}><I.Plus size={14} /> {t("addField")}</button>
            {adding && <FieldDialog t={t} onClose={() => setAdding(false)} onSave={props.onAddField} />}
          </span>
        )}
        {!item.parent_record_id && (
          <>
            <h4>{t("subtasks")}</h4>
            <ul className="m-item-subtasks">
              {props.subtasks.map((subtask) => (
                <li key={subtask.id}>
                  {completed && <input
                    type="checkbox"
                    checked={subtask.cells[completed.id] !== undefined}
                    disabled={!list.writes}
                    aria-label={t("markComplete")}
                    onChange={(event) => void list.save(subtask, completed, { checkbox: event.target.checked }, event.target.checked ? true : undefined)}
                  />}
                  <button type="button" onClick={() => props.open(subtask)}>{subtask.cells[name.id] === undefined ? <span className="m-cell-blank">{t("untitledItem")}</span> : <CellView column={name} item={subtask} />}</button>
                </li>
              ))}
            </ul>
            {list.writes && <button type="button" className="m-plain m-item-more" onClick={() => void edits.addItem([], { parent: item.id }).then((made) => made && props.open({ id: made } as Item))}><I.Plus size={14} /> {t("addSubtask")}</button>}
          </>
        )}
      </div>
      <div className="m-item-foot">
        <small>{t("itemOf", { at: props.at + 1, count: props.count })}</small>
        <button type="button" className="m-icon-button" aria-label={t("previousItem")} disabled={props.at <= 0} onClick={() => props.onStep(-1)}><I.CaretUp size={14} /></button>
        <button type="button" className="m-icon-button" aria-label={t("nextItem")} disabled={props.at >= props.count - 1} onClick={() => props.onStep(1)}><I.Caret size={14} /></button>
      </div>
    </aside>
  );
}

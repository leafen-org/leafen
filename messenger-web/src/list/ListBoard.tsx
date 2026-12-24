// A list as a board: a column of cards to each of what its items are grouped
// by, a card dragged to another taking what that one says.
import { useState } from "react";

import * as I from "../icons";
import { CellView, useList } from "./Cell";
import { GroupMark } from "./GroupMark";
import { many, primaryOf, words, type Column, type Group, type Item } from "./model";

export function ListBoard(props: {
  by: Column;
  columns: Column[];
  completed?: Column;
  groups: Group[];
  open: (item: Item) => void;
  opened?: string;
  onAdd: (group: string) => Promise<string | null>;
}) {
  const list = useList();
  const { t } = list;
  const { by } = props;
  const [dragging, setDragging] = useState<{ item: Item; from: string } | null>(null);
  const [over, setOver] = useState<string | null>(null);
  const name = primaryOf(props.columns);
  const shown = props.columns.filter((column) => !column.is_primary_column && column.id !== by.id);
  const drop = (to: string) => {
    setOver(null);
    if (!dragging || dragging.from === to) return;
    const { item, from } = dragging;
    if (by.type === "checkbox" || by.type === "completed" || by.type === "todo_completed") return void list.save(item, by, { checkbox: to === "true" }, to === "true" ? true : undefined);
    if (by.type === "rating") return void list.save(item, by, { rating: to ? [Number(to)] : [] }, to ? [Number(to)] : undefined);
    const held = many(by) ? words(item.cells[by.id]).filter((one) => one !== from && one !== to) : [];
    const next = to ? [...held, to] : held;
    void list.save(item, by, { [by.type.includes("select") ? "select" : "user"]: next }, next.length > 0 ? next : undefined);
  };
  return (
    <div className="m-board">
      {props.groups.map((group) => (
        <section
          key={group.key}
          className="m-board-column"
          aria-label={group.label}
          data-over={over === group.key ? "" : undefined}
          onDragOver={(event) => dragging && (event.preventDefault(), setOver(group.key))}
          onDragLeave={(event) => !event.currentTarget.contains(event.relatedTarget as Node | null) && setOver(null)}
          onDrop={(event) => (event.preventDefault(), drop(group.key))}
        >
          <header>
            <GroupMark group={group} />
            <small>{group.items.length}</small>
          </header>
          <div className="m-board-cards">
            {group.items.map((item) => (
              <article
                key={item.id}
                className="m-board-card"
                data-open={props.opened === item.id ? "" : undefined}
                tabIndex={0}
                draggable={list.writes}
                onDragStart={(event) => (event.dataTransfer.setData("text/plain", item.id), setDragging({ item, from: group.key }))}
                onDragEnd={() => (setDragging(null), setOver(null))}
                onClick={() => props.open(item)}
                onKeyDown={(event) => event.key === "Enter" && event.target === event.currentTarget && props.open(item)}
              >
                <strong data-done={props.completed && item.cells[props.completed.id] !== undefined ? "" : undefined}>
                  {item.cells[name.id] === undefined ? <span className="m-cell-blank">{t("untitledItem")}</span> : <CellView column={name} item={item} />}
                </strong>
                {shown.filter((column) => item.cells[column.id] !== undefined).map((column) => (
                  <div key={column.id} title={column.name} className="m-cell-value"><CellView column={column} item={item} /></div>
                ))}
              </article>
            ))}
            {list.writes && (
              <button type="button" className="m-board-add" onClick={() => void props.onAdd(group.key).then((made) => made && props.open({ id: made } as Item))}><I.Plus size={14} /> {t("addItem")}</button>
            )}
          </div>
        </section>
      ))}
    </div>
  );
}

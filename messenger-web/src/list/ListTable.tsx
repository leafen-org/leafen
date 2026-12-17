// A list as a table: its columns' heads, a line to each item with its
// subtasks folded under it, and a line to add one — under their groups when
// the view has them. Only the lines in sight are drawn, so a long list moves
// as a short one does. The arrows move among the cells, Enter changes one.
import { prefNow } from "../myPrefs";
import { useEffect, useLayoutEffect, useRef, useState, type DragEvent, type KeyboardEvent, type ReactNode } from "react";

import * as I from "../icons";
import type { Words } from "../words";
import { CellEditor, CellView, ChoiceChip, editable, pressed, useList } from "./Cell";
import { HOLDS, type Column, type Group, type Item, type View } from "./model";
import type { ListEdits } from "./useListData";

const LINE = 37;
const WIDTH = 180;
const NAME_WIDTH = 320;

type Row = { kind: "group"; group: Group } | { kind: "item"; item: Item; group: string; depth: 0 | 1 } | { kind: "add"; group: string };

export function ListTable(props: {
  view: View;
  columns: Column[];
  completed?: Column;
  items: Item[];
  groups: Group[] | null;
  children: Map<string, Item[]>;
  edits: ListEdits;
  open: (item: Item) => void;
  opened?: string;
  head: (column: Column) => ReactNode;
  addColumn?: ReactNode;
  onAdd: (group: string, name?: string) => Promise<string | null>;
  onWidth: (column: Column, width: number) => void;
  sorted: boolean;
}) {
  const list = useList();
  const { t } = list;
  const { view, columns, edits } = props;
  const box = useRef<HTMLDivElement>(null);
  const [seen, setSeen] = useState({ top: 0, height: 800 });
  const [shut, setShut] = useState<Set<string>>(new Set());
  const [unfolded, setUnfolded] = useState<Set<string>>(new Set());
  const [at, setAt] = useState<{ item: string; column: string } | null>(null);
  // The group whose new item is being named.
  const [naming, setNaming] = useState<string | null>(null);
  const [editing, setEditing] = useState<{ start?: string } | null>(null);
  const [menu, setMenu] = useState("");
  const [over, setOver] = useState("");
  const [dragging, setDragging] = useState("");
  const [width, setWidth] = useState<{ column: string; width: number } | null>(null);

  const rows: Row[] = [];
  const under = (items: Item[], group: string) => {
    for (const item of items) {
      rows.push({ kind: "item", item, group, depth: 0 });
      if (unfolded.has(item.id)) for (const child of props.children.get(item.id) ?? []) rows.push({ kind: "item", item: child, group, depth: 1 });
    }
    if (list.writes) rows.push({ kind: "add", group });
  };
  if (props.groups)
    for (const group of props.groups) {
      if (group.items.length === 0 && group.key === "") continue;
      rows.push({ kind: "group", group });
      if (!shut.has(group.key)) under(group.items, group.key);
    }
  else under(props.items, "");
  // The column's heads scroll with the lines; the first line starts under them.
  useLayoutEffect(() => {
    const page = box.current;
    if (!page) return;
    const look = () => setSeen({ top: page.scrollTop, height: page.clientHeight });
    look();
    page.addEventListener("scroll", look, { passive: true });
    const sized = new ResizeObserver(look);
    sized.observe(page);
    return () => {
      page.removeEventListener("scroll", look);
      sized.disconnect();
    };
  }, []);
  const first = Math.max(0, Math.floor(seen.top / LINE) - 12);
  const last = Math.min(rows.length, Math.ceil((seen.top + seen.height) / LINE) + 12);

  const widths = new Map((view.columns ?? []).map((column) => [column.id, column.width]));
  const wide = (column: Column) => (width?.column === column.id ? width.width : (widths.get(column.id) ?? (column.is_primary_column ? NAME_WIDTH : WIDTH)));
  const grid = { gridTemplateColumns: `${columns.map((column) => `${wide(column)}px`).join(" ")} minmax(48px, 1fr)` };

  const lines = rows.filter((row): row is Row & { kind: "item" } => row.kind === "item");
  const step = (down: number, right: number) => {
    if (!at) return;
    const line = lines.findIndex((row) => row.item.id === at.item);
    const column = columns.findIndex((one) => one.id === at.column);
    const next = lines[Math.min(Math.max(line + down, 0), lines.length - 1)];
    const beside = columns[Math.min(Math.max(column + right, 0), columns.length - 1)];
    if (next && beside) setAt({ item: next.item.id, column: beside.id });
  };
  // What is chosen is kept in sight.
  useEffect(() => {
    const page = box.current;
    const place = rows.findIndex((row) => row.kind === "item" && row.item.id === at?.item);
    if (!page || place < 0) return;
    const top = place * LINE;
    if (top < page.scrollTop) page.scrollTop = top;
    else if (top + 2 * LINE > page.scrollTop + page.clientHeight) page.scrollTop = top + 2 * LINE - page.clientHeight;
  }, [at?.item]);
  const focus = () => box.current?.focus({ preventScroll: true });
  const change = (item: Item, column: Column, start?: string) => {
    if (!list.writes || !editable(column)) return;
    if (pressed(column)) {
      const on = item.cells[column.id] === undefined;
      void list.save(item, column, { checkbox: on }, on ? true : undefined);
      return;
    }
    setEditing({ start });
  };
  const onKeyDown = (event: KeyboardEvent) => {
    if (!at || editing || event.target !== box.current || event.metaKey || event.ctrlKey || event.altKey) return;
    // 전체 키보드 모드 (환경설정 › 접근성): Tab goes on to the next control.
    if (event.key === "Tab" && prefNow("list_keyboard") === "full") return;
    const item = lines.find((row) => row.item.id === at.item)?.item;
    const column = columns.find((one) => one.id === at.column);
    if (!item || !column) return;
    if (event.key === "ArrowDown") step(1, 0);
    else if (event.key === "ArrowUp") step(-1, 0);
    else if (event.key === "ArrowRight" || (event.key === "Tab" && !event.shiftKey)) step(0, 1);
    else if (event.key === "ArrowLeft" || (event.key === "Tab" && event.shiftKey)) step(0, -1);
    else if (event.key === "Enter") change(item, column);
    else if (event.key === " ") props.open(item);
    else if (event.key === "Escape") setAt(null);
    else if ((event.key === "Backspace" || event.key === "Delete") && list.writes && editable(column)) clear(item, column);
    else if (event.key.length === 1 && list.writes && ["rich_text", "number", "email", "phone", "link"].includes(HOLDS[column.type] ?? "")) change(item, column, event.key);
    else return;
    event.preventDefault();
    event.stopPropagation();
  };
  const clear = (item: Item, column: Column) => {
    const holds = HOLDS[column.type]!;
    if (item.cells[column.id] !== undefined) void list.save(item, column, { [holds]: holds === "checkbox" ? false : [] }, undefined);
  };
  const resize = (column: Column, from: number) => {
    const start = wide(column);
    let now = start;
    const move = (event: PointerEvent) => setWidth({ column: column.id, width: (now = Math.max(80, start + event.clientX - from)) });
    const up = () => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", up);
      setWidth(null);
      if (now !== start) props.onWidth(column, Math.round(now));
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", up);
  };
  const drop = (event: DragEvent, item: Item) => {
    event.preventDefault();
    setOver("");
    const moved = props.items.find((one) => one.id === dragging);
    if (!moved || moved.id === item.id) return;
    const down = moved.position < item.position;
    const before = props.items[props.items.findIndex((one) => one.id === item.id) - 1];
    void edits.move(moved, down ? item.id : (before?.id ?? ""));
  };

  const line = (row: Row & { kind: "item" }) => {
    const { item, depth } = row;
    const subtasks = props.children.get(item.id) ?? [];
    const done = props.completed && item.cells[props.completed.id] !== undefined;
    return (
      <div
        key={`${row.group}|${item.id}`}
        role="row"
        className="m-list-line"
        style={grid}
        data-done={done ? "" : undefined}
        data-open={props.opened === item.id ? "" : undefined}
        data-over={over === item.id ? "" : undefined}
        onDragOver={(event) => dragging && depth === 0 && (event.preventDefault(), setOver(item.id))}
        onDragLeave={() => setOver((now) => (now === item.id ? "" : now))}
        onDrop={(event) => drop(event, item)}
      >
        {columns.map((column) => {
          const chosen = at?.item === item.id && at.column === column.id;
          const name = column.is_primary_column;
          return (
            <div
              key={column.id}
              role="gridcell"
              className={`m-cell${name ? " m-cell-name" : ""}`}
              aria-selected={chosen}
              data-depth={name ? depth : undefined}
              onClick={() => {
                focus();
                if (chosen && editing) return;
                setAt({ item: item.id, column: column.id });
                setEditing(null);
                if (editable(column)) change(item, column);
              }}
            >
              {name && list.writes && depth === 0 && !props.sorted && !props.groups && (
                <span className="m-list-grip" draggable aria-label={t("moveItem")} onDragStart={(event) => (event.dataTransfer.setData("text/plain", item.id), setDragging(item.id))} onDragEnd={() => setDragging("")}>⠿</span>
              )}
              {name && (
                <button
                  type="button"
                  className="m-list-fold"
                  aria-label={t("subtasks")}
                  aria-expanded={unfolded.has(item.id)}
                  data-some={subtasks.length > 0 ? "" : undefined}
                  disabled={subtasks.length === 0}
                  onClick={(event) => {
                    event.stopPropagation();
                    setUnfolded((now) => {
                      const next = new Set(now);
                      if (!next.delete(item.id)) next.add(item.id);
                      return next;
                    });
                  }}
                >
                  {subtasks.length > 0 && <I.CaretRight size={10} />}
                </button>
              )}
              {name && props.completed && (
                <button
                  type="button"
                  role="checkbox"
                  className="m-list-done"
                  aria-checked={Boolean(done)}
                  disabled={!list.writes}
                  aria-label={t("markComplete")}
                  onClick={(event) => (event.stopPropagation(), void list.save(item, props.completed!, { checkbox: !done }, done ? undefined : true))}
                >
                  {done && <I.Check size={12} />}
                </button>
              )}
              {chosen && editing ? (
                <CellEditor
                  column={column}
                  item={item}
                  start={editing.start}
                  onDone={(next) => {
                    setEditing(null);
                    focus();
                    if (next) step(1, 0);
                  }}
                />
              ) : pressed(column) ? (
                <input type="checkbox" tabIndex={-1} readOnly checked={item.cells[column.id] !== undefined} disabled={!list.writes} aria-label={column.name} />
              ) : (
                <span className="m-cell-value">
                  <CellView column={column} item={item} />
                  {name && item.cells[column.id] === undefined && <span className="m-cell-blank">{t("untitledItem")}</span>}
                  {!name && item.cells[column.id] === undefined && <BlankMark column={column} />}
                </span>
              )}
              {name && !(chosen && editing) && (
                <span className="m-list-own">
                  <button type="button" className="m-outline m-small" onClick={(event) => (event.stopPropagation(), props.open(item))}>{t("openItem")}</button>
                  {list.writes && (
                    <span className="m-menu-holder">
                      <button type="button" className="m-icon-button" aria-label={t("itemMenu")} aria-expanded={menu === item.id} onClick={(event) => (event.stopPropagation(), setMenu(menu === item.id ? "" : item.id))}><I.Kebab size={16} /></button>
                      {menu === item.id && <ItemMenu item={item} edits={edits} open={props.open} onClose={() => setMenu("")} />}
                    </span>
                  )}
                </span>
              )}
            </div>
          );
        })}
        <div className="m-cell" />
      </div>
    );
  };

  return (
    <div className="m-list-table" ref={box} role="grid" tabIndex={0} aria-rowcount={rows.length} onKeyDown={onKeyDown}>
      <div className="m-list-line m-list-heads" role="row" style={grid}>
        {columns.map((column) => (
          <div key={column.id} role="columnheader" className="m-list-head">
            {props.head(column)}
            {list.writes && <span className="m-list-size" role="presentation" onPointerDown={(event) => (event.preventDefault(), resize(column, event.clientX))} />}
          </div>
        ))}
        <div className="m-list-head">{props.addColumn}</div>
      </div>
      <div style={{ height: first * LINE }} />
      {rows.slice(first, last).map((row) =>
        row.kind === "item" ? (
          line(row)
        ) : row.kind === "group" ? (
          <div key={`g${row.group.key}`} className="m-list-line m-list-group">
            <button type="button" aria-expanded={!shut.has(row.group.key)} onClick={() => setShut((now) => {
              const next = new Set(now);
              if (!next.delete(row.group.key)) next.add(row.group.key);
              return next;
            })}>
              <I.Caret size={12} />
              {row.group.color ? <ChoiceChip choice={{ value: row.group.key, label: row.group.label, color: row.group.color }} /> : <strong>{row.group.label}</strong>}
              <small>{row.group.items.length}</small>
            </button>
          </div>
        ) : (
          <div key={`a${row.group}`} className="m-list-line m-list-add">
            {naming === row.group ? (
              <NewItem t={t} onName={(name) => void props.onAdd(row.group, name)} onClose={() => setNaming(null)} />
            ) : (
              <button type="button" onClick={() => setNaming(row.group)}><I.Plus size={14} /> {t("addItem")}</button>
            )}
          </div>
        ),
      )}
      <div style={{ height: (rows.length - last) * LINE }} />
    </div>
  );
}

/** What an empty cell of a person or a date shows, faint, as Slack's: the
 * kind of value it waits for. */
function BlankMark({ column }: { column: Column }) {
  const holds = HOLDS[column.type];
  if (holds === "user" && !column.type.endsWith("_by")) return <span className="m-cell-mark"><I.Person size={16} /></span>;
  if (holds === "date" && !column.type.endsWith("_time")) return <span className="m-cell-mark"><I.Calendar size={16} /></span>;
  return null;
}

/** The line a new item is named on: there as it is asked for, and again for
 * the next one once this one is named. */
function NewItem({ t, onName, onClose }: { t: Words; onName: (name: string) => void; onClose: () => void }) {
  const [name, setName] = useState("");
  const give = () => {
    if (name.trim()) onName(name.trim());
    setName("");
  };
  return (
    <input
      autoFocus
      className="m-list-new"
      aria-label={t("untitledItem")}
      placeholder={t("untitledItem")}
      value={name}
      onChange={(event) => setName(event.target.value)}
      onBlur={() => (give(), onClose())}
      onKeyDown={(event) => {
        event.stopPropagation();
        if (event.nativeEvent.isComposing) return;
        if (event.key === "Enter") name.trim() ? give() : onClose();
        else if (event.key === "Escape") (setName(""), onClose());
      }}
    />
  );
}

/** What can be done with an item, in the table and in its own window. */
export function ItemMenu({ item, edits, open, onClose }: { item: Item; edits: ListEdits; open?: (item: Item) => void; onClose: () => void }) {
  const { t } = useList();
  const one = (words: string, run: () => void, danger = false) => (
    <button type="button" role="menuitem" className={danger ? "m-danger" : undefined} onClick={(event) => (event.stopPropagation(), onClose(), run())}><span>{words}</span></button>
  );
  return (
    <>
      <div className="m-menu-catch" role="presentation" onClick={(event) => (event.stopPropagation(), onClose())} />
      <div className="m-menu m-item-menu" role="menu">
        {open && one(t("openItem"), () => open(item))}
        {one(t("duplicateItem"), () => void edits.addItem([], { copy: item.id }))}
        {!item.parent_record_id && one(t("insertItemBelow"), () => void edits.addItem([], { after: item.id }))}
        <div className="m-menu-line" role="separator" />
        {one(t("archiveItem"), () => void edits.archive([item.id], true))}
        {one(t("deleteItem"), () => void edits.remove([item.id]), true)}
      </div>
    </>
  );
}

// A list as a table: its columns' heads, a line to each item (its subtasks open
// in the item's pane), and a line to add one — under their groups when the view
// has them. Only the lines in sight are drawn, so a long list moves as a short
// one does. The arrows move among the cells, with ⇧ choose more of them, Enter
// changes one.
import { prefNow } from "../myPrefs";
import { useEffect, useRef, useState, type DragEvent, type KeyboardEvent, type ReactNode, type RefObject } from "react";
import { aheadKey, backKey, inlineSign } from "@leafen/shared-web/readingSides";

import { shortcutCode } from "../keyboardLayout";

import * as I from "../icons";
import { CellEditor, CellView, editable, given, pressed, useList } from "./Cell";
import { columnInSight } from "./columnInSight";
import { GroupMark } from "./GroupMark";
import type { FieldActions } from "./FieldMenu";
import { BlankMark, NewItem } from "./LineParts";
import { HOLDS, widthOf, type Column, type Group, type Item, type View } from "./model";
import { ItemMenu } from "./ItemMenu";
import { useLineWindow } from "./lineWindow";
import { pasteInto } from "./paste";
import "./listFields.css";
import type { CellChange, ListEdits } from "./useListData";

// A line 48 high, the heads' 44.
const LINE = 48;

type Row = { kind: "group"; group: Group } | { kind: "item"; item: Item; group: string } | { kind: "add" | "new"; group: string };
// An item "항목 추가" made: its group — or, under another (⇧Enter), that one —,
// whether its name is written in at once, its ID once the server gives it, what
// was typed in its stand-in meanwhile, and how that ended, if it did.
type Making = { group: string; after?: string; turn: number; edit: boolean; id: string | null; typed: string; ended?: "next" | "kept" | "dropped" };
const keyOf = (row: Row) => (row.kind === "item" ? `${row.group}|${row.item.id}` : row.kind === "group" ? `g${row.group.key}` : `${row.kind === "new" ? "n" : "a"}${row.group}`);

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
  onAdd: (group: string, name?: string, after?: string) => Promise<string | null>;
  onWidth: (column: Column, width: number) => void;
  // A field dragged by its head onto another's, to stand there (not the primary one).
  onMove?: (column: Column, onto: Column) => void;
  sorted: boolean;
  // What a cell's "필드 옵션" does with its field.
  fields?: FieldActions;
  // Given the way to its first item's name, the keys going on from there.
  toFirst?: RefObject<() => void>;
}) {
  const list = useList();
  const { t } = list;
  const { view, columns, edits } = props;
  const box = useRef<HTMLDivElement>(null);
  const [shut, setShut] = useState<Set<string>>(new Set());
  // The cell chosen, and the one the choice runs to from it (⇧ and the arrows), itself when null.
  const [at, putAt] = useState<{ item: string; column: string } | null>(null);
  const [to, setTo] = useState<{ item: string; column: string } | null>(null);
  const setAt = (next: { item: string; column: string } | null) => (putAt(next), setTo(null));
  // The item "항목 추가" makes, until it is named in its own line.
  const [made, setMade] = useState<Making | null>(null);
  const turns = useRef(0);
  const [editing, setEditing] = useState<{ start?: string } | null>(null);
  // The item whose menu is open, and where it was asked for (a right-click on its line).
  const [menu, setMenu] = useState("");
  const [pointed, setPointed] = useState({ x: 0, y: 0 });
  // The field of the cell it was asked for on, for its "필드 옵션".
  const [menuColumn, setMenuColumn] = useState("");
  const [over, setOver] = useState("");
  const [dragging, setDragging] = useState("");
  const [width, setWidth] = useState<{ column: string; width: number } | null>(null);
  // The field whose head is dragged, and the head it is over.
  const [moving, setMoving] = useState("");
  const [headOver, setHeadOver] = useState("");

  const rows: Row[] = [];
  const under = (items: Item[], group: string) => {
    // The item being made stands in "항목 추가"'s line until it is named in its own.
    for (const item of items) {
      if (item.id !== made?.id) rows.push({ kind: "item", item, group });
      if (made?.after === item.id && made.group === group) rows.push({ kind: "new", group });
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
  // Wrapped words make lines of their own heights, each measured as it is drawn.
  const wraps = new Set((view.columns ?? []).filter((column) => column.should_wrap_text).map((column) => column.id));
  // The column's heads scroll with the lines; the first line starts under them.
  const sight = useLineWindow(box, rows.map(keyOf), LINE, wraps.size > 0);
  const { first, last } = sight;

  const widths = new Map((view.columns ?? []).map((column) => [column.id, column.width]));
  const wide = (column: Column) => (width?.column === column.id ? width.width : (widths.get(column.id) ?? widthOf(column, Boolean(props.completed))));
  // The table is as wide as its fields, in a frame: each line 4 in from the frame's sides, out of its first and last fields.
  const grid = { gridTemplateColumns: columns.map((column, at) => `${wide(column) - (at === 0 ? 4 : 0) - (at === columns.length - 1 ? 4 : 0)}px`).join(" ") };
  // A group's and "항목 추가"'s lines run as far as the items' do, scrolled across too.
  const across = { width: columns.reduce((sum, column) => sum + wide(column), 0) };
  // The first and the last item of a run of them (under the heads, a group's line or before "항목 추가"): the frame's rounded corners.
  const ends = new Map<string, string>();
  rows.forEach((row, at) => {
    if (row.kind !== "item") return;
    const end = [rows[at - 1]?.kind !== "item" && "top", rows[at + 1]?.kind !== "item" && "end"].filter(Boolean).join(" ");
    if (end) ends.set(`${row.group}|${row.item.id}`, end);
  });

  const lines = rows.filter((row): row is Row & { kind: "item" } => row.kind === "item");
  const placeOf = (one: { item: string; column: string }) => ({ line: lines.findIndex((row) => row.item.id === one.item), column: columns.findIndex((column) => column.id === one.column) });
  // The cell so far from one, within the table.
  const beside = (one: { item: string; column: string }, down: number, right: number) => {
    const from = placeOf(one);
    const next = lines[Math.min(Math.max(from.line + down, 0), lines.length - 1)];
    const column = columns[Math.min(Math.max(from.column + right, 0), columns.length - 1)];
    return next && column ? { item: next.item.id, column: column.id } : one;
  };
  const step = (down: number, right: number) => at && setAt(beside(at, down, right));
  // The cells chosen: all between the first and the one the choice runs to, by their items and fields.
  const between = (one: number, other: number) => [Math.min(one, other), Math.max(one, other) + 1] as const;
  const [from, till] = at && to ? [placeOf(at), placeOf(to)] : [null, null];
  const range = from && till && {
    items: lines.slice(...between(from.line, till.line)).map((row) => row.item.id),
    columns: columns.slice(...between(from.column, till.column)).map((column) => column.id),
  };
  const isChosen = (item: Item, column: Column) => (range ? rangeAt(item, column) !== undefined : at?.item === item.id && at.column === column.id);
  // The sides of the choice's frame a cell of it has; undefined for one outside it.
  const rangeAt = (item: Item, column: Column): string | undefined => {
    if (!range?.items.includes(item.id) || !range.columns.includes(column.id)) return undefined;
    return [range.items[0] === item.id && "top", range.items.at(-1) === item.id && "bottom", range.columns[0] === column.id && "start", range.columns.at(-1) === column.id && "end"].filter(Boolean).join(" ");
  };
  // What is chosen is kept in sight.
  useEffect(() => {
    const page = box.current;
    const place = rows.findIndex((row) => row.kind === "item" && row.item.id === (to ?? at)?.item);
    if (!page || place < 0) return;
    const top = sight.startOf(place);
    const end = top + sight.sizeOf(place) + LINE;
    if (top < page.scrollTop) page.scrollTop = top;
    else if (end > page.scrollTop + page.clientHeight) page.scrollTop = end - page.clientHeight;
  }, [at?.item, to?.item]);
  useEffect(() => {
    const column = (to ?? at)?.column;
    if (column && box.current) columnInSight(box.current, column, Boolean(view.stick_column_left));
  }, [at?.column, to?.column]);
  const focus = () => box.current?.focus({ preventScroll: true });
  if (props.toFirst)
    props.toFirst.current = () => {
      const [line, column] = [lines[0], columns[0]];
      if (line && column) (setAt({ item: line.item.id, column: column.id }), focus());
    };
  // The item chosen gone, the one in its place now is chosen, with the keys going on from there.
  const place = at ? placeOf(at).line : -1;
  const stood = useRef(0);
  useEffect(() => {
    if (place >= 0) stood.current = place;
    if (place >= 0 || !at) return;
    const next = lines[Math.min(stood.current, lines.length - 1)];
    setAt(next ? { item: next.item.id, column: at.column } : null);
    setEditing(null);
  }, [place, at]);
  // A new item: made at once, empty, and kept, named or not — "항목 추가"
  // leaves its name chosen, Enter on the last item's name goes on writing the
  // next one's. Its line shows as it is pressed; once the server has made it,
  // its name's cell takes over with what was typed meanwhile.
  const begin = (group: string, edit: boolean, after?: string) => {
    const turn = ++turns.current;
    setAt(null);
    setEditing(null);
    setMade({ group, after, turn, edit, id: null, typed: "" });
    void props.onAdd(group, undefined, after).then((id) => setMade((now) => (now?.turn !== turn ? now : id ? { ...now, id } : null)));
  };
  const primary = columns.find((column) => column.is_primary_column);
  useEffect(() => {
    if (!made?.id) return;
    const item = props.items.find((one) => one.id === made.id);
    const left = made.ended === "kept" || made.ended === "next";
    if (!item && !left) return;
    setMade(null);
    if (!primary) return;
    if (left) {
      const named = made.typed.trim() ? given(primary, made.typed) : null;
      if (named) void list.save(item ?? ({ id: made.id, cells: {} } as Item), primary, named.given, named.shown);
      if (made.ended === "next") begin(made.group, true, made.after && made.id);
      return;
    }
    setAt({ item: made.id, column: primary.id });
    setEditing(made.ended !== "dropped" && (made.edit || made.typed) ? { start: made.typed } : null);
    focus();
  }, [made, props.items]);
  const change = (item: Item, column: Column, start?: string) => {
    if (!list.writes || !editable(column)) return;
    if (pressed(column)) {
      const on = item.cells[column.id] === undefined;
      void list.save(item, column, { checkbox: on }, on ? true : undefined);
      return;
    }
    setEditing({ start });
  };
  // Its menu, at a cell of it, by a key: under the cell.
  const menuAt = (item: Item, column: Column) => {
    const cell = box.current?.querySelector('[role="gridcell"][aria-selected="true"]')?.getBoundingClientRect();
    if (!cell) return;
    setPointed({ x: cell.left, y: cell.bottom });
    setMenuColumn(column.id);
    setMenu(item.id);
  };
  const onKeyDown = (event: KeyboardEvent) => {
    if (!at || editing || event.target !== box.current) return;
    const command = event.metaKey || event.ctrlKey;
    // The way each arrow goes: across, by the side the language reads from.
    const ways: Record<string, [number, number]> = { ArrowDown: [1, 0], ArrowUp: [-1, 0], [aheadKey()]: [0, 1], [backKey()]: [0, -1] };
    const arrow = ways[event.key];
    const took = () => (event.preventDefault(), event.stopPropagation());
    if (command) {
      // ⌘Z takes back what the reader last changed in the list and ⇧⌘Z does it again; ⇧⌘↑ ⇧⌘↓ choose up to the first item or down to the last.
      if (event.altKey) return;
      if (shortcutCode(event.nativeEvent) === "KeyZ" && list.takeBack && list.writes) list.takeBack(event.shiftKey);
      else if (event.shiftKey && arrow?.[0]) setTo(beside(to ?? at, arrow[0] * lines.length, 0));
      else return;
      return took();
    }
    if (event.altKey && event.key !== "Enter") return;
    // 전체 키보드 모드 (환경설정 › 접근성): Tab goes on to the next control.
    if (event.key === "Tab" && prefNow("list_keyboard") === "full") return;
    const row = lines.find((one) => one.item.id === at.item);
    const item = row?.item;
    const column = columns.find((one) => one.id === at.column);
    if (!item || !column) return;
    // ⌥Enter opens the item, ⇧Enter adds one under it, ⇧ and an arrow choose
    // more cells, Home and End go to its row's ends, Page Up and Page Down a
    // page of rows, F2 writes in the cell as Enter, ⇧F10 opens the item's menu.
    if (event.altKey) props.open(item);
    else if (event.key === "ContextMenu" || (event.shiftKey && event.key === "F10")) list.writes && menuAt(item, column);
    else if (event.shiftKey && event.key === "Enter") list.writes && begin(row.group, true, item.id);
    else if (event.shiftKey && arrow) setTo(beside(to ?? at, ...arrow));
    else if (event.key === "Home" || event.key === "End") step(0, event.key === "Home" ? -columns.length : columns.length);
    else if (event.key === "PageUp" || event.key === "PageDown") step(Math.max(1, Math.floor((box.current?.clientHeight ?? 0) / 36)) * (event.key === "PageUp" ? -1 : 1), 0);
    else if (event.key === "F2") change(item, column);
    else if (arrow) step(...arrow);
    else if (event.key === "Tab") step(0, event.shiftKey ? -1 : 1);
    else if (event.key === "Enter") change(item, column);
    else if (event.key === " ") props.open(item);
    else if (event.key === "Escape") to ? setTo(null) : setAt(null);
    else if ((event.key === "Backspace" || event.key === "Delete") && list.writes) clear();
    else if (event.key.length === 1 && list.writes && editable(column) && ["rich_text", "number", "email", "phone", "link"].includes(HOLDS[column.type] ?? "")) change(item, column, event.key);
    else return;
    took();
  };
  // Every cell chosen that holds something the reader may change, emptied together.
  const clear = () => {
    const changes: CellChange[] = lines.flatMap(({ item }) =>
      columns.filter((column) => isChosen(item, column) && editable(column) && item.cells[column.id] !== undefined).map((column) => {
        const holds = HOLDS[column.type]!;
        return { item, column, given: { [holds]: holds === "checkbox" ? false : [] }, shown: undefined };
      }));
    if (changes.length) void list.saveCells(changes);
  };
  const resize = (column: Column, from: number) => {
    const start = wide(column);
    let now = start;
    const move = (event: PointerEvent) => setWidth({ column: column.id, width: (now = Math.max(80, start + (event.clientX - from) * inlineSign())) });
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
    const { item } = row;
    const subtasks = props.children.get(item.id) ?? [];
    const done = props.completed && item.cells[props.completed.id] !== undefined;
    return (
      <div
        key={keyOf(row)}
        data-line={keyOf(row)}
        role="row"
        className="m-list-line"
        style={grid}
        data-done={done ? "" : undefined}
        data-ends={ends.get(`${row.group}|${item.id}`)}
        data-open={props.opened === item.id ? "" : undefined}
        data-over={over === item.id ? "" : undefined}
        onContextMenu={(event) => {
          if (!list.writes) return;
          event.preventDefault();
          const column = columns.find((one) => one.id === (event.target as Element).closest("[data-column]")?.getAttribute("data-column"));
          // The cell it was asked on is chosen, unless it is among those that are.
          if (column && !isChosen(item, column)) (setAt({ item: item.id, column: column.id }), setEditing(null));
          setPointed({ x: event.clientX, y: event.clientY });
          setMenuColumn(column?.id ?? "");
          setMenu(item.id);
        }}
        onDragOver={(event) => dragging && (event.preventDefault(), setOver(item.id))}
        onDragLeave={() => setOver((now) => (now === item.id ? "" : now))}
        onDrop={(event) => drop(event, item)}
      >
        {columns.map((column) => {
          const chosen = at?.item === item.id && at.column === column.id;
          const inRange = isChosen(item, column);
          const name = column.is_primary_column;
          return (
            <div
              key={column.id}
              role="gridcell"
              data-column={column.id}
              className={`m-cell${name ? " m-cell-name" : ""}`}
              data-wrap={wraps.has(column.id) ? "" : undefined}
              aria-selected={inRange}
              data-range={rangeAt(item, column)}
              onClick={() => {
                focus();
                if (chosen && editing) return;
                setAt({ item: item.id, column: column.id });
                setEditing(null);
                if (editable(column)) change(item, column);
              }}
            >
              {name && list.writes && !props.sorted && !props.groups && (
                <span className="m-list-grip" draggable aria-label={t("moveItem")} onDragStart={(event) => (event.dataTransfer.setData("text/plain", item.id), setDragging(item.id))} onDragEnd={() => setDragging("")}>⠿</span>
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
                    // Enter on the last item's name makes the next one;
                    // elsewhere it goes down.
                    if (next && name && rows[rows.findIndex((one) => keyOf(one) === keyOf(row)) + 1]?.kind === "add") begin(row.group, true);
                    else if (next) step(1, 0);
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
              {/* An item with subtasks says how many are done at its name's end, and opens its pane where they are. */}
              {name && subtasks.length > 0 && (
                <button
                  type="button"
                  className="m-list-fold"
                  aria-label={t("openSubtasks")}
                  title={t("openSubtasks")}
                  onClick={(event) => (event.stopPropagation(), props.open(item))}
                >
                  <I.Checklist size={14} />
                  {props.completed ? `${subtasks.filter((one) => one.cells[props.completed!.id] !== undefined).length}/${subtasks.length}` : subtasks.length}
                </button>
              )}
              {/* Under the pointer: "항목 열기" alone, a small mark; its menu is a right-click on the line. */}
              {name && !(chosen && editing) && (
                <span className="m-list-own">
                  <button type="button" className="m-icon-button" aria-label={t("openItem")} title={t("openItem")} onClick={(event) => (event.stopPropagation(), props.open(item))}><I.SidePane size={18} /></button>
                </span>
              )}
            </div>
          );
        })}
        {menu === item.id && (
          <ItemMenu
            item={item}
            edits={edits}
            open={props.open}
            at={pointed}
            siblings={props.items.filter((one) => !one.parent_record_id)}
            column={columns.find((one) => one.id === menuColumn)}
            fields={props.fields}
            paste={list.writes ? (into, column, across) => void pasteInto(list, lines.map((one) => one.item), columns, into, column, across) : undefined}
            onClose={() => (setMenu(""), focus())}
          />
        )}
      </div>
    );
  };

  return (
    <div className="m-list-table" ref={box} role="grid" tabIndex={0} aria-rowcount={rows.length} onKeyDown={onKeyDown} data-stick={view.stick_column_left ? "" : undefined} data-wrap={wraps.size > 0 ? "" : undefined}>
      <div className="m-list-line m-list-heads" role="row" style={grid}>
        {columns.map((column) => (
          <div key={column.id} role="columnheader" className="m-list-head" data-over={headOver === column.id ? "" : undefined}
            draggable={Boolean(props.onMove) && !column.is_primary_column}
            onDragStart={(event) => (event.dataTransfer.setData("text/plain", column.name), setMoving(column.id))}
            onDragOver={(event) => moving && moving !== column.id && (event.preventDefault(), setHeadOver(column.id))}
            onDragLeave={() => setHeadOver("")}
            onDragEnd={() => (setMoving(""), setHeadOver(""))}
            onDrop={(event) => {
              event.preventDefault();
              const from = columns.find((one) => one.id === moving);
              if (from) props.onMove?.(from, column);
              setMoving("");
              setHeadOver("");
            }}>
            {props.head(column)}
            {list.writes && <span className="m-list-size" role="presentation" onPointerDown={(event) => (event.preventDefault(), resize(column, event.clientX))} />}
          </div>
        ))}
        <div className="m-list-head m-list-head-add">{props.addColumn}</div>
      </div>
      <div style={{ height: sight.above }} />
      {rows.slice(first, last).map((row) =>
        row.kind === "item" ? (
          line(row)
        ) : row.kind === "group" ? (
          <div key={keyOf(row)} data-line={keyOf(row)} className="m-list-line m-list-group" style={across}>
            <button type="button" aria-expanded={!shut.has(row.group.key)} onClick={() => setShut((now) => {
              const next = new Set(now);
              if (!next.delete(row.group.key)) next.add(row.group.key);
              return next;
            })}>
              <I.Caret size={12} />
              <GroupMark group={row.group} />
              <small>{row.group.items.length}</small>
            </button>
          </div>
        ) : (
          <div key={keyOf(row)} data-line={keyOf(row)} className="m-list-line m-list-add" style={across}>
            {made?.group === row.group && (row.kind === "new" || !made.after) ? (
              <NewItem
                t={t}
                typed={made.typed}
                onType={(typed) => setMade((now) => now && !now.ended ? { ...now, typed } : now)}
                onEnd={(ended) => setMade((now) => now && !now.ended ? { ...now, ended } : now)}
              />
            ) : (
              <button type="button" onClick={() => begin(row.group, false)}><I.Plus size={14} /> {t("addItem")}</button>
            )}
          </div>
        ),
      )}
      <div style={{ height: sight.below }} />
    </div>
  );
}

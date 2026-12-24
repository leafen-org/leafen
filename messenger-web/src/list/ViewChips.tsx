// What a list's view keeps out, sorts by, hides and groups by, each as a chip
// on the line over the list once used or asked for from "보기 편집": "그룹화
// 기준: …", "정렬: N개", one for each filter ("단계: 진행 중"), "숨겨짐: N",
// each opening its own small window.
import { useState } from "react";

import * as I from "../icons";
import { Pick } from "../Pick";
import { emojiOf } from "../Presence";
import { Under } from "../Under";
import type { Word } from "../words";
import { useList } from "./Cell";
import { iconOf } from "./fieldKinds";
import { HOLDS, VIEWER, canGroup, operatorsOf, type Column, type Filter, type View } from "./model";
import { listed } from "../namesSaid";

export type Chip = "filter" | "sort" | "hidden" | "group";

type ChipProps = {
  view: View;
  columns: Column[];
  // The columns the view shows, in their order.
  visible: Column[];
  open: boolean;
  onOpen: (open: boolean) => void;
  onChange: (view: View) => void;
  onShown: (column: Column, shown: boolean) => void;
};

/** A chip and its window. */
function ChipButton(props: { label: string; open: boolean; onOpen: (open: boolean) => void; children: React.ReactNode }) {
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-list-chip" aria-expanded={props.open} onClick={() => props.onOpen(!props.open)}>
        {props.label} {props.open ? <I.CaretUp size={12} /> : <I.Caret size={12} />}
      </button>
      {props.open && <Under label={props.label} onClose={() => props.onOpen(false)}>{props.children}</Under>}
    </span>
  );
}

/** Fields found by the words typed over them. */
function FieldFind(props: { placeholder: Word; columns: Column[]; children: (shown: Column[]) => React.ReactNode }) {
  const { t } = useList();
  const [find, setFind] = useState("");
  const shown = props.columns.filter((column) => column.name.toLowerCase().includes(find.trim().toLowerCase()));
  return (
    <>
      <label className="m-dms-find m-list-chip-find">
        <I.Search size={14} />
        <input autoFocus value={find} placeholder={t(props.placeholder)} onChange={(event) => setFind(event.target.value)} />
      </label>
      {props.children(shown)}
    </>
  );
}

/** A chip for each filter, saying the field and what it takes, its window that
 * filter's alone; and one to add another, while there is none or it is asked
 * for from "보기 편집". */
export function FilterChip(props: ChipProps) {
  const list = useList();
  const { t } = list;
  const { view } = props;
  const filters = view.filters ?? [];
  // The filter whose window is open; none, the one that adds.
  const [at, setAt] = useState(-1);
  const open = (index: number) => (on: boolean) => (setAt(on ? index : -1), props.onOpen(on));
  // A view keeps out by its fields, not by the name the search finds by.
  const some = props.columns.filter((column) => !column.is_primary_column && column.type !== "todo_completed");
  const set = (next: Partial<Filter>) => props.onChange({ ...view, filters: filters.map((one, index) => (index === at ? { ...one, ...next } : one)) });
  const add = (column: Column) => {
    props.onChange({ ...view, filters: [...filters, { column_id: column.id, operator: operatorsOf(column)[0]!, values: [] }] });
    setAt(filters.length);
  };
  return (
    <>
      {filters.map((filter, index) => {
        const column = props.columns.find((one) => one.id === filter.column_id);
        // What a view the list has of itself keeps to is its name, not a filter of anyone's.
        if (!column || (view.built_in && column.type === "todo_completed")) return null;
        return (
          <ChipButton key={index} label={filterWords(list, column, filter)} open={props.open && at === index} onOpen={open(index)}>
            <div className="m-list-chip-body">
              {filters.length > 1 && (
                <Pick value={view.any_filter ? "any" : "all"} items={[["all", t("everyFilter")], ["any", t("anyFilter")]]} onPick={(value) => props.onChange({ ...view, any_filter: value === "any" })} />
              )}
              <div className="m-view-line">
                <select value={filter.operator} aria-label={t("operatorWord")} onChange={(event) => set({ operator: event.target.value })}>
                  {operatorsOf(column).map((operator) => <option key={operator} value={operator}>{t(`op_${operator}` as Word)}</option>)}
                </select>
                {!filter.operator.endsWith("empty") && <FilterValue column={column} values={filter.values ?? []} onChange={(values) => set({ values })} />}
              </div>
              <div className="m-menu-line" role="separator" />
              <button type="button" role="menuitem" className="m-danger" onClick={() => (open(index)(false), props.onChange({ ...view, filters: filters.filter((_, one) => one !== index) }))}>
                <I.Trash size={16} /> <span>{t("removeFilter")}</span>
              </button>
            </div>
          </ChipButton>
        );
      })}
      {(filters.length === 0 || (props.open && at < 0)) && (
        <ChipButton label={t("filterBy")} open={props.open} onOpen={open(-1)}>
          <div className="m-list-chip-body">
            <FieldFind placeholder="filterFieldsFind" columns={some}>
              {(shown) => shown.map((column) => {
                const Icon = iconOf(column);
                return <button key={column.id} type="button" role="menuitem" onClick={() => add(column)}><Icon size={16} /> <span>{column.name}</span></button>;
              })}
            </FieldFind>
          </div>
        </ChipButton>
      )}
    </>
  );
}

export function SortChip(props: ChipProps) {
  const { t } = useList();
  const { view, columns } = props;
  const sorts = view.sorts ?? [];
  // The window begins with a line whose field is still to be chosen.
  const [more, setMore] = useState(sorts.length === 0);
  const pick = (value: string, run: (id: string) => void) => (
    <select value={value} aria-label={t("sortBy")} onChange={(event) => event.target.value && run(event.target.value)}>
      {value === "" && <option value="">{t("sortBy")}</option>}
      {columns.map((column) => <option key={column.id} value={column.id}>{column.name}</option>)}
    </select>
  );
  const order = (descending: boolean | undefined, run: (descending: boolean) => void) => (
    <select value={descending ? "down" : "up"} aria-label={t("sortWord")} onChange={(event) => run(event.target.value === "down")}>
      <option value="up">{t("ascending")}</option>
      <option value="down">{t("descending")}</option>
    </select>
  );
  return (
    <ChipButton label={t("sortCount", { count: sorts.length })} open={props.open} onOpen={props.onOpen}>
      <div className="m-list-chip-body">
        {sorts.map((sort, at) => (
          <div key={at} className="m-view-line">
            <span className="m-list-grip" aria-hidden="true">⠿</span>
            {pick(sort.column_id, (id) => props.onChange({ ...view, sorts: sorts.map((one, index) => (index === at ? { ...one, column_id: id } : one)) }))}
            {order(sort.descending, (descending) => props.onChange({ ...view, sorts: sorts.map((one, index) => (index === at ? { ...one, descending } : one)) }))}
            <button type="button" className="m-icon-button" aria-label={t("delete")} onClick={() => props.onChange({ ...view, sorts: sorts.filter((_, index) => index !== at) })}><I.Trash size={14} /></button>
          </div>
        ))}
        {more && (
          <div className="m-view-line">
            <span className="m-list-grip" aria-hidden="true">⠿</span>
            {pick("", (id) => (setMore(false), props.onChange({ ...view, sorts: [...sorts, { column_id: id }] })))}
            {order(false, () => {})}
            <button type="button" className="m-icon-button" aria-label={t("delete")} onClick={() => setMore(false)}><I.Trash size={14} /></button>
          </div>
        )}
        <button type="button" className="m-list-chip-add" onClick={() => setMore(true)}><I.Plus size={14} /> <span>{t("addSort")}</span></button>
      </div>
    </ChipButton>
  );
}

export function HiddenChip(props: ChipProps) {
  const { t } = useList();
  // The column that tracks what is done stands with the name: its circles are the list's.
  const done = props.columns.filter((column) => column.type === "todo_completed");
  const shown = [...props.visible.filter((column) => column.is_primary_column), ...done, ...props.visible.filter((column) => !column.is_primary_column && !done.includes(column))];
  const hidden = props.columns.filter((column) => !shown.includes(column));
  const line = (column: Column, on: boolean) => {
    const Icon = iconOf(column);
    return (
      <div key={column.id} className="m-list-chip-row">
        <Icon size={16} />
        <span>{column.name}</span>
        {!column.is_primary_column && column.type !== "todo_completed" && (
          <button type="button" className="m-icon-button" aria-label={t(on ? "hideField" : "showField")} title={t(on ? "hideField" : "showField")} onClick={() => props.onShown(column, !on)}>
            {on ? <I.Eye size={16} /> : <I.EyeOff size={16} />}
          </button>
        )}
      </div>
    );
  };
  return (
    <ChipButton label={t("hiddenCount", { count: hidden.length })} open={props.open} onOpen={props.onOpen}>
      <div className="m-list-chip-body">
        <FieldFind placeholder="fieldsFind" columns={props.columns}>
          {(found) => (
            <>
              <div className="m-menu-group">{t("shownFields")}</div>
              {shown.filter((column) => found.includes(column)).map((column) => line(column, true))}
              {hidden.some((column) => found.includes(column)) && <div className="m-menu-group">{t("hiddenFields")}</div>}
              {hidden.filter((column) => found.includes(column)).map((column) => line(column, false))}
            </>
          )}
        </FieldFind>
      </div>
    </ChipButton>
  );
}

export function GroupChip(props: ChipProps) {
  const { t } = useList();
  const { view } = props;
  const grouped = props.columns.find((column) => column.id === view.group_by);
  return (
    <ChipButton label={t("groupedBy", { name: grouped?.name ?? "" })} open={props.open} onOpen={props.onOpen}>
      <div className="m-list-chip-body" role="menu">
        {props.columns.filter(canGroup).map((column) => {
          const Icon = iconOf(column);
          return (
            <button key={column.id} type="button" role="menuitemradio" aria-checked={column.id === view.group_by} onClick={() => (props.onOpen(false), props.onChange({ ...view, group_by: column.id }))}>
              <Icon size={16} /> <span>{column.name}</span>{column.id === view.group_by && <I.Check size={14} />}
            </button>
          );
        })}
        <div className="m-menu-line" role="separator" />
        <button type="button" role="menuitem" className="m-danger" onClick={() => (props.onOpen(false), props.onChange({ ...view, group_by: undefined, ...(view.type === "board" ? { type: "table" as const } : {}) }))}>
          <I.Trash size={16} /> <span>{t("removeGroup")}</span>
        </button>
      </div>
    </ChipButton>
  );
}

type Here = ReturnType<typeof useList>;

/** What a filter by a column picks from; null where it is typed. */
function takes(list: Here, column: Column): [string, string][] | null {
  const { t } = list;
  const holds = HOLDS[column.type];
  if (holds === "select") return (column.options?.choices ?? []).map((choice) => [choice.value, choice.label]);
  if (holds === "user" || column.type.endsWith("_by")) return [[VIEWER, t("viewerWord")], ...Object.entries(list.named.users)];
  if (holds === "channel") return list.channels.map((channel) => [channel.id, channel.name]);
  return holds === "checkbox" ? [["true", t("checkedWord")], ["false", t("uncheckedWord")]] : null;
}

/** A filter as its chip says it: "단계: 잠재 고객", what it does said where it isn't taking what it names. */
function filterWords(list: Here, column: Column, filter: Filter): string {
  const how = list.t(`op_${filter.operator}` as Word);
  if (filter.operator.endsWith("empty")) return `${column.name}: ${how}`;
  if (!filter.values?.length) return column.name;
  const some = takes(list, column);
  const mark = HOLDS[column.type] === "rating" ? emojiOf(column.options?.emoji ?? ":star:") : "";
  const said = listed(filter.values.map((value) => (mark && mark.repeat(Number(value) || 0)) || (some?.find(([one]) => one === value)?.[1] ?? value)));
  return `${column.name}: ${["is", "contains"].includes(filter.operator) ? "" : `${how} `}${said}`;
}

function FilterValue({ column, values, onChange }: { column: Column; values: string[]; onChange: (values: string[]) => void }) {
  const list = useList();
  const { t } = list;
  const holds = HOLDS[column.type];
  const some = takes(list, column);
  if (some)
    return (
      <select value={values[0] ?? ""} aria-label={t("valueWord")} onChange={(event) => onChange(event.target.value ? [event.target.value] : [])}>
        <option value="">{t("pickValue")}</option>
        {some.map(([id, name]) => <option key={id} value={id}>{name}</option>)}
      </select>
    );
  return <input
    type={holds === "date" ? "date" : holds === "number" || holds === "rating" ? "number" : "text"}
    value={values[0] ?? ""}
    aria-label={t("valueWord")}
    placeholder={t("valueWord")}
    onChange={(event) => onChange(event.target.value ? [event.target.value] : [])}
  />;
}

// What the admin pages' tables are narrowed and ordered by, for the members and
// the channels: "필터" opening a box of choices by group under it (a group's
// choices any of them, groups all of them), with "재설정" and the number in use
// on the button; and a column's head that orders the table by it, again the
// other way.
import { useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

import * as I from "../icons";
import { Catch } from "../Under";
import type { Words } from "../words";
import "./tableTools.css";

export function TableFilter(props: { t: Words; count: number; onReset: () => void; children: ReactNode }) {
  const { t, count } = props;
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  const box = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<CSSProperties>({ opacity: 0 });
  // Under the button, its end at the button's, as low as the screen takes it.
  useLayoutEffect(() => {
    if (!open || !button.current || !box.current) return;
    const at = button.current.getBoundingClientRect();
    const top = at.bottom + 9;
    setPlace({ top, insetInlineEnd: Math.max(8, window.innerWidth - sidesOf(at).end - 5), maxHeight: window.innerHeight - top - 12 });
  }, [open]);
  return (
    <span className="m-menu-holder">
      <button ref={button} type="button" className="m-table-filter" aria-label={t("tableFilterCount", { count })} aria-expanded={open} onClick={() => setOpen(!open)}>
        <span>{t("adminFilter")}</span>
        {count > 0 ? <span className="m-table-filter-count">{count}</span> : <I.Sliders size={16} />}
      </button>
      {open && (
        <>
          <Catch onClose={() => setOpen(false)} />
          <div ref={box} className="m-table-filters" role="dialog" aria-label={t("adminFilter")} style={place}>
            <div className="m-table-filters-head">
              <strong>{t("adminFilter")}</strong>
              <button type="button" className="m-table-filters-reset" data-on={count > 0 ? "" : undefined} onClick={props.onReset}>{t("tableFilterReset")}</button>
            </div>
            <div className="m-table-filters-body">{props.children}</div>
          </div>
        </>
      )}
    </span>
  );
}

/** A group of the box: its choices ticked or not. */
export function FilterGroup(props: { title: string; choices: [string, string][]; chosen: Set<string>; onChange: (chosen: Set<string>) => void }) {
  return (
    <fieldset className="m-table-filter-group">
      <legend>{props.title}</legend>
      {props.choices.map(([id, words]) => (
        <label key={id}>
          <input
            type="checkbox"
            checked={props.chosen.has(id)}
            onChange={() => {
              const next = new Set(props.chosen);
              if (!next.delete(id)) next.add(id);
              props.onChange(next);
            }}
          />
          {words}
        </label>
      ))}
    </fieldset>
  );
}

export type Order = { by: string; down: boolean };

/** A column's head the table can be ordered by: first in order, then the other way. */
export function SortHead(props: { t: Words; id: string; words: string; order: Order; onOrder: (order: Order) => void }) {
  const on = props.order.by === props.id;
  return (
    <th aria-sort={on ? (props.order.down ? "descending" : "ascending") : "none"}>
      <button type="button" className="m-sort-head" aria-pressed={on} onClick={() => props.onOrder({ by: props.id, down: on && !props.order.down })}>
        {props.words}
        {on ? props.order.down ? <I.Caret size={13} /> : <I.CaretUp size={13} /> : <I.Sort size={13} />}
      </button>
    </th>
  );
}

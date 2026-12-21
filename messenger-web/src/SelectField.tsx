// A choice from a list in a window, as Slack's own select: the field shows
// what is chosen and opens its list under it (over it where there is no
// room below), kept whole on the screen whatever scrolls; one that
// searches is typed into, its list keeping to the items with the words.
// Arrows move through the list, Enter takes, Esc and a press beside close it.
import { Fragment, useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type KeyboardEvent } from "react";

import * as I from "./icons";
import { Catch } from "./Under";

// about is a line under a choice's name in the list, as Slack's role list has;
// part is the heading its part of the list stands under; count is a number at
// the row's end, as a channel's member filter says how many each holds.
export type Choice = { value: string; label: string; about?: string; part?: string; count?: number };

// foot is a row at the list's end that is no choice but goes somewhere, as
// the role list's "다른 회사와 함께 일하고 있습니까?".
export type Foot = { label: string; about: string; onPick: () => void };

export function SelectField(props: {
  id?: string;
  label: string;
  value: string;
  options: Choice[];
  onChange: (value: string) => void;
  search?: boolean;
  disabled?: boolean;
  // What the field says while nothing is chosen.
  placeholder?: string;
  foot?: Foot;
  // A field among a screen's own (a list's filter, a pane's order) rather
  // than a window's: Slack's smaller one, 36 high in 15px words.
  small?: boolean;
  // The list's width where wider than the field, as a member filter's: 8
  // under the field, its end 20 inside the field's, as Slack's stands. A
  // window's field's list is the field's, 12 out to its left and 10 to its
  // right — its choices' words under the field's — over the field's last 4.
  listWidth?: number;
}) {
  const [open, setOpen] = useState(false);
  const [typed, setTyped] = useState("");
  const [at, setAt] = useState(0);
  const [place, setPlace] = useState<CSSProperties>({ opacity: 0 });
  const field = useRef<HTMLDivElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const chosen = props.options.find((one) => one.value === props.value);
  const words = typed.trim().toLowerCase();
  const shown = open && props.search && words ? props.options.filter((one) => one.label.toLowerCase().includes(words)) : props.options;
  const openList = () => {
    setTyped("");
    setAt(Math.max(0, props.options.findIndex((one) => one.value === props.value)));
    setPlace({ opacity: 0 });
    setOpen(true);
  };
  const pick = (one: Choice | undefined) => {
    if (one) props.onChange(one.value);
    setOpen(false);
  };
  useLayoutEffect(() => {
    const box = list.current;
    // The field as it shows: its control, not the line it stands on.
    const at = (field.current?.firstElementChild ?? field.current)?.getBoundingClientRect();
    if (!open || !box || !at) return;
    const below = window.innerHeight - at.bottom - 8;
    const up = below < Math.min(box.scrollHeight, 240) && at.top > below;
    const most = Math.max(120, Math.min(300, (up ? at.top : window.innerHeight - at.bottom) - 12));
    const wide = props.listWidth !== undefined && props.listWidth > at.width;
    const over = !wide && !props.small;
    const width = wide ? props.listWidth! : at.width + (over ? 22 : 0);
    const left = Math.max(8, Math.min(at.right - (wide ? 20 : 0) + (over ? 10 : 0) - width, window.innerWidth - width - 8));
    const gap = wide ? 8 : over ? -4 : 4;
    setPlace({ left, width, maxHeight: most, ...(up ? { bottom: window.innerHeight - at.top + Math.abs(gap) } : { top: at.bottom + gap }) });
  }, [open]);
  useEffect(() => {
    if (open) list.current?.querySelector(`[data-at="${at}"]`)?.scrollIntoView({ block: "nearest" });
  }, [open, at, place]);
  const keys = (event: KeyboardEvent) => {
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      if (!open) return openList();
      setAt((now) => Math.max(0, Math.min(shown.length - 1, now + (event.key === "ArrowDown" ? 1 : -1))));
    } else if (event.key === "Enter" && open) {
      event.preventDefault();
      pick(shown[at]);
    } else if (event.key === "Escape" && open) {
      // The list alone goes; the window it is in stays.
      event.preventDefault();
      setOpen(false);
    }
  };
  const expanded = { role: "combobox", "aria-expanded": open, "aria-haspopup": "listbox" as const, "aria-label": props.label, disabled: props.disabled };
  return (
    <div ref={field} className={`m-select${props.small ? " m-select-small" : ""}${open ? " m-select-open" : ""}`}>
      {props.search ? (
        <input
          id={props.id}
          {...expanded}
          value={open ? typed : (chosen?.label ?? "")}
          placeholder={chosen?.label ?? props.placeholder}
          onClick={() => !open && openList()}
          onChange={(event) => {
            if (!open) openList();
            setTyped(event.target.value);
            setAt(0);
          }}
          onKeyDown={keys}
        />
      ) : (
        <button id={props.id} type="button" {...expanded} onClick={() => (open ? setOpen(false) : openList())} onKeyDown={keys}>
          {chosen?.label ?? props.placeholder ?? ""}
        </button>
      )}
      <span className="m-select-caret" aria-hidden="true"><I.Caret size={16} /></span>
      {open && <Catch onClose={() => setOpen(false)} />}
      {open && (
        <div ref={list} className="m-select-list" role="listbox" aria-label={props.label} style={place}>
          {shown.map((one, index) => (
            <Fragment key={one.value}>
              {one.part && one.part !== shown[index - 1]?.part && <div className="m-select-part" role="presentation">{one.part}</div>}
              <div
                role="option"
                aria-selected={one.value === props.value}
                data-at={index}
                className={index === at ? "m-select-at" : undefined}
                onMouseEnter={() => setAt(index)}
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => pick(one)}
              >
                {one.value === props.value && <span className="m-select-tick" aria-hidden="true"><I.Check size={12} /></span>}
                {one.count === undefined ? one.label : <><span>{one.label}</span><span className="m-select-count">{one.count}</span></>}
                {one.about && <small>{one.about}</small>}
              </div>
            </Fragment>
          ))}
          {props.foot && (
            <div role="option" aria-selected={false} className="m-select-foot" onMouseDown={(event) => event.preventDefault()} onClick={() => (setOpen(false), props.foot?.onPick())}>
              {props.foot.label}
              <small>{props.foot.about}</small>
              <I.OpenInNew size={16} />
            </div>
          )}
        </div>
      )}
    </div>
  );
}

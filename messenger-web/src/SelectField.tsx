// A choice from a list in a window: the field shows what is chosen and opens
// its list under it (over it where there is no room below), kept whole on the
// screen whatever scrolls; one that searches is typed into, its list keeping to
// the items with the words. Arrows move through the list, Enter takes, Esc and
// a press beside close it — in a label too, which would otherwise open it
// again.
import { Fragment, useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type KeyboardEvent, type ReactNode } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

import * as I from "./icons";
import { Catch } from "./Under";

// about is a line under a choice's name in the list, as the role list has; part
// is the heading its part of the list stands under; count is a number at the
// row's end, as a channel's member filter says how many each holds. icon stands
// before its name, in the list and in the field once chosen, as the share
// window's link access has (a lock, an eye, a bubble, a pencil).
export type Choice = { value: string; label: string; about?: string; part?: string; count?: number; icon?: ReactNode };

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
  // What the field says while nothing is chosen; and of what is, where that isn't its name in the list (a reminder's time).
  placeholder?: string;
  said?: string;
  foot?: Foot;
  // A field among a screen's own (a list's filter, a pane's order) rather
  // than a window's: a smaller one, 36 high in 15px words, its list as wide as
  // it or, where a choice's words need more, as they do.
  small?: boolean;
  // A small field in a message: its list goes over it, off what is written
  // under the messages, and under it only where the window has no room above;
  // nothing in it is marked till the pointer or an arrow is at it.
  inMessage?: boolean;
  // The list's width where wider than the field, as a member filter's: 8
  // under the field, its end 20 inside the field's. A window's field's list is
  // the field's, 12 out to its left and 10 to its right — its choices' words
  // under the field's — over the field's last 4.
  listWidth?: number;
  // A small field at a window's foot whose list lies as a window's field's
  // does, this wide at least, opening down while a few rows have room there.
  listLeast?: number;
  // What the words written in a searched one make by themselves, offered first (a time that isn't among the choices).
  written?: (words: string) => Choice | undefined;
  // Asked for by a press that already said what for: its list is open as it appears.
  opened?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [typed, setTyped] = useState("");
  const [at, setAt] = useState(0);
  const [place, setPlace] = useState<CSSProperties>({ opacity: 0 });
  const field = useRef<HTMLDivElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const chosen = props.options.find((one) => one.value === props.value);
  const words = typed.trim().toLowerCase();
  const found = open && props.search && words ? props.options.filter((one) => one.label.toLowerCase().includes(words)) : props.options;
  const own = open && words ? props.written?.(words) : undefined;
  const shown = own ? [own, ...found.filter((one) => one.value !== own.value)] : found;
  const openList = () => {
    setTyped("");
    setAt(Math.max(props.inMessage ? -1 : 0, props.options.findIndex((one) => one.value === props.value)));
    setPlace({ opacity: 0 });
    setOpen(true);
  };
  useEffect(() => {
    if (!props.opened) return;
    field.current?.querySelector<HTMLElement>("input, button")?.focus();
    openList();
  }, []);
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
    const lies = props.listLeast !== undefined;
    const up = props.inMessage
      ? at.top - 12 >= Math.min(box.offsetHeight, 300) || at.top > below
      : below < Math.min(box.scrollHeight, lies ? 120 : 240) && at.top > below;
    const most = Math.max(120, Math.min(300, (up ? at.top : window.innerHeight - at.bottom) - (lies ? 8 : 12)));
    const wide = props.listWidth !== undefined && props.listWidth > at.width;
    const over = lies || (!wide && !props.small);
    // Its words' own width, and that of the scroll bar where it is to have one.
    const own = lies ? props.listLeast! : props.small ? Math.ceil(box.getBoundingClientRect().width) + (box.scrollHeight > most ? 12 : 0) : 0;
    const width = wide ? props.listWidth! : Math.min(Math.max(at.width + (over ? 22 : 0), own), window.innerWidth - 16);
    const sides = sidesOf(at);
    const start = Math.max(8, Math.min(over ? sides.start - 12 : wide ? sides.end - 20 - width : sides.start, window.innerWidth - width - 8));
    const gap = wide ? 8 : over ? -4 : 4;
    setPlace({ insetInlineStart: start, width, maxHeight: most, ...(up ? { bottom: window.innerHeight - at.top + Math.abs(gap) } : { top: at.bottom + gap }) });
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
    // In a label, a press in the list or beside it would go on to the field
    // and open the list again: only the field's own press is its.
    <div ref={field} className={`m-select${props.small ? " m-select-small" : ""}${open ? " m-select-open" : ""}`}
      onClickCapture={(event) => event.target !== field.current?.firstElementChild && event.preventDefault()}>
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
          {chosen?.icon && <span className="m-select-icon" aria-hidden="true">{chosen.icon}</span>}
          {props.said ?? chosen?.label ?? props.placeholder ?? ""}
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
                onMouseMove={() => setAt(index)}
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => pick(one)}
              >
                {one.value === props.value && <span className="m-select-tick" aria-hidden="true"><I.Check size={12} /></span>}
                {one.icon && <span className="m-select-icon" aria-hidden="true">{one.icon}</span>}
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

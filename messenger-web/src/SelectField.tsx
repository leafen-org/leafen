// A choice from a list in a window, as Slack's own select: the field shows
// what is chosen and opens its list under it (over it where there is no
// room below), kept whole on the screen whatever scrolls; one that
// searches is typed into, its list keeping to the items with the words.
// Arrows move through the list, Enter takes, Esc and a press beside close it.
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type KeyboardEvent } from "react";

import * as I from "./icons";
import { Catch } from "./Under";

// about is a line under a choice's name in the list, as Slack's role list has.
export type Choice = { value: string; label: string; about?: string };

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
  foot?: Foot;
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
    const at = field.current?.getBoundingClientRect();
    if (!open || !box || !at) return;
    const below = window.innerHeight - at.bottom - 8;
    const up = below < Math.min(box.scrollHeight, 240) && at.top > below;
    const most = Math.max(120, Math.min(300, (up ? at.top : window.innerHeight - at.bottom) - 12));
    setPlace({ left: at.left, width: at.width, maxHeight: most, ...(up ? { bottom: window.innerHeight - at.top + 4 } : { top: at.bottom + 4 }) });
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
    <div ref={field} className={`m-select${open ? " m-select-open" : ""}`}>
      {props.search ? (
        <input
          id={props.id}
          {...expanded}
          value={open ? typed : (chosen?.label ?? "")}
          placeholder={chosen?.label}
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
          {chosen?.label ?? ""}
        </button>
      )}
      <span className="m-select-caret" aria-hidden="true"><I.Caret size={16} /></span>
      {open && <Catch onClose={() => setOpen(false)} />}
      {open && (
        <div ref={list} className="m-select-list" role="listbox" aria-label={props.label} style={place}>
          {shown.map((one, index) => (
            <div
              key={one.value}
              role="option"
              aria-selected={one.value === props.value}
              data-at={index}
              className={index === at ? "m-select-at" : undefined}
              onMouseEnter={() => setAt(index)}
              onMouseDown={(event) => event.preventDefault()}
              onClick={() => pick(one)}
            >
              {one.label}
              {one.about && <small>{one.about}</small>}
            </div>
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

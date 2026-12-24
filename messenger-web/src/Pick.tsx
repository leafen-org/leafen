// One choice among a few, in a filter row: its button shows the chosen item,
// its list checks it. An item may have a mark before its words.
import { useState, type ReactNode } from "react";

import * as I from "./icons";
import { Catch } from "./Under";

export function Pick<T extends string>(props: { value: T; items: [T, string, ReactNode?][]; onPick: (value: T) => void; right?: boolean }) {
  const [open, setOpen] = useState(false);
  const [, shown = "", mark] = props.items.find(([value]) => value === props.value) ?? [];
  return (
    <span className="m-pick">
      <button type="button" className="m-pick-button" aria-expanded={open} onClick={() => setOpen(!open)}>
        {mark}{shown}
        <I.Caret size={14} />
      </button>
      {open && <Catch onClose={() => setOpen(false)} />}
      {open && (
        <div className={`m-menu m-pick-menu${props.right ? " m-pick-right" : ""}`} role="menu">
          {props.items.map(([value, label, icon]) => (
            <button
              key={value}
              type="button"
              role="menuitemradio"
              aria-checked={value === props.value}
              onClick={() => {
                setOpen(false);
                props.onPick(value);
              }}
            >
              <span className="m-pick-check">{value === props.value && <I.Check size={14} />}</span>
              {icon}<span>{label}</span>
            </button>
          ))}
        </div>
      )}
    </span>
  );
}

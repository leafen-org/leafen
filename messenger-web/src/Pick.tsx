// One choice among a few, as Slack's filter rows have it: its button shows
// the chosen item, its list checks it.
import { useState } from "react";

import * as I from "./icons";
import { Catch } from "./Under";

export function Pick<T extends string>(props: { value: T; items: [T, string][]; onPick: (value: T) => void; right?: boolean }) {
  const [open, setOpen] = useState(false);
  const shown = props.items.find(([value]) => value === props.value)?.[1] ?? "";
  return (
    <span className="m-pick">
      <button type="button" className="m-pick-button" aria-expanded={open} onClick={() => setOpen(!open)}>
        {shown}
        <I.Caret size={14} />
      </button>
      {open && <Catch onClose={() => setOpen(false)} />}
      {open && (
        <div className={`m-menu m-pick-menu${props.right ? " m-pick-right" : ""}`} role="menu">
          {props.items.map(([value, label]) => (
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
              <span>{label}</span>
            </button>
          ))}
        </div>
      )}
    </span>
  );
}

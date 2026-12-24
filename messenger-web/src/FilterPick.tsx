// A filter of a page's list: a button that says what it keeps to, and its
// choices under it — found by name where there are many (find) —, one at a
// time; the one chosen pressed again lets it go.
import { useState, type ReactNode } from "react";

import * as I from "./icons";
import { Under } from "./Under";
import type { Words } from "./words";
import "./huddle/huddlesPage.css";

export type Pickable = { id: string; name: string; mark?: ReactNode };

export function FilterPick({ t, label, icon, find, options, value, onPick }: {
  t: Words; label: string; icon?: ReactNode; find?: string; options: Pickable[]; value: string; onPick: (id: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const [typed, setTyped] = useState("");
  const chosen = value ? options.find((one) => one.id === value) : undefined;
  const wanted = typed.trim().toLowerCase();
  const shown = options.filter((one) => !wanted || one.name.toLowerCase().includes(wanted)).slice(0, 50);
  const close = () => (setOpen(false), setTyped(""));
  return (
    <span className="m-menu-holder">
      <button type="button" className={`m-huddles-chip${value ? " m-huddles-chip-on" : ""}`} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>
        {icon}
        <span>{chosen?.name ?? label}</span>
        <I.Caret size={16} />
      </button>
      {open && (
        <Under label={label} role={find ? "dialog" : "menu"} className="m-filter-pick" onClose={close}>
          {find && (
            <div className="m-search-find">
              <I.Search size={16} />
              <input autoFocus value={typed} placeholder={find} aria-label={find} onChange={(event) => setTyped(event.target.value)} />
            </div>
          )}
          {shown.map((one) => (
            <button key={one.id} type="button" role="menuitemradio" aria-checked={value === one.id} onClick={() => (close(), onPick(value === one.id ? "" : one.id))}>
              {one.mark && <span className="m-quick-icon">{one.mark}</span>}
              <span>{one.name}</span>
              {value === one.id && <I.Check size={16} />}
            </button>
          ))}
          {shown.length === 0 && <p className="m-empty">{t("searchNoOffer")}</p>}
        </Under>
      )}
    </span>
  );
}

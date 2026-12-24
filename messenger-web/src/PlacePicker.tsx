// A workspace picked from the reader's: the field says the one chosen, with its
// icon; written in, or pressed, it lists those whose names hold what is
// written, the chosen one ticked — ↑ ↓ go through them, Enter takes the one
// marked, Esc closes the list alone.
import { useState } from "react";

import * as I from "./icons";
import type { Place } from "./sidebar";
import type { Words } from "./words";
import { PlaceIcon } from "./WorkspaceMenu";

/** first: the keys start in it, as its window opens. up: its list opens over it, where the window ends under it. */
export function PlacePicker({ t, places, place, onPick, placeholder, first, up }: {
  t: Words;
  places: Place[];
  place: string;
  onPick: (place: string) => void;
  placeholder?: string;
  first?: boolean;
  up?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [typed, setTyped] = useState("");
  const [at, setAt] = useState(0);
  const chosen = places.find((one) => one.id === place);
  const shown = places.filter((one) => one.name.toLowerCase().includes(typed.trim().toLowerCase()));
  const icon = (one: Place) => <span className="m-place-chip-icon"><PlaceIcon place={one} /></span>;
  const list = (words: string) => (setTyped(words), setAt(0), setOpen(true));
  const pick = (one: Place) => (onPick(one.id), setOpen(false));
  return (
    <div className="m-place-picker">
      <div className="m-place-picker-box" onClick={() => !open && list("")}>
        {!open && chosen && icon(chosen)}
        <input
          autoFocus={first}
          role="combobox"
          aria-expanded={open}
          aria-label={t("workspaceLabel")}
          value={open ? typed : (chosen?.name ?? "")}
          placeholder={chosen?.name ?? placeholder ?? t("selectAWorkspace")}
          // What is written takes the chosen one's name's place.
          onFocus={(event) => event.target.select()}
          onChange={(event) => list(event.target.value)}
          onBlur={() => setOpen(false)}
          onKeyDown={(event) => {
            if (event.nativeEvent.isComposing) return;
            const by = event.key === "ArrowDown" ? 1 : event.key === "ArrowUp" ? -1 : 0;
            if (by) (event.preventDefault(), open ? setAt((now) => (now + by + shown.length) % Math.max(1, shown.length)) : list(""));
            if (!open) return;
            // The list alone goes; the window it is in stays.
            if (event.key === "Escape") (event.preventDefault(), setOpen(false));
            if (event.key === "Enter" && shown[at]) (event.preventDefault(), pick(shown[at]));
          }}
        />
        <I.Caret size={16} />
      </div>
      {open && (
        <div className="m-place-picker-list" role="listbox" data-up={up || undefined}>
          {shown.map((one, index) => (
            <button key={one.id} type="button" role="option" aria-selected={one.id === place} data-at={index === at || undefined}
              onMouseDown={(event) => event.preventDefault()} onPointerMove={() => setAt(index)} onClick={() => pick(one)}>
              <span className="m-place-picker-tick">{one.id === place && <I.Check size={14} />}</span>
              {icon(one)}
              <span>{one.name}</span>
              {index === at && <span className="m-suggest-enter">{t("enterKey")}</span>}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

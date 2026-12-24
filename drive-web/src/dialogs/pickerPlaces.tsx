// The folder picker's walk through all locations: the four places at its top,
// the keys on a list's rows, the way back and where one stands over a place's
// list, the columns a folder's list is sorted by, and the sheet that makes a new folder where one stands.
import { useState, type KeyboardEvent, type ReactNode } from "react";
import { aheadKey, backKey } from "@leafen/shared-web/readingSides";
import { t } from "../i18n";
import { Icon, type IconName } from "../icons";
import { useDialogKeyboard } from "./dialogKeyboard";

/** The places "All locations" starts from. */
export type Place = "my-drive" | "drives" | "computers" | "shared";
export const places: { place: Place; label: () => string; icon: IconName }[] = [
  { place: "my-drive", label: () => t("nav.myDrive"), icon: "drive" },
  { place: "drives", label: () => t("nav.sharedDrives"), icon: "sharedDrive" },
  { place: "computers", label: () => t("dialog.computers"), icon: "computer" },
  { place: "shared", label: () => t("nav.sharedWithMe"), icon: "people" },
];
export const placeName = (place: Place) => places.find((each) => each.place === place)?.label() ?? "";

export type Sort = { by: "name" | "modifiedTime"; desc: boolean };

/**
 * The keys on a list's rows: up and down go from row to row, what is picked staying so; Space picks the row, Enter opens
 * it, and ahead goes on to its buttons, one by one, as back comes from them. `up`: back on the row itself, a folder up.
 */
export function rowKeys(event: KeyboardEvent<HTMLElement>, { pick, open, up }: { pick: () => void; open: () => void; up?: () => void }): void {
  const row = event.currentTarget, on = event.target as HTMLElement, own = on === row;
  const step = event.key === aheadKey() ? 1 : event.key === backKey() ? -1 : 0;
  if (step) {
    const buttons = [...row.querySelectorAll<HTMLElement>("button:not(:disabled)")];
    const at = buttons.indexOf(on) + step;
    if (own && step < 0) {
      if (!up) return;
      up();
    } else (at < 0 ? row : buttons[at])?.focus();
  } else if (!own) return;
  else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
    const rows = [...(row.parentElement?.querySelectorAll<HTMLElement>("[role=option]") ?? [])];
    rows[rows.indexOf(row) + (event.key === "ArrowDown" ? 1 : -1)]?.focus();
  } else if (event.key === " ") pick();
  else if (event.key === "Enter") {
    // Held, it opens no more than the one.
    if (!event.repeat) open();
  } else return;
  event.preventDefault();
}

/**
 * Over a place's list: back to the places ("More locations") or one step up
 * ("Back"), the find button, and where one stands — the place, or the way
 * down to the folder with each step to go back to.
 */
export function WalkHead({ back, toPlaces, steps, onStep, find }: {
  back: () => void; toPlaces: boolean; steps: string[]; onStep: (index: number) => void; find: ReactNode;
}) {
  return (
    <>
      <div className="picker-walk">
        <button className="icon-button" aria-label={t("dialog.searchBack")} onClick={back}>
          <Icon name="back" size={20} />
        </button>
        <span className="grow">{t(toPlaces ? "dialog.morePlaces" : "dialog.back")}</span>
        {find}
      </div>
      <div className={`picker-where${steps.length > 1 ? " steps" : ""}`}>
        {steps.map((step, index) =>
          index < steps.length - 1 ? (
            <span key={index} className="picker-step">
              <button onClick={() => onStep(index)}>{step}</button>
              <Icon name="right" size={18} />
            </span>
          ) : (
            <span key={index}>{step}</span>
          ),
        )}
      </div>
    </>
  );
}

/** A folder's columns: its name up or down, then when it last changed. */
export function WalkColumns({ sort, onSort }: { sort: Sort; onSort: (sort: Sort) => void }) {
  const by = (key: Sort["by"]) => onSort(sort.by === key ? { by: key, desc: !sort.desc } : { by: key, desc: key === "modifiedTime" });
  return (
    <div className="picker-cols" role="row">
      <button role="columnheader" aria-sort={sort.by === "name" ? (sort.desc ? "descending" : "ascending") : "none"} onClick={() => by("name")}>
        {t("dialog.columnName")}
        {sort.by === "name" && <Icon name={sort.desc ? "down" : "up"} size={14} />}
      </button>
      <button role="columnheader" aria-sort={sort.by === "modifiedTime" ? (sort.desc ? "descending" : "ascending") : "none"} onClick={() => by("modifiedTime")}>
        {t("dialog.columnModified")}
        <span className="pick-caret" aria-hidden />
      </button>
    </div>
  );
}

/** A place with nothing in it: said under its picture. */
export function WalkEmpty({ words }: { words: string }) {
  return (
    <div className="picker-search-empty picker-empty">
      <div className="empty-art small" aria-hidden />
      <p>{words}</p>
    </div>
  );
}

/** The sheet that names a new folder where one stands, over the foot of the picker. */
export function NewFolderSheet({ onMake, onClose }: { onMake: (name: string) => Promise<void>; onClose: () => void }) {
  const keyboard = useDialogKeyboard();
  const [name, setName] = useState(t("dialog.untitledFolderSheet"));
  const [busy, setBusy] = useState(false);
  const make = () => {
    if (!name.trim() || busy) return;
    setBusy(true);
    void onMake(name.trim()).finally(() => setBusy(false));
  };
  return (
    <div className="picker-sheet-scrim" onMouseDown={(event) => event.target === event.currentTarget && onClose()}
      onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())}>
      <div className="picker-sheet" {...keyboard}>
        <h3 data-dialog-name>{t("dialog.newFolder")}</h3>
        <input className="text-field picker-sheet-field" autoFocus value={name} aria-label={t("dialog.newFolder")} onFocus={(event) => event.target.select()}
          onChange={(event) => setName(event.target.value)} onKeyDown={(event) => event.key === "Enter" && make()} />
        <div className="dialog-actions">
          <button className="text-button" onClick={onClose}>{t("dialog.cancel")}</button>
          <button className="text-button primary" disabled={!name.trim() || busy} onClick={make}>{t("dialog.create")}</button>
        </div>
      </div>
    </div>
  );
}

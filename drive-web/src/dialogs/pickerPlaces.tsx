// The folder picker's walk through all locations, as the original's: the
// four places at its top, the way back and where one stands over a place's
// list, the columns a folder's list is sorted by, and the sheet that makes a
// new folder where one stands.
import { useState, type ReactNode } from "react";
import { t } from "../i18n";
import { Icon, type IconName } from "../icons";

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
              <Icon name="right" size={16} />
            </span>
          ) : (
            <span key={index}>{step}</span>
          ),
        )}
      </div>
    </>
  );
}

/** A folder's columns, as the original's: its name up or down, then when it last changed. */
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

/** A place with nothing in it, as the original says so under its picture. */
export function WalkEmpty({ words }: { words: string }) {
  return (
    <div className="picker-search-empty picker-empty">
      <div className="empty-art small" aria-hidden />
      <p>{words}</p>
    </div>
  );
}

/** The sheet that names a new folder where one stands, over the foot of the picker as the original's. */
export function NewFolderSheet({ onMake, onClose }: { onMake: (name: string) => Promise<void>; onClose: () => void }) {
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
      <div className="picker-sheet" role="dialog" aria-label={t("dialog.newFolder")}>
        <h3>{t("dialog.newFolder")}</h3>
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

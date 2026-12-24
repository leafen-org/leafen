// A workspace's admin pages opened in an organization of several: the workspace
// picked first, then opened.
import { useState } from "react";

import { PlacePicker } from "./PlacePicker";
import { Over } from "./Confirm";
import type { Place } from "./sidebar";
import type { Words } from "./words";

export function AdminPlaceDialog({ t, title, places, onOpen, onClose }: { t: Words; title: string; places: Place[]; onOpen: (place: string) => void; onClose: () => void }) {
  const [place, setPlace] = useState("");
  return (
    <Over onClose={onClose}>
      <div className="m-modal m-place-open" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}>
        <h2>{title}</h2>
        <PlacePicker t={t} places={places} place={place} onPick={setPlace} first />
        <div className="m-dialog-foot">
          <span />
          <span className="m-dialog-buttons">
            <button type="button" className="m-plain" onClick={onClose}>{t("cancel")}</button>
            <button type="button" className="m-green" disabled={!place} onClick={() => onOpen(place)}>{t("openWord")}</button>
          </span>
        </div>
      </div>
    </Over>
  );
}

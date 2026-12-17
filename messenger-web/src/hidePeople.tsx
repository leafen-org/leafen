// Hiding a person (Slack's "숨기기" in a direct message's menu): their
// messages aren't shown, their mentions and direct messages are heard of
// nowhere, and they aren't told. Undone in preferences › privacy and
// visibility.
import { useState } from "react";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { setListed, useMyPref } from "./myPrefs";
import { Over } from "./Confirm";
import type { Words } from "./words";

export function useHiddenPeople(): string[] {
  return useMyPref("hidden_users").split(",").filter(Boolean);
}

export const setHidden = (id: string, on: boolean) => setListed("hidden_users", id, on);

/** Asks before hiding someone. */
export function HidePerson({ t, id, name, onClose }: { t: Words; id: string; name: string; onClose: () => void }) {
  const [going, setGoing] = useState(false);
  const hide = async () => {
    setGoing(true);
    // Refused, it is said at the corner and asked still.
    const gone = await setHidden(id, true);
    setGoing(false);
    if (gone) onClose();
  };
  return (
    <Over onClose={onClose}>
      <div className="m-modal m-edit-dialog" role="dialog" aria-label={t("hidePersonTitle", { name })} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("hidePersonTitle", { name })}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <ul className="m-hide-person-lines">
          <li><I.EyeOff size={18} /><span>{t("hidePersonWhat")}</span></li>
          <li>
            <I.Gear size={18} />
            <span>
              {t("hidePersonUndoBefore")}
              <button type="button" className="m-link-button" onClick={() => (onClose(), broadcast({ type: "open_preferences", section: "privacy" }))}>{t("preferences")}</button>
              {t("hidePersonUndoAfter")}
            </span>
          </li>
          <li><I.BellOff size={18} /><span>{t("hidePersonUntold")}</span></li>
        </ul>
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={onClose}>{t("cancel")}</button>
          <button type="button" className="m-red" disabled={going} onClick={() => void hide()}>{t("hidePersonGo")}</button>
        </div>
      </div>
    </Over>
  );
}

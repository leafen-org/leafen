// Asked before a canvas or a list is shared with a conversation's people by
// what is done with it there — put in the channel's canvas, or at its top as a
// tab —: what they may do with it from then on, to edit it or to view it.
import { useState, type ReactNode } from "react";

import { Over } from "./Confirm";
import * as I from "./icons";
import { SelectField } from "./SelectField";
import type { Word, Words } from "./words";
import "./shareWithAsk.css";

export type ShareLevel = "write" | "read";
const LEVELS: [ShareLevel, Word][] = [["write", "mayEdit"], ["read", "mayView"]];

/** label is the question as plain words, title as it is drawn; children what sharing it does; no what leaves it as it is. */
export function ShareWithAsk(o: { t: Words; label: string; title: ReactNode; no: Word; onClose: () => void; onShare: (level: ShareLevel) => void; children: ReactNode }) {
  const { t, onClose } = o;
  const [level, setLevel] = useState<ShareLevel>("write");
  return (
    <Over onClose={onClose}>
      <div className="m-modal m-edit-dialog m-share-ask" role="alertdialog" aria-label={o.label} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{o.title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <p>{o.children}</p>
        <div className="m-modal-buttons">
          <SelectField small label={t("accessLevel")} value={level} onChange={(value) => setLevel(value as ShareLevel)} options={LEVELS.map(([value, word]) => ({ value, label: t(word) }))} />
          <button type="button" className="m-outline" onClick={onClose}>{t(o.no)}</button>
          <button type="button" className="m-green" autoFocus onClick={() => (onClose(), o.onShare(level))}>{t("share")}</button>
        </div>
      </div>
    </Over>
  );
}

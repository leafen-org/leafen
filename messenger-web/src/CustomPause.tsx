// Pausing until a day and a clock of one's own ("사용자 지정..."): the
// notifications', or a focus's.
import { useState } from "react";

import { DateField, TimeField } from "./Calendar";
import { Over } from "./Confirm";
import * as I from "./icons";
import type { Words } from "./words";

/** Minutes until a time, at least one. */
export function minutesUntil(at: Date): number {
  return Math.max(1, Math.round((at.getTime() - Date.now()) / 60000));
}

export function CustomPause(props: { t: Words; language: string; title?: string; onClose: () => void; onPause: (minutes: number) => void }) {
  const { t, language } = props;
  const title = props.title ?? t("pauseNotifications");
  const [at, setAt] = useState(() => new Date(Math.ceil((Date.now() + 1) / 1800000) * 1800000));
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-edit-dialog m-pause-dialog" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <p className="m-field-label">{t("pauseUntil")}</p>
        <div className="m-pause-until">
          <DateField
            t={t}
            language={language}
            label={t("pauseUntil")}
            value={at}
            min={new Date()}
            whole
            onPick={(day) => setAt(new Date(day.getFullYear(), day.getMonth(), day.getDate(), at.getHours(), at.getMinutes()))}
          />
          <p className="m-field-label">{t("time")}</p>
          <TimeField t={t} language={language} label={t("time")} value={at} min={new Date()} onPick={setAt} />
        </div>
        <div className="m-modal-buttons">
          <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={at.getTime() <= Date.now()} onClick={() => props.onPause(minutesUntil(at))}>{t("save")}</button>
        </div>
      </div>
    </Over>
  );
}

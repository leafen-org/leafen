// What is asked back where "/remind" didn't say a time known for sure: when
// — soon, tomorrow, next week, or again and again at a time of day on some
// day —, answered there and then with the words already written.
import { useState } from "react";

import { sayWhy } from "./act";
import { TimeField } from "./Calendar";
import { reminderClock } from "./myPrefs";
import { setReminder, type ReminderNote } from "./remind";
import { weekdayName } from "./remindSay";
import { firstOf } from "./remindWhen";
import { reminderChoices } from "./schedule";
import { SelectField } from "./SelectField";
import { messengerLanguage, type Words } from "./words";

const REPEAT = "repeat";
const usualTime = () => {
  const now = new Date();
  return new Date(now.getFullYear(), now.getMonth(), now.getDate(), ...reminderClock());
};

export function RemindAsk({ t, note, onDone }: { t: Words; note: Extract<ReminderNote, { kind: "when" }>; onDone: () => void }) {
  const language = messengerLanguage();
  const [when, setWhen] = useState("");
  const [time, setTime] = useState(usualTime);
  const [often, setOften] = useState("");
  const [busy, setBusy] = useState(false);
  const choices = reminderChoices(t, language);
  const days = [
    { value: "daily", label: t("everyDay") },
    { value: "weekdays", label: t("wfWeekdays") },
    ...[1, 2, 3, 4, 5, 6, 0].map((day) => ({ value: String(day), label: t("remindEveryDay", { day: weekdayName(day, language) }) })),
  ];
  const set = async () => {
    setBusy(true);
    // The times are from now, not from when the list was drawn.
    const chosen = when === REPEAT ? firstOf(often, [time.getHours(), time.getMinutes()]) : { at: reminderChoices(t, language)[Number(when)]![1] };
    const why = await setReminder(t, note.channel, { ...chosen, what: note.what }, note);
    setBusy(false);
    if (why) sayWhy(why);
    else onDone();
  };
  return (
    <div className="m-reminder-note">
      <span>{`“${note.what}”`}</span>
      <div className="m-reminder-buttons">
        <SelectField small label={t("remindWhenAsk")} placeholder={t("remindWhenAsk")} value={when} onChange={setWhen}
          options={[...choices.map(([label], at) => ({ value: String(at), label })), { value: REPEAT, label: t("wfRepeat") }]} />
        {when === REPEAT && <TimeField t={t} language={language} label={t("time")} value={time} step={15} onPick={setTime} />}
        {when === REPEAT && <SelectField small label={t("exportFrequency")} placeholder={t("exportFrequency")} value={often} onChange={setOften} options={days} />}
      </div>
      <div className="m-reminder-buttons">
        <button type="button" className="m-block-button" onClick={onDone}>{t("cancel")}</button>
        <button type="button" className="m-block-button" disabled={busy || !when || (when === REPEAT && !often)} onClick={() => void set()}>{t("cmdRemind")}</button>
      </div>
    </div>
  );
}

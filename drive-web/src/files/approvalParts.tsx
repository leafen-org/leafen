// What the approvals' screens share: how a time is written there, a
// reviewer's face with their answer on it, the buttons a due time is put on
// and taken off with, and the way to send the makers a word.
import { useRef, useState } from "react";
import { endOf } from "@leafen/shared-web/readingSides";
import type { Approval, DriveUser } from "../api";
import { formatDay, formatTime } from "../format";
import { language, t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { Calendar } from "../share/Expiry";
import { Face } from "../share/parts";
import { FEEDBACK_URL } from "../shell/guide";

export const named = (person: DriveUser) => person.displayName || person.emailAddress;
export type Response = Approval["reviewerResponses"][number]["response"];
const marks = { NO_RESPONSE: "clock", APPROVED: "check", DECLINED: "close" } as const;

/** When an approval is due: its day with the weekday, and the time. */
export function writtenDue(iso: string, between = " "): string {
  const when = new Date(iso);
  const date = when.toLocaleDateString(language(), { month: "long", day: "numeric", weekday: "short" });
  return `${date}${between}${when.toLocaleTimeString(language(), { hour: "numeric", minute: "2-digit" })}`;
}

/** A day by its numbers alone. */
export const numbered = (iso: string) => new Date(iso).toLocaleDateString(language(), { year: "numeric", month: "numeric", day: "numeric" });

/** When a step was taken: just now, the time today, and the day with it before. */
export function stepped(iso: string): string {
  const when = new Date(iso);
  if (Date.now() - when.getTime() < 60_000) return t("approval.justNow");
  return when.toDateString() === new Date().toDateString() ? formatTime(iso) : `${formatDay(iso)}, ${formatTime(iso)}`;
}

/** An approval's state as a colour: given, refused or taken back, or none while it is waited for. */
export const toneOf = (status: Approval["status"]) => (status === "APPROVED" ? "good" : status === "IN_PROGRESS" ? "" : "bad");

/** A reviewer's face with their answer on it; none once nothing is waited for. */
export function Reviewer({ person, response }: { person: DriveUser; response: Response | null }) {
  return (
    <span className="approval-face" title={`${named(person)}${response ? ` · ${t(`approval.response.${response}` as MessageKey)}` : ""}`}>
      <Face name={named(person)} />
      {response && (
        <span className={`approval-mark ${response.toLowerCase()}`}>
          <Icon name={marks[response]} size={12} />
        </span>
      )}
    </span>
  );
}

/** The time a due date is first offered at: six in the evening, today's while it is to come. */
function offered(): Date {
  const when = new Date();
  if (when.getHours() >= 18) when.setDate(when.getDate() + 1);
  when.setHours(18, 0, 0, 0);
  return when;
}

/** A due time being put on: pressed, its calendar. `pill` is the button with its words, which then says the time, with what takes it off. */
export function DueButton({ value, pill, onPick }: { value: string; pill: boolean; /** Told "" when it is taken off. */ onPick: (when: string) => void }) {
  const button = useRef<HTMLButtonElement>(null);
  const [from, setFrom] = useState<DOMRect | null>(null);
  const open = () => {
    const box = button.current?.getBoundingClientRect();
    // Beside the button where it has words; from its start otherwise.
    if (box) setFrom(pill ? new DOMRect(endOf(box), box.top, 0, box.height) : box);
  };
  return (
    <>
      {pill ? (
        <span className={value ? "approval-due set" : "approval-due"}>
          <button ref={button} type="button" onClick={open}>
            <Icon name="clock" size={18} /> {value ? writtenDue(value) : t("approval.due")}
          </button>
          {value && (
            <button type="button" aria-label={t("approval.dueRemove")} onClick={() => onPick("")}>
              <Icon name="close" size={18} />
            </button>
          )}
        </span>
      ) : (
        <button ref={button} type="button" className="icon-button small" aria-label={t("approval.due")} data-tip={t("approval.due")} onClick={open}>
          <Icon name="clock" size={22} />
        </button>
      )}
      {from && <Calendar due from={from} value={value ? new Date(value) : offered()} onClose={() => setFrom(null)} onPick={(when) => (setFrom(null), onPick(when))} />}
    </>
  );
}

/** The way to send the makers a word, at the foot of the approvals and of a request's window. */
export const Feedback = () => <a className="approval-feedback" href={FEEDBACK_URL} target="_blank" rel="noreferrer">{t("help.feedback")}</a>;

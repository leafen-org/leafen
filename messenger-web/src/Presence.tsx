// The marks beside people: whether they are active (a filled green dot) or away
// (an empty one), each with a z while their notifications are paused — on the
// corner of a photo or beside a name — and their status's emoji, which says the
// status and until when while hovered.
import { useContext } from "react";

import { emojiChar } from "./emoji";
import { EmojiFace } from "./EmojiFace";
import { PeopleContext, statusOf, type User } from "./usePeople";
import { usePresence, type Presence } from "./usePresence";
import { Avatar } from "./ui";
import type { Word, Words } from "./words";
import { clockShape } from "./myPrefs";

/** A standing in words: "Active, notifications snoozed". */
export function presenceWords(t: Words, presence: Presence): string {
  return t(presence.active ? (presence.paused ? "presenceOnPaused" : "presenceOn") : presence.paused ? "presenceAwayPaused" : "presenceAway");
}

/** A person's mark; its size is the square it is drawn in. A bot is
 * neither here nor away, nor is someone who left, and they have none. */
export function PresenceMark({ t, id, size = 14 }: { t: Words; id: string; size?: number }) {
  const presence = usePresence(id);
  const user = useContext(PeopleContext).users[id];
  if (user?.is_bot || user?.deleted) return null;
  return <PresenceDot presence={presence} size={size} label={presenceWords(t, presence)} />;
}

export function PresenceDot({ presence, size, label }: { presence: Presence; size: number; label: string }) {
  const { active, paused } = presence;
  return (
    <svg className={`m-presence${active ? " m-active" : ""}`} width={size} height={size} viewBox="0 0 16 16" role="img" aria-label={label}>
      {paused ? (
        <>
          {active ? (
            <path className="m-presence-fill" d="M7.6 4.2A5 5 0 1 0 12.9 10H9.6a2 2 0 0 1-2-2Z" />
          ) : (
            <path className="m-presence-line" d="M7.2 5A4.2 4.2 0 1 0 12 9.6" />
          )}
          <path className="m-presence-line" d="M10.2 2.2h3.6l-3.6 4.4h3.6" />
        </>
      ) : active ? (
        <circle className="m-presence-fill" cx="8" cy="8" r="5" />
      ) : (
        <circle className="m-presence-line" cx="8" cy="8" r="4.2" />
      )}
    </svg>
  );
}

/** A person's photo with their mark on its corner. */
export function Face({ t, name, id, size }: { t: Words; name: string; id: string; size: number }) {
  return (
    <span className={`m-face${size > 30 ? " m-face-big" : ""}`}>
      <Avatar name={name} size={size} id={id} />
      <PresenceMark t={t} id={id} size={size > 30 ? 16 : 12} />
    </span>
  );
}

// The suggestions a status may have been taken from, each person reading it
// in their own language.
const SUGGESTED: Record<string, Word> = {
  "Meeting now": "statusMeetingNow",
  "On the way": "statusOnTheWay",
  "Working from home": "statusFromHome",
  "On vacation": "statusOnVacation",
  "Sick day": "statusSickDay",
  // What a workspace made before those suggests.
  "In a meeting": "statusMeeting",
  Commuting: "statusCommuting",
  "Out sick": "statusSick",
  Vacationing: "statusVacation",
  "Working remotely": "statusRemote",
  "In focus mode": "statusFocus",
  "Outside working hours": "statusOffHours",
  "In a huddle": "statusHuddle",
};

/** Whether a status is a suggestion's of being away on vacation: it takes its days and pauses notifications. */
export const isVacation = (canonical?: string) => canonical === "On vacation" || canonical === "Vacationing";

/** A status's words: a suggestion's in the reader's language, else as written. */
export function statusWords(t: Words, text: string, canonical?: string): string {
  const word = SUGGESTED[canonical ?? ""];
  return word ? t(word) : text;
}

export function emojiOf(code: string): string {
  return emojiChar(code.replace(/^:|:$/g, "")) ?? code;
}

/** Until when a status lasts: its clock today, else its day too; "" for good. */
export function untilWords(t: Words, language: string, expires: number): string {
  if (!expires) return "";
  const at = new Date(expires * 1000);
  const today = at.toDateString() === new Date().toDateString();
  return t("untilWhen", {
    when: new Intl.DateTimeFormat(language, today ? clockShape() : { month: "long", day: "numeric", ...clockShape() }).format(at),
  });
}

/** "External" beside the name of someone of another organization. */
export function ExternalMark({ t, id }: { t: Words; id?: string }) {
  const user: User | undefined = useContext(PeopleContext).users[id ?? ""];
  if (!user?.is_external) return null;
  return <span className="m-bot-word m-external-word">{t("externalWord")}</span>;
}

/** The emoji of a person's status beside their name, nothing without one. */
export function StatusEmoji({ t, language, id }: { t: Words; language: string; id?: string }) {
  const user: User | undefined = useContext(PeopleContext).users[id ?? ""];
  const status = user && statusOf(user);
  if (!status?.emoji) return null;
  const char = <EmojiFace name={status.emoji} />;
  const words = statusWords(t, status.text, status.canonical);
  return (
    <span className="m-status-mark" aria-label={words || undefined} role="img">
      {char}
      {words && (
        <span className="m-status-tip" aria-hidden="true">
          <span>
            {char} <strong>{words}</strong>
          </span>
          {status.expires > 0 && <small>{untilWords(t, language, status.expires)}</small>}
        </span>
      )}
    </span>
  );
}

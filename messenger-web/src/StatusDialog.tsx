// "상태 설정": the emoji and words of one's status — the field ready to type in
// as it opens —, the statuses that begin later, those set lately and the
// workspace's suggestions while the field is empty; once it says something, how
// long it lasts (today, unless a suggestion says otherwise, or from when to
// when) and whether notifications are paused with it. A status that begins
// later is kept (users.scheduledStatus.*) and the window stays, listing it.
import { useEffect, useRef, useState } from "react";

import { act, sayWhy } from "./act";
import { callMethod, list } from "./api";
import { DateField, startOfDay, TimeField } from "./Calendar";
import { Over } from "./Confirm";
import { EmojiPicker } from "./EmojiPicker";
import { EmojiFace } from "./EmojiFace";
import { ReadFailed, whyWords } from "./FailedLine";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { emojiOf, isVacation, statusWords } from "./Presence";
import { SelectField } from "./SelectField";
import type { ScheduledStatus } from "./statusesWire.generated";
import { Under } from "./Under";
import { statusOf, type User } from "./usePeople";
import type { Word, Words } from "./words";
import { clockShape } from "./myPrefs";
import { clearStatus, writeStatus } from "./myStatus";
import { dropRecentStatus, keepRecentStatus, useRecentStatuses, type Lasts, type RecentStatus } from "./recentStatuses";

const LASTS: [Lasts, Word][] = [
  ["never", "lastsNever"],
  ["half", "minutes30"],
  ["hour", "forOneHour"],
  ["four", "hours4"],
  ["today", "today"],
  ["week", "thisWeek"],
  ["custom", "pickStartAndEnd"],
];
// How long a workspace's suggestion lasts, by the Web API's names. A vacation's
// is asked: from when to when, with notifications paused.
const PRESET_LASTS: Record<string, Lasts> = { thirty_minutes: "half", one_hour: "hour", four_hours: "four", all_day: "today", this_week: "week", no_expiration: "never" };

// One pending is shown at the press, until the server's list is read again.
type Scheduled = ScheduledStatus & { pending?: boolean };

const HALF_HOUR = 1_800_000;
// The emoji of a status of words alone.
const PLAIN_EMOJI = ":speech_balloon:";
const seconds = (at: Date) => Math.floor(at.getTime() / 1000);
const minuteOf = (at: Date) => new Date(Math.floor(at.getTime() / 60_000) * 60_000);

// A status set from now ends tomorrow at the hour after this one.
function tomorrowNextHour(): Date {
  const now = new Date();
  return new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1, now.getHours() + 1);
}

/** When a status set now ends, 0 for one that stays. */
function endOf(lasts: Lasts, end: Date): number {
  const now = new Date();
  if (lasts === "half") return seconds(now) + 1800;
  if (lasts === "hour") return seconds(now) + 3600;
  if (lasts === "four") return seconds(now) + 4 * 3600;
  const day = startOfDay(now);
  if (lasts === "today") return seconds(new Date(day.getFullYear(), day.getMonth(), day.getDate() + 1)) - 1;
  // To the end of Sunday, the week's last day.
  if (lasts === "week") return seconds(new Date(day.getFullYear(), day.getMonth(), day.getDate() + ((7 - day.getDay()) % 7) + 1)) - 1;
  return lasts === "custom" ? seconds(end) : 0;
}

export function StatusDialog(props: { t: Words; language: string; workspace: string; user: User; onClose: () => void; say: (text: string) => void }) {
  const { t, language } = props;
  const now = statusOf(props.user);
  const [emoji, setEmoji] = useState(now?.emoji ?? "");
  const [text, setText] = useState(now ? statusWords(t, now.text, now.canonical) : "");
  // The suggestion the words came from, until they are changed.
  const [canonical, setCanonical] = useState(now?.canonical ?? "");
  const [lasts, setLasts] = useState<Lasts | "kept">(now ? "kept" : "today");
  const [start, setStart] = useState(() => minuteOf(new Date()));
  const [end, setEnd] = useState(tomorrowNextHour);
  const [pause, setPause] = useState(false);
  // A vacation says it pauses notifications, and offers not to.
  const [away, setAway] = useState(false);
  const [editing, setEditing] = useState<string | null>(null);
  const [touched, setTouched] = useState(false);
  const [presets, setPresets] = useState<string[][]>([]);
  // The statuses set for later; null while unread, with why when they couldn't be.
  const [scheduled, setScheduled] = useState<Scheduled[] | null>(null);
  const [scheduledWhy, setScheduledWhy] = useState("");
  const [dropping, setDropping] = useState<Scheduled | null>(null);
  const [picking, setPicking] = useState(false);
  const [refusal, setRefusal] = useState("");
  const field = useRef<HTMLInputElement>(null);
  const opener = useRef<HTMLButtonElement>(null);
  const recents = useRecentStatuses();

  const loadScheduled = () =>
    void callMethod("users.scheduledStatus.list").then((answer) => {
      const found = list(answer, "scheduled_statuses");
      if (found) setScheduled(found);
      setScheduledWhy(found ? "" : String((answer as { error?: string }).error));
    });
  useEffect(() => {
    field.current?.focus();
    loadScheduled();
    void callMethod("team.prefs.get").then((answer) => {
      // quiet: the workspace's own statuses are offered once read; the usual ones show meanwhile.
      if (answer.ok) setPresets(answer.prefs.custom_status_presets ?? []);
    });
  }, []);

  const filled = Boolean(emoji || text.trim());
  // Already on, and nothing changed yet: the window offers to clear it.
  const asItWas = Boolean(now) && !touched && editing === null;
  const clearAll = () => {
    setEmoji("");
    setText("");
    setCanonical("");
    setLasts("today");
    setPause(false);
    setAway(false);
    setTouched(false);
    setEditing(null);
    field.current?.focus();
  };
  const take = (preset: string[]) => {
    const [code, words, name, length] = preset;
    setEmoji(code);
    setText(statusWords(t, words, name));
    setCanonical(name);
    const vacation = isVacation(name);
    setLasts(vacation ? "custom" : PRESET_LASTS[length] ?? "never");
    setAway(vacation);
    setPause(vacation);
    setTouched(true);
  };
  const takeRecent = (one: RecentStatus) => {
    setEmoji(one.emoji);
    setText(one.text);
    setCanonical("");
    setLasts(one.lasts);
    setAway(false);
    setPause(false);
    setTouched(true);
    field.current?.focus();
  };
  const open = (one: Scheduled) => {
    setEditing(one.id);
    setEmoji(one.status_emoji);
    setText(statusWords(t, one.status_text, one.status_text_canonical));
    setCanonical(one.status_text_canonical ?? "");
    setLasts("custom");
    setStart(new Date(one.start_ts * 1000));
    setEnd(new Date(one.end_ts * 1000));
    setPause(Boolean(one.pause_notifications));
    setAway(isVacation(one.status_text_canonical));
    setTouched(true);
  };
  // The start moved past the end takes it along, an hour after.
  const startAt = (at: Date) => {
    setStart(at);
    if (end.getTime() <= at.getTime()) setEnd(new Date(at.getTime() + 2 * HALF_HOUR));
  };
  const onDay = (day: Date, clock: Date) => new Date(day.getFullYear(), day.getMonth(), day.getDate(), clock.getHours(), clock.getMinutes());

  // Taken off at the press; refused, it is drawn again and said.
  const clear = () => {
    props.onClose();
    void clearStatus(props.user);
  };
  // A status for later shows in the window's list at the press, the form
  // emptied; refused, the form comes back as it was, saying so.
  const scheduleLater = async (words: Pick<Scheduled, "status_text" | "status_text_canonical" | "status_emoji">) => {
    const form = { emoji, text, canonical, lasts, start, end, pause, away, editing };
    const shown: Scheduled = { ...words, id: editing ?? `pending-${Date.now()}`, start_ts: seconds(start), end_ts: seconds(end), pause_notifications: pause, pending: true };
    setScheduled((list) => [...(list ?? []).filter((one) => one.id !== editing), shown].sort((a, b) => a.start_ts - b.start_ts));
    props.say(t(editing ? "statusUpdated" : "statusScheduled"));
    clearAll();
    const answer = await callMethod("users.scheduledStatus.set", {
      ...words,
      ...(form.editing ? { id: form.editing } : {}),
      start_ts: String(shown.start_ts),
      end_ts: String(shown.end_ts),
      pause_notifications: String(form.pause),
    });
    if (!answer.ok) {
      setScheduled((list) => list && list.filter((one) => one !== shown));
      setEmoji(form.emoji);
      setText(form.text);
      setCanonical(form.canonical);
      setLasts(form.lasts);
      setStart(form.start);
      setEnd(form.end);
      setPause(form.pause);
      setAway(form.away);
      setEditing(form.editing);
      setTouched(true);
      setRefusal(whyWords(t, answer.error));
    }
    loadScheduled();
  };
  const save = () => {
    const words = { status_text: text.trim(), status_text_canonical: canonical, status_emoji: emoji };
    const later = lasts === "custom" && start.getTime() > Date.now() + 60_000;
    if (lasts === "custom" && end.getTime() <= Math.max(start.getTime(), Date.now())) return setRefusal(t("endAfterStart"));
    setRefusal("");
    if (later) return void scheduleLater(words);
    const expires = lasts === "kept" ? (now?.expires ?? 0) : endOf(lasts, end);
    const was = editing;
    // One's own words are offered again under "Recent"; a suggestion is below them already.
    if (!canonical && lasts !== "kept" && lasts !== "custom") keepRecentStatus({ emoji, text: words.status_text, lasts });
    props.onClose();
    // The one set for later it was is taken away once it is on: left, it
    // would come on again at its time.
    void writeStatus(props.user, { ...words, status_expiration: expires }, { pause_notifications: String(pause) }).then(
      (on) => void (on && was && act("users.scheduledStatus.delete", { id: was })),
    );
  };
  // Gone from the list at the press; refused, it comes back, saying why.
  const drop = async (one: Scheduled) => {
    setDropping(null);
    setScheduled((list) => list && list.filter((other) => other.id !== one.id));
    props.say(t("scheduledStatusRemoved"));
    const answer = await callMethod("users.scheduledStatus.delete", { id: one.id });
    if (!answer.ok) sayWhy(answer.error);
    loadScheduled();
  };

  const clock = new Intl.DateTimeFormat(language, clockShape());
  const dayClock = new Intl.DateTimeFormat(language, { month: "long", day: "numeric", ...clockShape() });
  const dayOnly = new Intl.DateTimeFormat(language, { month: "long", day: "numeric" });
  // A day near is said — today, tomorrow, else its date — and its time after a comma.
  const dayAt = (at: Date) => {
    const today = new Date();
    const tomorrow = new Date(today.getFullYear(), today.getMonth(), today.getDate() + 1);
    const day = at.toDateString() === today.toDateString() ? t("today") : at.toDateString() === tomorrow.toDateString() ? t("tomorrow") : dayOnly.format(at);
    return t("statusDayTime", { day, time: clock.format(at) });
  };
  const span = (one: Scheduled) => {
    const from = new Date(one.start_ts * 1000);
    const to = new Date(one.end_ts * 1000);
    return `${dayAt(from)} - ${from.toDateString() === to.toDateString() ? clock.format(to) : dayAt(to)}`;
  };
  const lengthWord = (preset: string[]) =>
    isVacation(preset[2]) ? t("setStartAndEnd") : t(LASTS.find(([key]) => key === (PRESET_LASTS[preset[3]] ?? "never"))?.[1] ?? "lastsNever");

  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-status-dialog" role="dialog" aria-label={t(editing ? "editStatus" : "setStatus")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t(editing ? "editStatus" : "setStatus")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={20} /></button>
        </div>
        <form
          onSubmit={(event) => {
            event.preventDefault();
            if (filled && !asItWas) save();
          }}
        >
          <div className="m-status-field">
            <button ref={opener} type="button" className="m-status-emoji-button" aria-label={t("statusEmoji")} onClick={() => setPicking(!picking)}>
              {emoji ? <EmojiFace name={emoji} /> : text.trim() ? emojiOf(PLAIN_EMOJI) : <I.Smile size={20} />}
            </button>
            <input
              ref={field}
              value={text}
              maxLength={100}
              aria-label={t("whatStatus")}
              placeholder={t("whatStatus")}
              onChange={(event) => {
                setText(event.target.value);
                setCanonical("");
                setTouched(true);
                if (lasts === "kept") setLasts("today");
              }}
            />
            {filled && <button type="button" className="m-icon-button m-status-clear" aria-label={t("clearAll")} onClick={clearAll}><I.Close size={14} /></button>}
            {picking && (
              // Closed without a pick (Esc, a press beside it), the button that opened it has the focus again.
              <Under plain label={t("statusEmoji")} onClose={() => (setPicking(false), opener.current?.focus())}>
                <EmojiPicker
                  t={t}
                  onClose={() => (setPicking(false), opener.current?.focus())}
                  onPick={(name) => {
                    setPicking(false);
                    setEmoji(`:${name}:`);
                    setTouched(true);
                    field.current?.focus();
                  }}
                />
              </Under>
            )}
          </div>
          {!filled ? (
            <div className="m-status-lists">
              {scheduledWhy && <ReadFailed t={t} why={scheduledWhy} words={t("scheduledStatusesFailed")} onRetry={loadScheduled} />}
              {scheduled && scheduled.length > 0 && <h3>{t("scheduledStatuses")}</h3>}
              {(scheduled ?? []).map((one) => (
                <div key={one.id} className="m-status-row">
                  <button type="button" onClick={() => !one.pending && open(one)}>
                    <span className="m-status-emoji"><EmojiFace name={one.status_emoji} /></span>
                    <strong>{statusWords(t, one.status_text, one.status_text_canonical)}</strong>
                    <span className="m-dim">— {span(one)}</span>
                  </button>
                  <button type="button" className="m-icon-button" aria-label={t("deleteStatus")} onClick={() => !one.pending && setDropping(one)}><I.Close size={16} /></button>
                </div>
              ))}
              {recents.length > 0 && <h3>{t("recentStatuses")}</h3>}
              {recents.map((one) => (
                <div key={`${one.emoji}|${one.text}`} className="m-status-row">
                  <button type="button" onClick={() => takeRecent(one)}>
                    <span className="m-status-emoji">{one.emoji ? <EmojiFace name={one.emoji} /> : emojiOf(PLAIN_EMOJI)}</span>
                    <strong>{one.text}</strong>
                    <span className="m-dim">— {t(LASTS.find(([key]) => key === one.lasts)?.[1] ?? "today")}</span>
                  </button>
                  <button type="button" className="m-icon-button" aria-label={t("recentStatusRemove", { status: one.text || one.emoji })} onClick={() => dropRecentStatus(one)}>
                    <I.Close size={16} />
                  </button>
                </div>
              ))}
              {presets.length > 0 && <h3>{t("statusesFor", { workspace: props.workspace })}</h3>}
              {presets.map((preset) => (
                <div key={preset.join("|")} className="m-status-row">
                  <button type="button" onClick={() => take(preset)}>
                    <span className="m-status-emoji">{emojiOf(preset[0])}</span>
                    <strong>{statusWords(t, preset[1], preset[2])}</strong>
                    <span className="m-dim">— {lengthWord(preset)}</span>
                  </button>
                </div>
              ))}
            </div>
          ) : (
            <>
              {away && (
                <p className="m-status-away">
                  {pause ? (
                    <>
                      <I.BellOff size={14} /> {t("statusPauses")}{" "}
                      <button type="button" className="m-link-button" onClick={() => setPause(false)}>{t("optOut")}</button>
                    </>
                  ) : (
                    t("statusPausesNot")
                  )}
                </p>
              )}
              <label className="m-field-label" htmlFor="m-status-lasts">{t("howLong")}</label>
              <SelectField
                id="m-status-lasts"
                label={t("howLong")}
                value={lasts}
                options={[
                  ...(lasts === "kept"
                    ? [{ value: "kept", label: now?.expires ? (new Date(now.expires * 1000).toDateString() === new Date().toDateString() ? clock : dayClock).format(new Date(now.expires * 1000)) : t("lastsNever") }]
                    : []),
                  ...LASTS.map(([key, word]) => ({ value: key, label: t(word) })),
                ]}
                onChange={(value) => {
                  setLasts(value as Lasts);
                  setTouched(true);
                }}
              />
              {lasts === "custom" && (
                <div className="m-status-span">
                  <span>{t("startWord")}</span>
                  <DateField t={t} language={language} label={t("startWord")} value={start} min={new Date()} typed onPick={(day) => startAt(onDay(day, start))} />
                  <TimeField t={t} language={language} label={t("startTime")} value={start} min={new Date()} onPick={startAt} />
                  <span>{t("endWord")}</span>
                  <DateField t={t} language={language} label={t("endWord")} value={end} min={start} typed onPick={(day) => setEnd(onDay(day, end))} />
                  <TimeField t={t} language={language} label={t("endTime")} value={end} min={new Date(start.getTime() + 60_000)} onPick={setEnd} />
                </div>
              )}
              {!away && !asItWas && (
                <label className="m-check-line">
                  <input type="checkbox" checked={pause} onChange={(event) => setPause(event.target.checked)} />
                  <span>{t("pauseUntilCleared")}</span>
                </label>
              )}
            </>
          )}
          {refusal && <p className="m-field-error" role="alert">{refusal}</p>}
          <div className="m-modal-buttons">
            {props.user.is_admin && (
              <button type="button" className="m-link-button m-status-presets" onClick={() => (props.onClose(), broadcast({ type: "open_admin", part: "customize" }))}>
                {t("statusPresetsEdit", { workspace: props.workspace })}
              </button>
            )}
            {asItWas && filled ? (
              <button type="button" className="m-outline" onClick={clear}>{t("clearStatus")}</button>
            ) : (
              <>
                <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>
                <button type="submit" className="m-green" disabled={!filled}>{t(editing ? "updateWord" : "save")}</button>
              </>
            )}
          </div>
        </form>
        {dropping && (
          <div className="m-status-drop" role="alertdialog" aria-label={t("deleteStatusAsk")}>
            <strong>{t("deleteStatusAsk")}</strong>
            <span>{t("deleteStatusCalm")}</span>
            <div className="m-modal-buttons">
              <button type="button" className="m-outline" autoFocus onClick={() => setDropping(null)}>{t("keepStatus")}</button>
              <button type="button" className="m-red" onClick={() => void drop(dropping)}>{t("deleteStatus")}</button>
            </div>
          </div>
        )}
        <p className="m-status-hint">{t("statusHint", { keys: /Mac/.test(navigator.platform) ? "⌘ + Shift + Y" : "Ctrl + Shift + Y" })}</p>
      </div>
    </Over>
  );
}

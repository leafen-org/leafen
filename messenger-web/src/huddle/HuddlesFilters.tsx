// The Huddles view's filters: all huddles or only those missed, and at the
// right the conversations they were in (채널), the days they began (날짜, up to
// the last three months), who was in them (대화 상대) and what they hold (포함
// 항목 — a thread with replies). A filter in use is marked on its button. Too
// narrow for them on a line, those at the right fold into one 필터 window.
import { useState, type ReactNode } from "react";

import type { Channel, Group, Person } from "../Frame";
import * as I from "../icons";
import { peopleNames } from "../sidebar";
import { Avatar } from "../ui";
import { DAYS_WORDS, DaysWindow, type DaysKind } from "../search/DaysWindow";
import { Under } from "../Under";
import { HuddlesFilterWindow } from "./HuddlesFilterWindow";
import type { Word, Words } from "../words";

export type HuddleWhen = "" | "today" | "yesterday" | "days7" | "days30" | "months3" | "months12" | "years3" | "picked";
// picked: days put in by hand (날짜 · 이전… · 이후… · 기간…), as Unix seconds — from, and before (0 for no end).
export type HuddleFilters = { missed: boolean; channels: string[]; when: HuddleWhen; with: string[]; thread: boolean; days?: { after: number; until: number } };
export const noHuddleFilters: HuddleFilters = { missed: false, channels: [], when: "", with: [], thread: false };
export const filtering = (filters: HuddleFilters) => filters.channels.length > 0 || filters.when !== "" || filters.with.length > 0 || filters.thread;

const WHEN_WORDS: [HuddleWhen, Word][] = [
  ["", "anyTime"],
  ["today", "today"],
  ["yesterday", "yesterday"],
  ["days7", "last7Days"],
  ["days30", "last30Days"],
  ["months3", "huddlesLast3Months"],
];
// The Files tab's filters go further back.
const LONGER_WORDS: [HuddleWhen, Word][] = [
  ["months12", "last12Months"],
  ["years3", "last3Years"],
];

/** The days a set of filters keeps to: those put in by hand, else its choice's. */
export const daysOfFilters = (filters: HuddleFilters) => (filters.when === "picked" && filters.days) || daysOf(filters.when);

/** The days put in by hand on the calendar: one day, those before or after it, or from one to another. */
export function pickedDays(kind: DaysKind, first: Date, last: Date): { after: number; until: number } {
  const at = (date: Date, by = 0) => Math.floor(new Date(date.getFullYear(), date.getMonth(), date.getDate() + by).getTime() / 1000);
  if (kind === "before") return { after: 0, until: at(first) };
  if (kind === "after") return { after: at(first, 1), until: 0 };
  return { after: at(first), until: at(kind === "between" ? last : first, 1) };
}

/** The days a choice keeps to, Unix seconds: from, and before (0 for now on). */
export function daysOf(when: HuddleWhen, now = new Date()): { after: number; until: number } {
  const day = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const at = (date: Date) => Math.floor(date.getTime() / 1000);
  const back = (days: number, months = 0) => new Date(day.getFullYear(), day.getMonth() - months, day.getDate() - days);
  switch (when) {
    case "today":
      return { after: at(day), until: 0 };
    case "yesterday":
      return { after: at(back(1)), until: at(day) };
    case "days7":
      return { after: at(back(7)), until: 0 };
    case "days30":
      return { after: at(back(30)), until: 0 };
    case "months3":
      return { after: at(back(0, 3)), until: 0 };
    case "months12":
      return { after: at(back(0, 12)), until: 0 };
    case "years3":
      return { after: at(back(0, 36)), until: 0 };
  }
  return { after: 0, until: 0 };
}

export type Choice = { id: string; label: string; mark: ReactNode };

/** The days to keep to, the 날짜 menu: its own choices, then days put in by hand. */
export function WhenChoices(props: { t: Words; when: HuddleWhen; longer?: boolean; onWhen: (when: HuddleWhen) => void; onPicking: (kind: DaysKind) => void }) {
  const { t } = props;
  return (
    <>
      {[...WHEN_WORDS, ...(props.longer ? LONGER_WORDS : [])].map(([when, word]) => (
        <button key={when || "any"} type="button" role="menuitemradio" aria-checked={props.when === when} onClick={() => props.onWhen(when)}>
          <span>{t(word)}</span>
          {props.when === when && <I.Check size={16} />}
        </button>
      ))}
      <div className="m-menu-line" role="separator" />
      {(["on", "before", "after", "between"] as const).map((kind) => (
        <button key={kind} type="button" role="menuitem" onClick={() => props.onPicking(kind)}>
          <span>{kind === "on" ? t("huddlesDate") : t(DAYS_WORDS[kind])}</span>
        </button>
      ))}
    </>
  );
}

/** What the 날짜 field of the filters window says: the choice, or the days put in by hand. */
export const whenWord = (t: Words, when: HuddleWhen) =>
  when === "picked" ? t("huddlesDate") : t([...WHEN_WORDS, ...LONGER_WORDS].find(([one]) => one === when)?.[1] ?? "anyTime");

/** Choices to tick, found by name. */
function Ticks(props: { hint: string; choices: Choice[]; on: string[]; onChange: (on: string[]) => void; empty: string }) {
  const [typed, setTyped] = useState("");
  const wanted = typed.trim().toLowerCase();
  const shown = props.choices.filter((one) => !wanted || one.label.toLowerCase().includes(wanted));
  return (
    <div className="m-search-found">
      <div className="m-search-find">
        <I.Search size={16} />
        <input autoFocus value={typed} placeholder={props.hint} aria-label={props.hint} onChange={(event) => setTyped(event.target.value)} />
      </div>
      <div className="m-search-choices">
        {shown.slice(0, 50).map((one) => (
          <label key={one.id} className="m-check-line">
            <input
              type="checkbox"
              checked={props.on.includes(one.id)}
              onChange={() => props.onChange(props.on.includes(one.id) ? props.on.filter((id) => id !== one.id) : [...props.on, one.id])}
            />
            <span className="m-quick-icon">{one.mark}</span>
            <span>{one.label}</span>
          </label>
        ))}
        {shown.length === 0 && <p className="m-empty">{props.empty}</p>}
      </div>
    </div>
  );
}

export function HuddlesFilters(props: {
  t: Words;
  language: string;
  filters: HuddleFilters;
  sidebar: { channels: Channel[]; people: Person[]; talks: Person[]; groups: Group[] };
  me: string;
  onChange: (filters: HuddleFilters) => void;
}) {
  const { t, filters, sidebar } = props;
  const [open, setOpen] = useState("");
  // The calendar's window for days put in by hand, by its kind.
  const [picking, setPicking] = useState<DaysKind | null>(null);
  // The filters in one window, where the view is too narrow for them on a line.
  const [folded, setFolded] = useState(false);
  const set = (change: Partial<HuddleFilters>) => props.onChange({ ...filters, ...change });
  const places: Choice[] = [
    ...sidebar.channels.map((one) => ({ id: one.id, label: one.name, mark: one.isPrivate ? <I.Lock size={14} /> : <I.Hash size={14} /> })),
    ...sidebar.talks.filter((one) => one.conversation).map((one) => ({ id: one.conversation!, label: one.name, mark: <Avatar name={one.name} size={20} id={one.id} /> })),
    ...sidebar.groups.map((one) => ({ id: one.id, label: one.name || peopleNames(one.people), mark: <I.People size={14} /> })),
  ];
  const people: Choice[] = sidebar.people.filter((one) => one.id !== props.me && !one.bot).map((one) => ({ id: one.id, label: one.name, mark: <Avatar name={one.name} size={20} id={one.id} /> }));
  const chip = (name: string, icon: ReactNode, label: Word, on: boolean, body: ReactNode) => (
    <span className="m-menu-holder">
      <button type="button" className={`m-huddles-chip${on ? " m-huddles-chip-on" : ""}`} aria-expanded={open === name} onClick={() => setOpen(open === name ? "" : name)}>
        {icon}
        <span>{t(label)}</span>
        <I.Caret size={16} />
      </button>
      {open === name && (
        <Under label={t(label)} onClose={() => setOpen("")}>
          {body}
        </Under>
      )}
    </span>
  );
  return (
    <div className="m-huddles-filters m-huddles-inset">
      <div role="group" aria-label={t("huddlesType")}>
        <button type="button" className="m-huddles-chip" aria-pressed={!filters.missed} onClick={() => set({ missed: false })}>{t("huddlesAll")}</button>
        <button type="button" className="m-huddles-chip" aria-pressed={filters.missed} onClick={() => set({ missed: true })}>{t("huddlesMissed")}</button>
      </div>
      <div className="m-huddles-chips">
        {chip("channel", <I.Hash size={16} />, "huddlesChannel", filters.channels.length > 0,
          <Ticks hint={t("huddlesFindChannel")} choices={places} on={filters.channels} onChange={(channels) => set({ channels })} empty={t("searchNoOffer")} />)}
        {chip("when", <I.Calendar size={16} />, "huddlesDate", filters.when !== "",
          <>
            <WhenChoices t={t} when={filters.when} onWhen={(when) => (setOpen(""), set({ when, days: undefined }))} onPicking={(kind) => (setOpen(""), setPicking(kind))} />
          </>)}
        {chip("with", <I.Person size={16} />, "huddlesWithFilter", filters.with.length > 0,
          <Ticks hint={t("huddlesFindPerson")} choices={people} on={filters.with} onChange={(chosen) => set({ with: chosen })} empty={t("searchNoOffer")} />)}
        {picking && (
          <DaysWindow t={t} language={props.language} kind={picking} title={picking === "on" ? t("huddlesDate") : undefined} onClose={() => setPicking(null)}
            onSave={(_, first, last) => (setPicking(null), set({ when: "picked", days: pickedDays(picking, first, last) }))} />
        )}
        {chip("has", <I.Thread size={16} />, "huddlesHas", filters.thread,
          <label className="m-check-line">
            <input type="checkbox" checked={filters.thread} onChange={() => set({ thread: !filters.thread })} />
            <span>{t("huddlesHasThread")}</span>
          </label>)}
      </div>
      <button type="button" className="m-huddles-fold" onClick={() => setFolded(true)}>
        <I.Filter size={16} />
        <span>{t("huddlesFilters")}</span>
      </button>
      {folded && (
        <HuddlesFilterWindow t={t} language={props.language} filters={filters} places={places} people={people} onClose={() => setFolded(false)}
          onApply={(next) => (setFolded(false), props.onChange(next))} />
      )}
    </div>
  );
}

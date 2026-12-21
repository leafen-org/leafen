// The filters over a search's results, as Slack's: whose messages (From) and
// where (In), a press each for the commonest, and behind 더 보기 the rest —
// what is always left out or kept to, whole words alone, with whom, what a
// message holds and how it is kept, its days, its files and reactions. Each
// is written into the line searched (query.ts), so what is on is there to
// read, and to take away by hand.
import { useState, type ReactNode } from "react";

import { frequentlyUsed } from "../emoji";
import { EmojiFace } from "../EmojiFace";
import type { Channel, Person } from "../Frame";
import * as I from "../icons";
import { setMyPref, useMyPref } from "../myPrefs";
import { otherName } from "../peopleNames";
import { Submenu, SubmenuRow } from "../Submenu";
import { Avatar } from "../ui";
import { Under } from "../Under";
import type { Word, Words } from "../words";
import { DAYS_WORDS, DaysWindow, type DaysKind } from "./DaysWindow";
import { FILE_KINDS } from "./named";
import { asks, daysOf, pieces, turned, valuesOf, WHENS, whenOf, without, withDays, withWhen, type Modifier, type When } from "./query";

const WHEN_WORDS: Record<When, Word> = { "": "anyTime", today: "today", yesterday: "yesterday", days7: "last7Days", days30: "last30Days", months12: "last12Months", years3: "last3Years" };

type Choice = { value: string; label: string; also?: string; mark?: ReactNode };

/** People or channels to keep to, found by name. */
function Found({ t, title, hint, choices, line, modifier, onLine }: { t: Words; title?: string; hint: string; choices: Choice[]; line: string; modifier: Modifier; onLine: (line: string) => void }) {
  const [typed, setTyped] = useState("");
  const wanted = typed.trim().toLowerCase();
  const shown = choices.filter((one) => !wanted || `${one.label}\n${one.also ?? ""}`.toLowerCase().includes(wanted));
  // Those on stand first, so they can be taken off without finding them again.
  const [on] = useState(() => new Set(valuesOf(line, modifier)));
  shown.sort((a, b) => Number(on.has(b.value)) - Number(on.has(a.value)));
  return (
    <div className="m-search-found">
      <div className="m-search-find">
        <I.Search size={16} />
        <input autoFocus value={typed} placeholder={hint} aria-label={hint} onChange={(event) => setTyped(event.target.value)} />
      </div>
      {title && !wanted && <div className="m-quick-head">{title}</div>}
      <div className="m-search-choices">
        {shown.slice(0, 50).map((one) => <Tick key={one.value} on={asks(line, modifier, one.value)} label={one.label} mark={one.mark} onChange={() => onLine(turned(line, modifier, one.value))} />)}
        {shown.length === 0 && <p className="m-empty">{t("searchNoOffer")}</p>}
      </div>
    </div>
  );
}

function Tick({ on, label, mark, onChange }: { on: boolean; label: string; mark?: ReactNode; onChange: () => void }) {
  return (
    <label className="m-check-line">
      <input type="checkbox" checked={on} onChange={onChange} />
      {mark && <span className="m-quick-icon">{mark}</span>}
      <span>{label}</span>
    </label>
  );
}

/** A line of 더 보기 opening its own choices, how many of them are on beside it. */
function Sub({ label, mark, count = 0, note, children }: { label: string; mark: ReactNode; count?: number; note?: string; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  // One being written in stays as the mouse leaves it.
  const written = (holder: HTMLElement) => {
    const own = document.activeElement;
    return own?.tagName === "INPUT" && (own as HTMLInputElement).type !== "checkbox" && holder.contains(own);
  };
  return (
    <SubmenuRow open={open} onOpen={() => setOpen(true)} onClose={() => setOpen(false)} stays={written}
      row={<><span className="m-menu-label">{mark}<span>{label}{note && <small>{note}</small>}</span></span>{count > 0 && <span className="m-search-on">{count}</span>}<I.CaretRight size={14} /></>}>
      <Submenu className="m-submenu-right">{children}</Submenu>
    </SubmenuRow>
  );
}

/** A filter with a menu: its words, a mark when it is on. */
export function Dropping({ label, mark, on, name, children }: { label: string; mark: ReactNode; on: boolean; name?: string; children: (close: () => void) => ReactNode }) {
  const [open, setOpen] = useState(false);
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-search-chip" aria-pressed={on} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>{mark} {label} <I.Caret size={10} /></button>
      {open && <Under label={name ?? label} onClose={() => setOpen(false)}><div className="m-search-menu">{children(() => setOpen(false))}</div></Under>}
    </span>
  );
}

export function Filters(props: {
  t: Words;
  language: string;
  line: string;
  onLine: (line: string) => void;
  people: Person[];
  channels: Channel[];
  // Whether messages are what is shown, or files.
  messages: boolean;
  exact: boolean;
  onExact: (exact: boolean) => void;
}) {
  const { t, line, onLine } = props;
  const noBots = useMyPref("search_no_bots") === "true";
  const mine = useMyPref("search_mine") === "true";
  const [days, setDays] = useState<DaysKind | null>(null);
  const people: Choice[] = props.people.map((one) => ({
    value: one.me ? "me" : `<@${one.id}>`,
    label: one.me ? `${one.name} (${t("meWord")})` : one.name,
    also: otherName(one),
    mark: <Avatar name={one.name} size={20} id={one.id} />,
  }));
  const channels: Choice[] = props.channels.map((one) => ({ value: `<#${one.id}>`, label: one.name, mark: one.isPrivate ? <I.Lock size={14} /> : <I.Hash size={14} /> }));
  const toggle = (modifier: Modifier, value: string, words: string, mark?: ReactNode) => (
    <Tick key={`${modifier}:${value}`} on={asks(line, modifier, value)} label={words} mark={mark} onChange={() => onLine(turned(line, modifier, value))} />
  );
  const chip = (on: boolean, words: string, mark: ReactNode, press: () => void) => <button type="button" className="m-search-chip" aria-pressed={on} onClick={press}>{mark} {words}</button>;
  // What a picker's own label says of what is on: the one chosen, or how many.
  const said = (modifier: Modifier, words: string, choices: Choice[]) => {
    const on = valuesOf(line, modifier);
    if (on.length === 0) return words;
    return on.length === 1 ? `${words} ${choices.find((one) => one.value === on[0])?.label ?? (on[0] === "activity" ? t("activity") : on[0])}` : `${words} (${on.length})`;
  };
  const when = whenOf(line);
  const counted = (modifier: Modifier, apart: string[] = []) => valuesOf(line, modifier).filter((one) => !apart.includes(one)).length;
  const reactions = pieces(line).filter((one) => (one.modifier === "has" || one.modifier === "hasmy") && one.value.startsWith(":")).length;
  const holds = counted("has", ["pin"]) - valuesOf(line, "has").filter((one) => one.startsWith(":")).length;
  const kept = counted("is") + (asks(line, "has", "pin") ? 1 : 0) + (asks(line, "in", "activity") ? 1 : 0);
  // Those with a chip of their own are said there.
  const behind = (noBots ? 1 : 0) + (mine ? 1 : 0) + (props.exact ? 1 : 0) + counted("with", ["me"]) + holds - (asks(line, "has", "link") ? 1 : 0)
    + kept - (asks(line, "is", "thread") ? 1 : 0) + (when === "" || when === "days7" ? 0 : 1) + counted("type") + reactions;
  const any = pieces(line).some((one) => one.modifier) || noBots || mine || props.exact;
  const reset = () => {
    onLine(without(line, ["from", "to", "with", "in", "has", "hasmy", "is", "type", "before", "after", "on", "during"]));
    props.onExact(false);
    if (noBots) void setMyPref("search_no_bots", "false");
    if (mine) void setMyPref("search_mine", "false");
  };
  const faces = frequentlyUsed().slice(0, 3);
  const kinds = FILE_KINDS.map(([value, word]) => toggle("type", value, t(word)));
  const dates = (close: () => void) => (
    <>
      {WHENS.map((one) => (
        <button key={one || "any"} type="button" role="menuitemradio" aria-checked={when === one} onClick={() => onLine(withWhen(line, one))}>
          <span className="m-menu-check">{when === one && <I.Check size={14} />}</span>
          <span>{t(WHEN_WORDS[one])}</span>
        </button>
      ))}
      <div className="m-menu-line" role="separator" />
      {(["on", "before", "after", "between"] as const).map((one) => (
        <button key={one} type="button" role="menuitem" onClick={() => (close(), setDays(one))}>
          <span className="m-menu-check" />
          <span>{t(DAYS_WORDS[one])}</span>
        </button>
      ))}
    </>
  );
  const ends = (
    <>
      {any && <button type="button" className="m-link-button" onClick={reset}>{t("resetFilters")}</button>}
      {days && <DaysWindow t={t} language={props.language} kind={days} onClose={() => setDays(null)} onSave={(written) => (setDays(null), onLine(withDays(line, written)))} />}
    </>
  );
  if (!props.messages)
    return (
      <>
        <Dropping label={said("from", t("searchFrom"), people)} mark={<I.Person size={14} />} on={counted("from") > 0}>
          {() => <Found t={t} title={t("searchSuggested")} hint={t("searchPeople")} choices={people} line={line} modifier="from" onLine={onLine} />}
        </Dropping>
        <Dropping label={said("in", t("searchInChip"), channels)} mark={<I.Hash size={14} />} on={counted("in") > 0}>
          {() => <Found t={t} title={t("searchSuggested")} hint={t("searchChannels")} choices={channels} line={line} modifier="in" onLine={onLine} />}
        </Dropping>
        <Dropping label={`${t("searchKinds")}${counted("type") > 0 ? ` (${counted("type")})` : ""}`} mark={null} on={counted("type") > 0} name={t("searchKinds")}>{() => kinds}</Dropping>
        <Dropping label={when ? t(WHEN_WORDS[when]) : when === "" ? t("date") : daysOf(line)} mark={null} on={when !== ""} name={t("date")}>{dates}</Dropping>
        {chip(mine, t("searchMine"), null, () => void setMyPref("search_mine", mine ? "false" : "true"))}
        {ends}
      </>
    );
  return (
    <>
      <Dropping label={said("from", t("searchFrom"), people)} mark={<I.Person size={14} />} on={counted("from") > 0}>
        {() => <Found t={t} title={t("searchSuggested")} hint={t("searchPeople")} choices={people} line={line} modifier="from" onLine={onLine} />}
      </Dropping>
      <Dropping label={said("in", t("searchInChip"), channels)} mark={<I.Hash size={14} />} on={counted("in") > 0}>
        {() => <Found t={t} title={t("searchSuggested")} hint={t("searchChannels")} choices={channels} line={line} modifier="in" onLine={onLine} />}
      </Dropping>
      <span className="m-search-apart" role="separator" />
      {props.messages && chip(asks(line, "with", "me"), t("withMe"), <I.Person size={14} />, () => onLine(turned(line, "with", "me")))}
      {props.messages && chip(asks(line, "has", "link"), t("hasLink"), <I.LinkIcon size={14} />, () => onLine(turned(line, "has", "link")))}
      <span className="m-search-roomy">
      {props.messages && chip(asks(line, "is", "thread"), t("threadsOnly"), <I.Thread size={14} />, () => onLine(turned(line, "is", "thread")))}
      {chip(when === "days7", t("last7Days"), <I.Calendar size={14} />, () => onLine(withWhen(line, when === "days7" ? "" : "days7")))}
      </span>
      <Dropping label={`${t("moreWord")}${behind > 0 ? ` (${behind})` : ""}`} mark={<I.Filter size={14} />} on={behind > 0} name={t("searchMoreFilters")}>
        {(close) => (
          <div className="m-search-behind">
            {props.messages && (
              <>
                <div className="m-quick-head">{t("searchKeptPrefs")}</div>
                <Tick on={noBots} label={t("searchNoBots")} onChange={() => void setMyPref("search_no_bots", noBots ? "false" : "true")} />
                <Tick on={mine} label={t("searchMine")} onChange={() => void setMyPref("search_mine", mine ? "false" : "true")} />
                <div className="m-menu-line" role="separator" />
              </>
            )}
            <div className="m-quick-head">{t("searchResultsWord")}</div>
            <Tick on={props.exact} label={t("searchExact")} onChange={() => props.onExact(!props.exact)} />
            <div className="m-menu-line" role="separator" />
            {props.messages && <Sub label={t("searchTabPeople")} mark={<I.Person size={16} />} count={counted("with")}><Found t={t} hint={t("searchPeople")} choices={people} line={line} modifier="with" onLine={onLine} /></Sub>}
            {props.messages && <Sub label={t("searchHas")} mark={<I.Bubbles size={16} />} count={holds}>{toggle("has", "file", t("searchHasFile"))}{toggle("has", "link", t("searchHasLink"))}{toggle("has", "reaction", t("searchHasReaction"))}</Sub>}
            {props.messages && (
              <Sub label={t("searchIs")} mark={<I.Bubbles size={16} />} count={kept}>
                {toggle("is", "dm", t("searchIsDirect"))}{toggle("is", "thread", t("searchIsThread"))}{toggle("is", "saved", t("searchIsSaved"))}{toggle("is", "todo", t("todos"))}{toggle("has", "pin", t("searchIsPinned"))}{toggle("in", "activity", t("searchInActivity"))}
              </Sub>
            )}
            <Sub label={t("date")} mark={<I.Calendar size={16} />} note={when === "" ? undefined : when ? t(WHEN_WORDS[when]) : daysOf(line)}>
              {dates(close)}
            </Sub>
            <Sub label={t("searchKinds")} mark={<I.Files size={16} />} count={counted("type")}>{kinds}</Sub>
            {props.messages && (
              <Sub label={t("searchReactions")} mark={<I.Smile size={16} />} count={reactions}>
                <div className="m-quick-head">{t("searchReactedByMe")}</div>
                {faces.map((one) => toggle("hasmy", `:${one.name}:`, `:${one.name}:`, <EmojiFace name={one.name} />))}
                <div className="m-menu-line" role="separator" />
                <div className="m-quick-head">{t("searchReactedByAny")}</div>
                {faces.map((one) => toggle("has", `:${one.name}:`, `:${one.name}:`, <EmojiFace name={one.name} />))}
              </Sub>
            )}
          </div>
        )}
      </Dropping>
      {ends}
    </>
  );
}

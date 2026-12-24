// The huddles of the reader's conversations, the Huddles view: its header's 새
// 허들, the band about huddles until closed, those going on — else cards
// suggesting one where the reader huddled most this past week —, the filters
// (HuddlesFilters.tsx), and those they took part in or missed, the latest
// first, under the days they fall in: today, yesterday, this week, last week,
// and before. Each is a card (HuddleListRow.tsx); its faces open a window
// naming its people (HuddlePeople.tsx).
import { useEffect, useRef, useState } from "react";

import { act } from "../act";
import { callMethod, list } from "../api";
import { useCopied } from "../copy";
import { whyWords } from "../FailedLine";
import { conversationName, type Channel, type Conversation, type Group, type Person } from "../Frame";
import * as I from "../icons";
import { useLive } from "../liveBus";
import { setMyPref, useMyPref } from "../myPrefs";
import type { Word, Words } from "../words";
import { joined } from "../useRead";
import type { Room } from "./picks";
import { HuddleListRow, huddleTitleOf, type ListedRoom } from "./HuddleListRow";
import { HuddlePeople } from "./HuddlePeople";
import { useHuddles } from "./Huddles";
import { daysOfFilters, filtering, HuddlesFilters, noHuddleFilters, type HuddleFilters } from "./HuddlesFilters";
import { HuddlesNew, HuddleStartPicker, HuddleSuggestions, type HuddleSuggestion } from "./HuddlesTop";
import { TopicDialog } from "./TopicDialog";
import "./huddlesPage.css";

const DAY_WORDS: Word[] = ["huddlesToday", "huddlesYesterday", "huddlesThisWeek", "huddlesLastWeek", "huddlesOlder"];

/** Which of the days a huddle that began at `start` falls in, as the view sorts them: today,
 * yesterday, this week, last week, or before. */
function dayOf(start: number, now = new Date()) {
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const week = new Date(today.getFullYear(), today.getMonth(), today.getDate() - today.getDay());
  const at = start * 1000;
  if (at >= today.getTime()) return 0;
  if (at >= new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1).getTime()) return 1;
  if (at >= week.getTime()) return 2;
  if (at >= new Date(week.getFullYear(), week.getMonth(), week.getDate() - 7).getTime()) return 3;
  return 4;
}

const asked = (filters: HuddleFilters, after: string) => {
  const days = daysOfFilters(filters);
  const args: Record<string, string> = {};
  if (after) args.cursor = after;
  if (filters.missed) args.type = "missed";
  if (filters.channels.length) args.channels = filters.channels.join(",");
  if (filters.with.length) args.with = filters.with.join(",");
  if (filters.thread) args.has = "thread";
  if (days.after) args.after = String(days.after);
  if (days.until) args.until = String(days.until);
  return args;
};

export function HuddlesPage(props: {
  t: Words;
  language: string;
  me: string;
  names: Record<string, string>;
  placeOf: (id: string) => Conversation | null;
  sidebar: { channels: Channel[]; people: Person[]; talks: Person[]; groups: Group[] };
}) {
  const { t, names, me } = props;
  const { rooms } = useHuddles();
  const [past, setPast] = useState<ListedRoom[] | null>(null);
  const [more, setMore] = useState("");
  const [loadingMore, setLoadingMore] = useState(false);
  const [why, setWhy] = useState("");
  const [suggestions, setSuggestions] = useState<HuddleSuggestion[]>([]);
  const [filters, setFilters] = useState<HuddleFilters>(noHuddleFilters);
  const [starting, setStarting] = useState(false);
  const heroClosed = useMyPref("huddles_page_band_closed") === "true";
  const { said, copy } = useCopied();
  // The huddle whose people are named in a window.
  const [naming, setNaming] = useState<Room | null>(null);
  // The past huddle whose topic is edited in a window.
  const [topicOf, setTopicOf] = useState<ListedRoom | null>(null);
  const shown = useRef(filters);
  const pastNow = useRef(past);
  pastNow.current = past;
  const load = async (after = "", wanted = shown.current) => {
    if (after) setLoadingMore(true);
    const answer = await callMethod("huddles.list", asked(wanted, after));
    setLoadingMore(false);
    // An answer to filters changed since is not the view's.
    if (wanted !== shown.current) return;
    if (!answer.ok) return setWhy(answer.error);
    setWhy("");
    const page = list<ListedRoom>(answer, "past") ?? [];
    if (!after) setSuggestions(list<HuddleSuggestion>(answer, "suggestions") ?? []);
    // Read anew at its start, what was read past the first page stays.
    const kept = !after && (pastNow.current?.length ?? 0) > page.length;
    setPast((now) => (after ? [...(now ?? []), ...page] : kept && now ? joined(now, page, (room) => room.id) : page));
    if (!kept) setMore((answer.response_metadata as { next_cursor?: string }).next_cursor ?? "");
  };
  useEffect(() => void load(), []);
  useLive((event) => {
    if (event.type === "huddle_changed" && (event.room as Room).has_ended) void load();
  });
  const filtered = (next: HuddleFilters) => {
    shown.current = next;
    setFilters(next);
    setPast(null);
    setMore("");
    void load("", next);
  };
  const active = Object.values(rooms);
  const namingPlace = naming && props.placeOf(naming.channels[0]!);
  const listed = (past ?? []).flatMap((room) => {
    const place = props.placeOf(room.channels[0]!);
    return place ? [{ room, place, day: dayOf(room.date_start) }] : [];
  });
  const onCopy = (link: string) => void copy("link", link);
  // A topic shows on its card at once; refused, the one before is back.
  const named = (id: string, name: string) => setPast((now) => now && now.map((one) => (one.id === id ? { ...one, name } : one)));
  const saveTopic = (room: ListedRoom, topic: string) => {
    setTopicOf(null);
    named(room.id, topic);
    void act("huddles.setTopic", { room: room.id, topic }, () => named(room.id, room.name));
  };
  const filtersOn = filters.missed || filtering(filters);
  const row = (room: ListedRoom, place: Conversation, joinedTo: { above: boolean; below: boolean }) => (
    <HuddleListRow key={room.id} t={t} language={props.language} room={room} place={place} names={names} joined={joinedTo}
      onPeople={() => setNaming(room)} onCopy={onCopy} onTopic={() => setTopicOf(room)} />
  );
  return (
    <div className="m-threads m-huddles">
      <div className="m-header">
        <h1>{t("huddles")}</h1>
        <div className="m-header-end">
          <HuddlesNew t={t} onStart={() => setStarting(true)} />
        </div>
      </div>
      <div className="m-huddles-list" role="list" aria-label={t("huddles")}>
        {!heroClosed && (
          <div role="listitem" className="m-huddles-hero">
            <div>
              <h2>{t("huddlesHeroTitle")}</h2>
              <p>{t("huddlesHeroText")}</p>
              <button type="button" className="m-huddles-go" onClick={() => setStarting(true)}>
                <I.Headphones size={15} />
                <span>{t("huddleStart")}</span>
              </button>
            </div>
            <button type="button" aria-label={t("close")} title={t("close")} onClick={() => setMyPref("huddles_page_band_closed", "true")}>
              <I.Close size={20} />
            </button>
          </div>
        )}
        {active.length > 0 ? (
          <>
            <div role="listitem" className="m-huddles-inset m-huddles-day m-huddles-day-gap">{t("huddlesLive")}</div>
            {active.flatMap((room, at) => {
              const place = props.placeOf(room.channels[0]!);
              return place ? [row(room, place, { above: at > 0, below: at < active.length - 1 })] : [];
            })}
          </>
        ) : (
          <HuddleSuggestions t={t} me={me} names={names} suggestions={suggestions} placeOf={props.placeOf} />
        )}
        {(listed.length > 0 || filtersOn) && (
          <div role="listitem" className={active.length > 0 || suggestions.length === 0 ? "m-huddles-day-gap" : ""}>
            <HuddlesFilters t={t} language={props.language} filters={filters} sidebar={props.sidebar} me={me} onChange={filtered} />
          </div>
        )}
        {listed.flatMap(({ room, place, day }, at) => {
          const before = listed[at - 1];
          const shownRow = row(room, place, { above: before?.day === day, below: listed[at + 1]?.day === day });
          if (before?.day === day) return [shownRow];
          return [<div key={`day-${day}`} role="listitem" className={`m-huddles-inset m-huddles-day${at > 0 ? " m-huddles-day-gap" : ""}`}>{t(DAY_WORDS[day]!)}</div>, shownRow];
        })}
        {past?.length === 0 && filtersOn && (
          <div role="listitem" className="m-huddles-none">
            <h2>{t("huddlesNoResults")}</h2>
            <p>{t("huddlesNoResultsHelp")}</p>
            <button type="button" className="m-outline" onClick={() => filtered(noHuddleFilters)}>{t("huddlesResetFilters")}</button>
          </div>
        )}
        {past?.length === 0 && !filtersOn && active.length === 0 && suggestions.length === 0 && (
          <div role="listitem" className="m-threads-none">
            <I.Headphones size={40} />
            <h2>{t("huddlesNone")}</h2>
            <p>{t("huddlesNoneHelp")}</p>
          </div>
        )}
        {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
        {more && (
          <button type="button" className="m-outline m-threads-more" disabled={loadingMore} onClick={() => void load(more)}>
            {t(loadingMore ? "huddlesLoadingOlder" : "huddlesMore")}
          </button>
        )}
      </div>
      {said && <p className="m-huddle-note" role="status">{t("linkCopied")}</p>}
      {starting && <HuddleStartPicker t={t} sidebar={props.sidebar} me={me} onClose={() => setStarting(false)} />}
      {topicOf && <TopicDialog t={t} topic={topicOf.name} onClose={() => setTopicOf(null)} onSave={(topic) => saveTopic(topicOf, topic)} />}
      {naming && namingPlace && (
        <HuddlePeople t={t} room={naming} title={huddleTitleOf(naming, namingPlace)} place={namingPlace.kind === "channel" ? namingPlace.name : conversationName(namingPlace)}
          direct={namingPlace.kind !== "channel"} me={me} names={names} onClose={() => setNaming(null)} />
      )}
    </div>
  );
}

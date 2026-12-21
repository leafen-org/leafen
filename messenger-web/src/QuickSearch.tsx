// ⌘K, as Slack's search box over the top bar: with nothing typed, what waits
// (to-dos past due, unread conversations, drafts) and the places opened
// lately; as one types, the people, channels and group direct messages whose
// names hold it — the matched letters bold, the first chosen, its name's rest
// shown in the box ("tes|ter B — Open"), Enter opening it; under them
// "다음에 대한 결과 표시: …" (chosen first when no name holds it), which
// opens the search's results, and the newest few messages that match
// (below). A modifier typed (from:, in:, has: …) offers what it may name
// (search/Offers) and stands in the box as one piece; the filters turned on
// under the box do the same, and the clock lists what was searched lately.
import { useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from "react";

import type { Channel, Group, Person } from "./Frame";
import * as I from "./icons";
import { Avatar } from "./ui";
import type { Words } from "./words";
import { keep, keptJSON, useKept } from "./kept";
import { offersOf } from "./search/named";
import { Offers } from "./search/Offers";
import { MODIFIERS, pieces, type Modifier } from "./search/query";
import { QuickFilters } from "./search/QuickFilters";
import { Line, Token } from "./search/Token";
import { calledBy, otherName } from "./peopleNames";

/** A place the box leads to. */
export type QuickPlace =
  | { kind: "channel"; channel: Channel }
  | { kind: "person"; person: Person }
  | { kind: "group"; group: Group }
  | { kind: "todos"; count: number }
  | { kind: "search"; text: string }
  | { kind: "page"; page: PageName };

/** A place opened lately, as kept between visits. */
type PageName = "compose" | "outbox" | "directory" | "threads" | "huddles" | "unreads" | "saved";
export type Recent = { kind: "conversation"; id: string } | { kind: "page"; page: PageName };

const RECENT = "recent";

/** The places opened lately, newest first (at most eight). */
export function readRecent(): Recent[] {
  return keptJSON<Recent[]>(RECENT, []).slice(0, 8);
}

/** Notes a place as opened now. */
export function keepRecent(place: Recent) {
  const same = (one: Recent) => one.kind === place.kind && (one.kind === "page" ? one.page === (place as { page?: string }).page : one.id === (place as { id?: string }).id);
  keep(RECENT, JSON.stringify([place, ...readRecent().filter((one) => !same(one))].slice(0, 8)));
}

const SEARCHED = "searched";

/** What was searched lately, newest first (at most ten). */
export const readSearched = (): string[] => keptJSON<string[]>(SEARCHED, []).slice(0, 10);

/** Notes a search as made now. */
export function keepSearched(line: string) {
  keep(SEARCHED, JSON.stringify([line, ...readSearched().filter((one) => one !== line)].slice(0, 10)));
}

// A modifier being typed at the end of the box, and what is typed after it.
const BEGUN = new RegExp(`(^|\\s)(${MODIFIERS.join("|")}):(\\S*)$`, "i");

// Where the typed words stand in a name: its start, a word's start in it, or
// inside it — the earlier, the higher it ranks; -1 when it isn't there.
function rank(name: string, typed: string): number {
  const at = name.toLowerCase().indexOf(typed);
  if (at < 0) return -1;
  if (at === 0) return 0;
  return /[\s\-_,]/.test(name[at - 1]) ? 1 : 2;
}

// A name with the typed letters bold where they stand in it.
function marked(name: string, typed: string): ReactNode {
  const at = typed ? name.toLowerCase().indexOf(typed) : -1;
  if (at < 0) return name;
  return (
    <>
      {name.slice(0, at)}
      <strong>{name.slice(at, at + typed.length)}</strong>
      {name.slice(at + typed.length)}
    </>
  );
}

export function QuickSearch(props: {
  t: Words;
  language: string;
  names: Record<string, string>;
  writers: Person[];
  placeName: (conversation: string) => string;
  channels: Channel[];
  people: Person[];
  // The workspace's installed apps, by their bots: found by name as Slack's
  // box finds them ("Name · 앱"), opening their conversation.
  apps?: Person[];
  groups: Group[];
  // The conversation open now, to search in alone.
  here?: { value: string; label: string };
  // To-dos past their time, for the "what waits" list, and the place open now
  // (left out of the places opened lately).
  overdue: number;
  currentID?: string;
  // Under the list as one types: the newest few messages that match.
  below?: (typed: string) => ReactNode;
  // What the box begins with, for a search in one conversation.
  start?: string;
  onOpen: (place: QuickPlace) => void;
  onClose: () => void;
}) {
  const { t } = props;
  // The modifiers the box holds as pieces, before the words being typed.
  const [held, setHeld] = useState(() => pieces(props.start ?? "").filter((one) => one.modifier));
  const [typed, setTyped] = useState(() => pieces(props.start ?? "").filter((one) => !one.modifier).map((one) => one.raw).join(" "));
  const [chosen, setChosen] = useState(0);
  const filters = useKept("search-filters") === "yes";
  const [past, setPast] = useState(false);
  const box = useRef<HTMLInputElement>(null);
  // Where the focus was as it opened: Esc gives it back there, or, from nowhere, to the conversation's head (its first
  // button, "채널 이동"), as Slack's does — never to the page.
  const [cameFrom] = useState(() => (document.activeElement instanceof HTMLElement && document.activeElement !== document.body ? document.activeElement : null));
  const goBack = () => {
    props.onClose();
    requestAnimationFrame(() => (cameFrom?.isConnected ? cameFrom : document.querySelector<HTMLElement>(".m-header button"))?.focus());
  };
  const before = useRef<HTMLSpanElement>(null);
  const [left, setLeft] = useState(0);
  // Over the top bar, wherever a band above it has put it.
  const [top] = useState(() => (document.querySelector(".m-top")?.getBoundingClientRect().top ?? 0) + 5);
  const named = { names: props.names, channel: (id: string) => props.channels.find((one) => one.id === id)?.name ?? props.placeName(id) };
  const begun = BEGUN.exec(typed);
  const beginning = begun ? (begun[2]!.toLowerCase() as Modifier) : undefined;
  const offers = beginning ? offersOf({ t, people: props.writers, channels: props.channels }, beginning, begun![3]!) : undefined;
  // The whole line: what it holds, then the words.
  const line = [...held.map((one) => one.raw), typed.trim()].filter(Boolean).join(" ");
  const write = (next: string) => {
    const all = pieces(next);
    setHeld(all.filter((one) => one.modifier));
    setTyped(all.filter((one) => !one.modifier).map((one) => one.raw).join(" "));
    setChosen(0);
    box.current?.focus();
  };
  const take = (value: string) => {
    const rest = typed.slice(0, begun!.index).trim();
    setHeld([...held, ...pieces(`${beginning}:${value}`)]);
    setTyped(rest ? `${rest} ` : "");
    setChosen(0);
  };
  // The offers begin under the modifier they are for.
  useLayoutEffect(() => {
    if (beginning && box.current && before.current) setLeft(box.current.getBoundingClientRect().left - box.current.closest(".m-quick")!.getBoundingClientRect().left + before.current.offsetWidth);
  }, [beginning, held.length]);
  const wanted = held.length ? "" : typed.trim().toLowerCase();
  const nameOf = (place: QuickPlace): string =>
    place.kind === "channel" ? place.channel.name : place.kind === "person" ? place.person.name : place.kind === "group" ? place.group.name || place.group.people.map((one) => one.name).join(", ") : "";

  // Nothing typed: what waits, then the places opened lately.
  const waiting = useMemo(() => {
    const rows: QuickPlace[] = [];
    if (props.overdue > 0) rows.push({ kind: "todos", count: props.overdue });
    for (const channel of props.channels) if ((channel.unread ?? 0) > 0 || channel.draft) rows.push({ kind: "channel", channel });
    for (const person of props.people) if ((person.unread ?? 0) > 0 || person.draft) rows.push({ kind: "person", person });
    for (const group of props.groups) if ((group.unread ?? 0) > 0 || group.draft) rows.push({ kind: "group", group });
    return rows;
  }, [props.channels, props.people, props.groups, props.overdue]);
  const recent = useMemo(() => {
    const rows: QuickPlace[] = [];
    for (const one of readRecent().filter((it) => it.kind === "page" || it.id !== props.currentID)) {
      if (one.kind === "page") rows.push({ kind: "page", page: one.page });
      else {
        const channel = props.channels.find((it) => it.id === one.id);
        const group = props.groups.find((it) => it.id === one.id);
        const person = props.people.find((it) => it.id === one.id);
        if (channel) rows.push({ kind: "channel", channel });
        else if (group) rows.push({ kind: "group", group });
        else if (person) rows.push({ kind: "person", person });
      }
    }
    return rows.slice(0, 3);
  }, [props.channels, props.people, props.groups]);
  // A person found by the name of theirs that isn't shown comes after those found by what is.
  const ranked = (place: QuickPlace) => {
    const shown = rank(nameOf(place), wanted);
    return shown < 0 && place.kind === "person" && calledBy(place.person, wanted) ? 3 : shown;
  };
  // Something typed: every place whose name holds it, the closest first.
  const found = useMemo(() => {
    if (!wanted) return [];
    const all: QuickPlace[] = [
      ...props.people.map((person) => ({ kind: "person" as const, person })),
      ...(props.apps ?? []).filter((app) => !props.people.some((person) => person.id === app.id)).map((person) => ({ kind: "person" as const, person })),
      ...props.channels.map((channel) => ({ kind: "channel" as const, channel })),
      ...props.groups.map((group) => ({ kind: "group" as const, group })),
    ];
    return all
      .map((place, order) => ({ place, order, rank: ranked(place) }))
      .filter((one) => one.rank >= 0)
      .sort((a, b) => a.rank - b.rank || a.order - b.order)
      .slice(0, 10)
      .map((one) => one.place);
  }, [wanted, props.channels, props.people, props.apps, props.groups]);
  const searches: QuickPlace[] = line ? [{ kind: "search", text: line }] : [];
  const searched: QuickPlace[] = past && !line ? readSearched().map((text) => ({ kind: "search", text })) : [];
  const rows: QuickPlace[] = line ? [...found, ...searches] : past ? searched : [...waiting, ...recent];
  const first = found[0];
  const rest = first && rank(nameOf(first), wanted) === 0 ? nameOf(first).slice(typed.length) : "";

  const onKey = (event: KeyboardEvent) => {
    if (event.nativeEvent.isComposing) return;
    if (beginning && offers?.length && (event.key === "ArrowDown" || event.key === "ArrowUp" || event.key === "Enter" || event.key === "Tab")) {
      event.preventDefault();
      if (event.key === "Enter" || event.key === "Tab") take(offers[Math.min(chosen, offers.length - 1)]!.value);
      else setChosen((now) => (now + (event.key === "ArrowDown" ? 1 : offers.length - 1)) % offers.length);
      return;
    }
    // Back over a piece takes it whole.
    if (event.key === "Backspace" && held.length > 0 && event.target === box.current && box.current?.selectionStart === 0 && box.current.selectionEnd === 0) {
      event.preventDefault();
      setHeld(held.slice(0, -1));
      setChosen(0);
      return;
    }
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      goBack();
    } else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      if (rows.length) setChosen((now) => (now + (event.key === "ArrowDown" ? 1 : rows.length - 1)) % rows.length);
    } else if (event.key === "Enter" && rows[chosen]) {
      event.preventDefault();
      props.onOpen(rows[chosen]);
    }
  };

  const icon = (place: QuickPlace) => {
    if (place.kind === "channel") return place.channel.isPrivate ? <I.Lock size={16} /> : <I.Hash size={16} />;
    if (place.kind === "person") return <Avatar name={place.person.name} size={20} id={place.person.id} />;
    if (place.kind === "group") return <span className="m-quick-count">{place.group.people.length}</span>;
    if (place.kind === "todos") return <I.CheckCircle size={16} />;
    if (place.kind === "search") return past && !line ? <I.Clock size={16} /> : <I.Search size={16} />;
    return { outbox: <I.Send size={16} />, directory: <I.Directory size={16} />, threads: <I.Thread size={16} />, huddles: <I.Headphones size={16} />,
      unreads: <I.Unreads size={16} />, saved: <I.Bookmark size={16} />, compose: <I.Compose size={16} /> }[place.page];
  };
  const label = (place: QuickPlace) => {
    if (place.kind === "todos") return t("todos");
    if (place.kind === "search" && !line) return <Line line={place.text} named={named} />;
    if (place.kind === "search") {
      // The words around what is searched, in the order the language says them.
      const [lead, end] = t("showResultsFor", { query: "\u0000" }).split("\u0000");
      return <span className="m-search-for">{lead}<Line line={line} named={named} />{end}</span>;
    }
    // Each page by its own name (threads and huddles once read as a new message's).
    if (place.kind === "page") return t(({ outbox: "recentOutbox", directory: "directories", threads: "threads", huddles: "huddles", unreads: "unreads", saved: "saved", compose: "newMessage" } as const)[place.page]);
    if (place.kind === "person" && place.person.me) return <>{marked(place.person.name, wanted)} ({t("meWord")})</>;
    if (place.kind === "person" && place.person.bot) return <>{marked(place.person.name, wanted)} <span className="m-suggest-dim">· {t("appWord")}</span></>;
    if (place.kind === "person" && wanted && otherName(place.person)) return <>{marked(place.person.name, wanted)} <span className="m-suggest-dim">{marked(otherName(place.person), wanted)}</span></>;
    return marked(nameOf(place), wanted);
  };
  const row = (place: QuickPlace, index: number) => {
    const draft = (place.kind === "channel" && place.channel.draft) || (place.kind === "person" && place.person.draft) || (place.kind === "group" && place.group.draft);
    const unread = place.kind === "channel" ? place.channel.unread : place.kind === "person" ? place.person.unread : place.kind === "group" ? place.group.unread : 0;
    return (
      <div
        key={`${place.kind}-${index}`}
        role="option"
        aria-selected={index === chosen}
        className="m-quick-row"
        onMouseEnter={() => setChosen(index)}
        onMouseDown={(event) => event.preventDefault()}
        onClick={() => props.onOpen(place)}
      >
        <span className="m-quick-icon">{!wanted && draft ? <I.Compose size={16} /> : icon(place)}</span>
        <span className="m-quick-name">{label(place)}</span>
        {place.kind === "todos" && <span className="m-quick-badge">{place.count}</span>}
        {!wanted && (unread ?? 0) > 0 && <span className="m-quick-badge">{unread}</span>}
        {index === chosen && <kbd className="m-quick-enter">Enter</kbd>}
      </div>
    );
  };

  // A press on either leaves the writing where it is.
  const tool = (words: string, on: boolean, mark: ReactNode, press: () => void) => (
    <button type="button" className="m-icon-button m-quick-tool" aria-label={words} title={words} aria-pressed={on} onMouseDown={(event) => event.preventDefault()} onClick={press}>
      {mark}
    </button>
  );
  return (
    <div className="m-quick-back" role="presentation" onMouseDown={props.onClose}>
      <div className="m-quick" style={{ top }} role="dialog" aria-label={t("quickSearch")} onMouseDown={(event) => event.stopPropagation()} onKeyDown={onKey}>
        <div className="m-quick-field">
          <I.Search size={20} />
          {held.map((piece, at) => <Token key={at} piece={piece} named={named} />)}
          <span className="m-quick-input">
            <span ref={before} className="m-quick-before" aria-hidden="true">{begun ? typed.slice(0, begun.index + begun[1]!.length) : ""}</span>
            <input
              ref={box}
              autoFocus
              value={typed}
              placeholder={t("quickSearchPlaceholder")}
              role="combobox"
              aria-expanded="true"
              aria-controls={beginning ? "m-search-offers" : "m-quick-list"}
              aria-activedescendant={beginning && offers?.length ? `m-offer-${chosen}` : undefined}
              onChange={(event) => {
                setTyped(event.target.value);
                setChosen(0);
              }}
            />
            {rest && (
              <span className="m-quick-rest" aria-hidden="true">
                <span className="m-quick-typed">{typed}</span>
                {rest} — {t("openWord")}
              </span>
            )}
          </span>
          {(typed || held.length > 0) && (
            <button type="button" className="m-quick-clear" onClick={() => write("")}>
              {t("clearWord")}
            </button>
          )}
          {tool(t(filters ? "searchHideFilters" : "searchShowFilters"), filters, <I.Filter size={16} />, () => keep("search-filters", filters ? null : "yes"))}
          {!line && tool(t(past ? "searchHidePast" : "searchShowPast"), past, <I.Clock size={16} />, () => (setPast(!past), setChosen(0)))}
        </div>
        {beginning && <Offers t={t} language={props.language} left={left} offers={offers} chosen={chosen} onHover={setChosen} onTake={(value) => (take(value), box.current?.focus())} />}
        {filters && !beginning && (
          <QuickFilters t={t} line={line} here={props.here} onLine={write} onBegin={(modifier) => (setTyped(`${typed.trim()}${typed.trim() ? " " : ""}${modifier}:`), setChosen(0), box.current?.focus())} />
        )}
        {!beginning && <>
        <div className="m-quick-list" id="m-quick-list" role="listbox">
          {past && !line && (searched.length ? <div className="m-quick-head">{t("searchPast")}</div> : <p className="m-quick-none">{t("searchPastNone")}</p>)}
          {past && !line && searched.map((place, index) => row(place, index))}
          {!line && !past && waiting.length > 0 && <div className="m-quick-head">{t("unreadsAndDrafts")}</div>}
          {!line && !past && waiting.map((place, index) => row(place, index))}
          {!line && !past && recent.length > 0 && (
            <>
              {waiting.length > 0 && <div className="m-quick-line" role="separator" />}
              <div className="m-quick-head">{t("recentPlaces")}</div>
            </>
          )}
          {!line && !past && recent.map((place, index) => row(place, waiting.length + index))}
          {wanted && found.map((place, index) => row(place, index))}
          {searches.map((place, index) => row(place, found.length + index))}
          {line && props.below?.(line)}
        </div>
        <div className="m-quick-foot">
          <kbd>↑</kbd>
          <kbd>↓</kbd>
          {t("selectWord")}
        </div>
        </>}
      </div>
    </div>
  );
}

// ⌘K, the search box over the top bar: with nothing typed, what waits (to-dos
// past due, unread conversations, drafts) and the places opened lately; as one
// types, the people, channels and group direct messages whose names hold it —
// the matched letters bold, the first chosen, its name's rest shown in the box
// ("tes|ter B — Open"), Enter opening it, archived channels after the rest,
// said to be, and the workflows one may start, which Enter starts; under them "다음에 대한 결과 표시: …" (chosen first when no name
// holds it), which opens the search's results, and the newest few messages that
// match (below). A modifier typed (from:, in:, has: …) offers what it may name
// (search/Offers) and stands in the box as one piece where it was typed, the
// words before it staying before it; the filters turned on under the box do the
// same, and the clock lists what was searched lately.
import { fromStart, readsFromRight, sidesOf, wayOf } from "@leafen/shared-web/readingSides";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useEffect, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from "react";

import type { Channel, Group, Person } from "./Frame";
import * as I from "./icons";
import { Avatar } from "./ui";
import type { Words } from "./words";
import { keep, keptJSON, useKept } from "./kept";
import { offersOf } from "./search/named";
import { Offers } from "./search/Offers";
import { MODIFIERS, pieces, type Modifier, type Piece } from "./search/query";
import { QuickFilters } from "./search/QuickFilters";
import { Line, sayingOf, Token } from "./search/Token";
import { calledBy, otherName } from "./peopleNames";
import { listed, noted } from "./namesSaid";
import { marked, rank, sought } from "./nameMatch";
import { useSearchedSections } from "./sectionNames";
import type { Slash } from "./slash";
import { WorkflowMark } from "./workflow/WorkflowMark";

/** A place the box leads to. */
export type QuickPlace =
  | { kind: "channel"; channel: Channel }
  | { kind: "person"; person: Person }
  | { kind: "group"; group: Group }
  // A workflow one may start, which starts it where one is.
  | { kind: "workflow"; workflow: Slash }
  | { kind: "todos"; count: number }
  | { kind: "search"; text: string }
  // The words searched in the conversation open now alone, beside it.
  | { kind: "here"; text: string }
  | { kind: "page"; page: PageName };

/** A place opened lately, as kept between visits. */
type PageName = "compose" | "outbox" | "directory" | "threads" | "huddles" | "unreads" | "saved" | "sessions";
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
/** What was typed in the box last and left there, neither searched nor gone on
 * from: the top bar says it, and opened from there the box begins with it. */
export const useTyped = (): string => useKept("search-typed") ?? "";
export const keepTyped = (line: string) => keep("search-typed", line || null);

export function keepSearched(line: string) {
  keep(SEARCHED, JSON.stringify([line, ...readSearched().filter((one) => one !== line)].slice(0, 10)));
}

// A line as the box holds it: its pieces to the last modifier, and the
// words after it, being typed.
function split(line: string): { held: Piece[]; typed: string } {
  const all = pieces(line);
  let last = all.length - 1;
  while (last >= 0 && !all[last]!.modifier) last--;
  return { held: all.slice(0, last + 1), typed: all.slice(last + 1).map((one) => one.raw).join(" ") };
}

// A modifier being typed at the end of the box, and what is typed after it.
const BEGUN = new RegExp(`(^|\\s)(${MODIFIERS.join("|")}):(\\S*)$`, "i");

// How many places it names.
const PLACES = 5;

export function QuickSearch(props: {
  t: Words;
  language: string;
  names: Record<string, string>;
  writers: Person[];
  placeName: (conversation: string) => string;
  channels: Channel[];
  // The archived channels the reader knows, found after the rest.
  archived?: Channel[];
  people: Person[];
  // The workspace's installed apps, by their bots: found by name ("Name · 앱"),
  // opening their conversation.
  apps?: Person[];
  groups: Group[];
  // The workflows one may start, found by name as places are.
  workflows: Slash[];
  // The conversation open now, to search in alone, and what else a modifier for it says (its name, whom it is with).
  here?: { value: string; label: string; said: string[] };
  // To-dos past their time, for the "what waits" list, and the place open now
  // (left out of the places opened lately).
  overdue: number;
  currentID?: string;
  // Under the list as one types: the newest few messages that match.
  below?: (typed: string) => ReactNode;
  // What the box begins with, for a search in one conversation.
  start?: string;
  // Opened to go somewhere (⌘K): the places come first, and Enter goes to the
  // first; from the top bar it is for searching, and Enter searches.
  jumps?: boolean;
  // Whether what is found in the conversation open now may show beside it.
  beside?: boolean;
  onOpen: (place: QuickPlace) => void;
  onClose: () => void;
}) {
  const { t } = props;
  // What the box holds as pieces — every modifier and the words before the
  // last, in the order they were typed —, before the words being typed.
  const [held, setHeld] = useState(() => split(props.start ?? "").held);
  const [typed, setTyped] = useState(() => split(props.start ?? "").typed);
  const [chosen, setChosen] = useState(0);
  const filters = useKept("search-filters") === "yes";
  const [past, setPast] = useState(false);
  const box = useRef<HTMLInputElement>(null);
  // Where the focus was as it opened: Esc gives it back there, or, from nowhere, to the conversation's head (its first
  // button, "채널 이동") — never to the page.
  const [cameFrom] = useState(() => (document.activeElement instanceof HTMLElement && document.activeElement !== document.body ? document.activeElement : null));
  // Left with something in it, the top bar keeps it.
  const leave = () => (keepTyped(line), props.onClose());
  const goBack = () => {
    leave();
    requestAnimationFrame(() => (cameFrom?.isConnected ? cameFrom : document.querySelector<HTMLElement>(".m-header button"))?.focus());
  };
  // What it begins with is chosen, its pieces too, as ⌘A chooses them: typing takes the place of all of it.
  const [allChosen, setAllChosen] = useState(typed !== "");
  useEffect(() => box.current?.select(), []);
  const before = useRef<HTMLSpanElement>(null);
  const [offersAt, setOffersAt] = useState(0);
  // Over the top bar, wherever a band above it has put it.
  const [top] = useState(() => (document.querySelector(".m-top")?.getBoundingClientRect().top ?? 0) + 5);
  const archived = props.archived ?? [];
  const sections = useSearchedSections();
  const named = sayingOf(t, props.names, (id) => [...props.channels, ...archived].find((one) => one.id === id)?.name ?? props.placeName(id));
  const begun = BEGUN.exec(typed);
  const beginning = begun ? (begun[2]!.toLowerCase() as Modifier) : undefined;
  const offers = beginning ? offersOf({ t, people: props.writers, channels: props.channels, groups: props.groups, archived, sections }, beginning, begun![3]!) : undefined;
  // The whole line: what it holds, then the words.
  const line = [...held.map((one) => one.raw), typed.trim()].filter(Boolean).join(" ");
  const write = (next: string) => {
    const all = split(next);
    setAllChosen(false);
    setHeld(all.held);
    setTyped(all.typed);
    setChosen(0);
    box.current?.focus();
  };
  // The words typed before the modifier stay before it.
  const take = (value: string) => {
    setHeld([...held, ...pieces(typed.slice(0, begun!.index)), ...pieces(`${beginning}:${value}`)]);
    setTyped("");
    setChosen(0);
  };
  // The offers begin under the modifier they are for.
  useLayoutEffect(() => {
    if (!beginning || !box.current || !before.current) return;
    const field = box.current.getBoundingClientRect(), past = before.current.offsetWidth;
    // Where the words typed have come to, the field reading as they do.
    const at = getComputedStyle(box.current).direction === "rtl" ? field.right - past : field.left + past;
    setOffersAt(fromStart(at) - sidesOf(box.current.closest(".m-quick")!.getBoundingClientRect()).start);
  }, [beginning, held.length]);
  const { wanted, sign } = sought(held.length ? "" : typed);
  const nameOf = (place: QuickPlace): string =>
    place.kind === "channel" ? place.channel.name : place.kind === "person" ? place.person.name : place.kind === "workflow" ? place.workflow.name
      : place.kind === "group" ? place.group.name || listed(place.group.people.map((one) => one.name)) : "";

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
    if (!wanted && !sign) return [];
    const every: QuickPlace[] = [
      ...props.people.map((person) => ({ kind: "person" as const, person })),
      ...(props.apps ?? []).filter((app) => !props.people.some((person) => person.id === app.id)).map((person) => ({ kind: "person" as const, person })),
      ...props.workflows.map((workflow) => ({ kind: "workflow" as const, workflow })),
      ...props.channels.map((channel) => ({ kind: "channel" as const, channel })),
      ...props.groups.map((group) => ({ kind: "group" as const, group })),
      ...archived.filter((channel) => !props.channels.some((one) => one.id === channel.id)).map((channel) => ({ kind: "channel" as const, channel: { ...channel, archived: true } })),
    ];
    const all = sign ? every.filter((place) => place.kind === (sign === "@" ? "person" : "channel")) : every;
    const away = (place: QuickPlace) => (place.kind === "channel" && place.channel.archived ? 1 : 0);
    return all
      .map((place, order) => ({ place, order, rank: ranked(place) }))
      .filter((one) => one.rank >= 0)
      .sort((a, b) => away(a.place) - away(b.place) || a.rank - b.rank || a.order - b.order)
      .slice(0, PLACES)
      .map((one) => one.place);
  }, [wanted, sign, props.channels, props.people, props.apps, props.groups, props.workflows, archived]);
  // The line in the conversation open now alone: its modifier for it is taken as said.
  const places = held.filter((one) => one.modifier === "in");
  const inHere = places.length > 0 && places.every((one) => props.here?.said.includes(one.value));
  const hereWords = props.beside && (inHere || (props.here && places.length === 0))
    ? [...held.filter((one) => one.modifier !== "in").map((one) => one.raw), typed.trim()].filter(Boolean).join(" ") : "";
  const all: QuickPlace[] = line ? [{ kind: "search", text: line }] : [];
  const only: QuickPlace[] = hereWords && (inHere || !props.jumps) ? [{ kind: "here", text: hereWords }] : [];
  const searches = inHere ? [...only, ...all] : [...all, ...only];
  const searched: QuickPlace[] = past && !line ? readSearched().map((text) => ({ kind: "search", text })) : [];
  const rows: QuickPlace[] = line ? (props.jumps ? [...found, ...searches] : [...searches, ...found]) : past ? searched : [...waiting, ...recent];
  const first = found[0];
  // After the words, what Enter does with them as the list first stands: the rest of a place's name, opened, or searching.
  const enters = !line || beginning ? "" : rows[0] !== first || first?.kind === "workflow" ? ` — ${t("search")}` : rank(nameOf(first!), wanted) === 0 ? `${nameOf(first!).slice(typed.length - sign.length)} — ${t("openWord")}` : "";

  const onKey = (event: KeyboardEvent) => {
    if (event.nativeEvent.isComposing) return;
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "a" && event.target === box.current) return setAllChosen(true);
    if (allChosen && (event.key === "Backspace" || event.key === "Delete")) return (event.preventDefault(), write(""));
    // Into the line again, by its arrows.
    if (event.key === "ArrowLeft" || event.key === "ArrowRight" || event.key === "Home" || event.key === "End") setAllChosen(false);
    if (beginning && offers?.length && (event.key === "ArrowDown" || event.key === "ArrowUp" || event.key === "Enter" || event.key === "Tab")) {
      event.preventDefault();
      if (event.key === "Enter" || event.key === "Tab") take(offers[Math.min(chosen, offers.length - 1)]!.value);
      else setChosen((now) => (now + (event.key === "ArrowDown" ? 1 : offers.length - 1)) % offers.length);
      return;
    }
    // Back over a piece takes it whole; over a word, into the words being typed.
    if (event.key === "Backspace" && held.length > 0 && event.target === box.current && box.current?.selectionStart === 0 && box.current.selectionEnd === 0) {
      event.preventDefault();
      const word = held.at(-1)!;
      setHeld(held.slice(0, -1));
      if (!word.modifier) {
        setTyped(`${word.raw}${typed ? ` ${typed}` : ""}`);
        requestAnimationFrame(() => box.current?.setSelectionRange(word.raw.length, word.raw.length));
      }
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
    if (place.kind === "channel") return place.channel.archived ? <I.Archive size={16} /> : place.channel.isPrivate ? <I.Lock size={16} /> : <I.Hash size={16} />;
    if (place.kind === "person") return <Avatar name={place.person.name} size={20} id={place.person.id} />;
    if (place.kind === "group") return <span className="m-quick-count">{place.group.people.length}</span>;
    if (place.kind === "workflow") return <WorkflowMark workflow={{ image: place.workflow.image ?? "" }} size={24} />;
    if (place.kind === "todos") return <I.CheckCircle size={16} />;
    if (place.kind === "search") return past && !line ? <I.Clock size={16} /> : <I.Search size={16} />;
    if (place.kind === "here") return <I.ListSearch size={16} />;
    return { outbox: <I.Send size={16} />, directory: <I.Directory size={16} />, threads: <I.Thread size={16} />, huddles: <I.Headphones size={16} />,
      unreads: <I.Unreads size={16} />, saved: <I.Bookmark size={16} />, sessions: <I.Apps size={16} />, compose: <I.Compose size={16} /> }[place.page];
  };
  const label = (place: QuickPlace) => {
    if (place.kind === "todos") return t("todos");
    if (place.kind === "search" && !line) return <Line line={place.text} named={named} />;
    if (place.kind === "search" || place.kind === "here") {
      // The words around what is searched, in the order the language says them.
      return <span className="m-search-for">{sentencePlaces({ query: <Line line={place.text} named={named} /> }, (at) => t(place.kind === "here" ? "showResultsHere" : "showResultsFor", at))}</span>;
    }
    // Each page by its own name (threads and huddles once read as a new message's).
    if (place.kind === "page") return t(({ outbox: "recentOutbox", directory: "directories", threads: "threads", huddles: "huddles", unreads: "unreads", saved: "saved", compose: "newMessage", sessions: "agentSessions" } as const)[place.page]);
    if (place.kind === "person" && place.person.me) return <>{marked(place.person.name, wanted)}{noted("", t("meWord"))}</>;
    if (place.kind === "person" && place.person.bot) return <>{marked(place.person.name, wanted)} <span className="m-suggest-dim">· {t("appWord")}</span></>;
    if (place.kind === "workflow") return <>{marked(place.workflow.name, wanted)} <span className="m-suggest-dim">· {t("workflowWord")}</span></>;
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
        aria-label={place.kind === "channel" && place.channel.archived ? t("searchArchivedLabel", { name: place.channel.name }) : undefined}
        className="m-quick-row"
        onMouseMove={() => setChosen(index)}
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
    <div className="m-quick-back" role="presentation" onMouseDown={leave}>
      <div className="m-quick" style={{ top }} role="dialog" aria-label={t("quickSearch")} onMouseDown={(event) => event.stopPropagation()} onKeyDown={onKey}>
        <div className="m-quick-field" data-chosen={allChosen && held.length > 0 ? "" : undefined} onMouseDown={() => setAllChosen(false)}>
          <I.Search size={20} />
          {held.map((piece, at) => <Token key={at} piece={piece} named={named} plain />)}
          <span className="m-quick-input" dir={typed && readsFromRight() ? wayOf(typed) : undefined}>
            <span ref={before} className="m-quick-before" aria-hidden="true">{begun ? typed.slice(0, begun.index + begun[1]!.length) : ""}</span>
            <input
              ref={box}
              autoFocus
              value={typed}
              placeholder={held.length > 0 ? undefined : t("quickSearchPlaceholder")}
              role="combobox"
              aria-expanded="true"
              aria-controls={beginning ? "m-search-offers" : "m-quick-list"}
              aria-activedescendant={beginning && offers?.length ? `m-offer-${chosen}` : undefined}
              onChange={(event) => {
                if (allChosen) (setHeld([]), setAllChosen(false));
                setTyped(event.target.value);
                setChosen(0);
              }}
            />
            {enters && (
              <span className="m-quick-rest" aria-hidden="true">
                <span className="m-quick-typed">{typed}</span>
                {enters}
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
        {beginning && <Offers t={t} language={props.language} start={offersAt} offers={offers} chosen={chosen} onHover={setChosen} onTake={(value) => (take(value), box.current?.focus())} />}
        {filters && !beginning && (
          <QuickFilters t={t} line={line} here={props.here} onLine={write} onBegin={(modifier) => (setTyped(`${typed.trim()}${typed.trim() ? " " : ""}${modifier}:`), setChosen(0), box.current?.focus())} />
        )}
        {!beginning && <>
        <div className="m-quick-list" id="m-quick-list" role="listbox" aria-label={t("searchSuggestions")}>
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
          {props.jumps && found.map((place, index) => row(place, index))}
          {searches.map((place, index) => row(place, (props.jumps ? found.length : 0) + index))}
          {!props.jumps && found.length > 0 && <div className="m-quick-line" role="separator" />}
          {!props.jumps && found.map((place, index) => row(place, searches.length + index))}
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

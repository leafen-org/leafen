// Search, as Slack's: the top bar's box (QuickSearch) shows, as one types,
// "다음에 대한 결과 표시: …" and the newest few messages that match
// (RecentMatches); choosing it opens the results in the sidebar's place and
// the conversation's, the top box saying "검색: …" ✕: "다음에 대한 결과: …", what
// to search (메시지 · DM · 파일 · 사람 · 채널 · 캔버스, with how many of each —
// search/Kinds), that kind's filters, its order, how many, and what was found
// (search/SearchCard, FileResults, PeopleResults, ChannelResults). What one
// leads to opens beside the results, which stay; they have an address of
// their own, and are there again after a reload. What is searched is one line
// of words and modifiers (search/query), the server's to read
// (search.messages).
import { useEffect, useMemo, useState } from "react";

import { callMethod } from "./api";
import { useListedChannels } from "./ChannelRows";
import type { Channel, Person } from "./Frame";
import { lineText, useNamesInLines } from "./mrkdwn";
import { clockShape, setMyPref, useMyPref } from "./myPrefs";
import { keepSearched } from "./QuickSearch";
import { ReadEnd } from "./ReadEnd";
import { useSoon } from "./readFiles";
import { holdsChannel, useChannelResults } from "./search/ChannelResults";
import { FileResults, type FileMatch } from "./search/FileResults";
import { Filters } from "./search/Filters";
import { KindsChip, KindsColumn, lineFor, tabWords, useKindsBeside, type Tab } from "./search/Kinds";
import { foundPeople, usePeopleResults } from "./search/PeopleResults";
import { pieces, shownLine, wordsOf } from "./search/query";
import { lit, SearchCard, type Match, type Shown } from "./search/SearchCard";
import { Counted, NoResults, Sorting } from "./search/Sorting";
import type { ShownMessage } from "./Message";
import { shownOf } from "./raw";
import type { Place } from "./sidebar";
import type { Split } from "./useSplit";
import { Avatar } from "./ui";
import type { User } from "./usePeople";
import { useRead, type Page, type Read } from "./useRead";
import { useCovered } from "./hidePeople";

// How many pages of a search the server reads, as Slack's.
const MOST_PAGES = 100;

type Sort = "score" | "newest" | "oldest";
const ORDERS = [["score", "mostRelevant"], ["newest", "newestFirst"], ["oldest", "oldestFirst"]] as const;

/** The words searched, without modifiers, for lighting them up. */
function searchedWords(line: string): string[] {
  return pieces(line).filter((one) => !one.modifier && !one.raw.startsWith("-")).map((one) => one.raw.replace(/"/g, "").toLowerCase()).filter(Boolean);
}

/** A found message under the search box: its sender, where, when, its words
 * with the searched ones lit. */
function MatchCard({ t, language, names, placeName, match, words, onOpen }: Shown & { match: Match; words: string[]; onOpen: () => void }) {
  const where = match.channel.is_im || match.channel.is_mpim ? t("dmWith", { name: placeName(match.channel.id) }) : `# ${match.channel.name}`;
  const when = new Intl.DateTimeFormat(language, { month: "long", day: "numeric", ...clockShape() }).format(new Date(Number(match.ts) * 1000));
  useNamesInLines();
  // One of a person the reader hid is said to be there, and no more.
  const covered = useCovered()(match.user);
  return (
    <button type="button" className="m-search-card m-compact" onMouseDown={(event) => event.preventDefault()} onClick={onOpen}>
      <Avatar name={covered ? "" : names[match.user ?? ""] ?? "?"} size={20} id={covered ? undefined : match.user} />
      <span className="m-search-words">
        <span className="m-search-top">
          <strong>{covered ? t("hiddenPerson") : names[match.user ?? ""] ?? match.user}</strong>
          <span className="m-search-place">{match.thread_ts && match.thread_ts !== match.ts ? t("threadIn", { place: where }) : where}</span>
          <span className="m-viewer-gap" />
          <span className="m-search-when">{when}</span>
        </span>
        <span className="m-search-text">{covered ? t("hiddenPersonMessage") : lit(lineText(match.text ?? "", names), words)}</span>
      </span>
    </button>
  );
}

/** Under the top box as one types: the newest few messages that match. */
export function RecentMatches(o: Shown & { typed: string; onOpened: () => void }) {
  const typed = useSoon(o.typed.trim());
  const read = useRead<Match>(typed, async () => {
    // Three of them and no count: the server stops at the third.
    const answer = await callMethod("search.messages", { query: typed, count: "3", sort: "timestamp", total: "false" });
    return answer.ok ? { items: ((answer.messages as { matches?: Match[] }).matches ?? []).slice(0, 3), next: "" } : { why: answer.error };
  });
  const found = read.items;
  if (found.length === 0) return null;
  const open = (match: Match) => {
    o.onOpened();
    o.goTo(match.channel.id, match.ts, match.thread_ts && match.thread_ts !== match.ts ? match.thread_ts : undefined);
  };
  return (
    <>
      <div className="m-quick-line" role="separator" />
      <div className="m-quick-head">{o.t("recentMessages")}</div>
      {found.map((match) => (
        <MatchCard key={`${match.channel.id}-${match.ts}`} {...o} match={match} words={searchedWords(o.typed)} onOpen={() => open(match)} />
      ))}
    </>
  );
}

// The search open in this tab, kept over a reload as Slack's results are.
const keptAt = (me: string) => `leafen-messenger:${me}:search`;
type Kept = { line: string; tab: Tab };
function keptSearch(me: string): Kept | null {
  try {
    return JSON.parse(sessionStorage.getItem(keptAt(me)) ?? "null") as Kept | null;
  } catch {
    return null;
  }
}

export function useSearch(o: Shown & {
  me: string;
  writers: Person[];
  users: Record<string, User>;
  openPerson: (id: string) => void;
  channels: Channel[];
  org?: string;
  places?: Place[];
  // What one of the results leads to opens beside them, or at home, the search left.
  split: Split;
  openMessage: (channel: string, ts: string, thread?: string) => void;
  openChannel: (channel: { id: string; name: string; members: number; member: boolean }) => void;
  onForward: (message: ShownMessage, channel: string) => void;
  onChanged: () => void;
}) {
  const { t, language } = o;
  const [line, setLine] = useState<string | null>(null);
  const [tab, setTab] = useState<Tab>("messages");
  const [exact, setExact] = useState(false);
  const beside = useKindsBeside();
  // The result open beside them.
  const [chosen, setChosen] = useState("");
  const here = o.split.on ? chosen : "";
  const open = (key: string, home: boolean, run: () => void) => {
    if (home) return (close(), run());
    setChosen(key);
    o.split.beside(run);
  };
  const noBots = useMyPref("search_no_bots") === "true";
  const mine = useMyPref("search_mine") === "true";
  const said = line ?? "";
  // Searches start in the order the reader chose (환경설정 › 고급), or the one
  // they used last; one of modifiers alone has nothing to rank by, and starts
  // with the newest.
  const starts = useMyPref("search_sort"), last = useMyPref("search_sort_last");
  const first = starts === "last" ? last : starts;
  // What was picked since, until the search ends.
  const [picked, setPicked] = useState<Sort | null>(null);
  const sort: Sort = picked ?? (first === "newest" || first === "oldest" ? first : said && !wordsOf(said) ? "newest" : "score");
  const setSort = (next: Sort) => {
    setPicked(next);
    if (starts === "last") void setMyPref("search_sort_last", next);
  };
  const kept: Record<string, string> = { ...(exact ? { exact: "true" } : {}), ...(noBots ? { exclude_bots: "true" } : {}), ...(mine ? { only_my_channels: "true" } : {}) };
  const talks = tab === "messages" || tab === "dms";
  const filed = tab === "files" || tab === "canvases";
  // A page of either at a time (Slack's pages, by their number).
  const asking = (method: string, field: string) => async (cursor: string) => {
    const page = Number(cursor || 1);
    const args: Record<string, string> = { query: lineFor(tab, said), count: "20", page: String(page), ...kept };
    if (sort !== "score") Object.assign(args, { sort: "timestamp", sort_dir: sort === "oldest" ? "asc" : "desc" });
    const answer = await callMethod(method, args);
    if (!answer.ok) return { why: answer.error };
    const found = answer[field] as { total?: number; total_more?: boolean; matches?: unknown[] };
    const items = found.matches ?? [];
    return { items, next: items.length === 20 && page < MOST_PAGES ? String(page + 1) : "", total: found.total ?? 0, more: Boolean(found.total_more) };
  };
  const key = `${lineFor(tab, said)}|${sort}|${JSON.stringify(kept)}`;
  const matches = useRead<Match>(line !== null && talks ? key : "", asking("search.messages", "messages") as (cursor: string) => Promise<Page<Match>>);
  const files = useRead<FileMatch>(line !== null && filed ? key : "", asking("search.files", "files") as (cursor: string) => Promise<Page<FileMatch>>);
  const words = searchedWords(said);
  const wanted = wordsOf(said).replace(/"/g, "").toLowerCase();
  // What is read is what is shown: the channels for their tab, or for their
  // count while the kinds' counts show (their column, their menu open).
  const [counting, setCounting] = useState(false);
  const listed = useListedChannels(line !== null && (tab === "channels" || counting), o.onChanged);
  const peopleFound = useMemo(() => (line !== null && wanted ? foundPeople(o.users, wanted).length : 0), [line !== null, o.users, wanted]);
  const channelsFound = useMemo(() => (wanted ? listed.channels.filter((one) => holdsChannel(one, wanted)).length : 0), [listed.channels, wanted]);
  const channels = useChannelResults({ t, language, wanted, words, listed, org: o.org, places: o.places, open: here,
    onOpen: (channel, home) => open(channel.id, home, () => o.openChannel({ id: channel.id, name: channel.name ?? "", members: channel.num_members ?? 0, member: Boolean(channel.is_member) })) });
  const people = usePeopleResults({ t, language, me: o.me, users: o.users, openPerson: o.openPerson, wanted, words, on: tab === "people" });

  useEffect(() => {
    if (line === null) return;
    try {
      sessionStorage.setItem(keptAt(o.me), JSON.stringify({ line, tab }));
    } catch {
      // A browser that keeps nothing starts the search anew.
    }
  }, [line, tab]);
  const submit = (text: string, what: Tab = "messages") => {
    const trimmed = text.trim();
    if (!trimmed) return;
    setTab(what);
    setExact(false);
    setLine(trimmed);
    o.split.hide();
    keepSearched(trimmed);
  };
  // What its address opens: the search this tab had.
  const again = () => {
    const had = keptSearch(o.me);
    if (had?.line) (setTab(had.tab in tabWords ? had.tab : "messages"), setLine(had.line), o.split.hide());
    return Boolean(had?.line);
  };
  const close = () => (setLine(null), setPicked(null), setCounting(false));
  const readable = shownLine(said, o.names, (id) => o.channels.find((one) => one.id === id)?.name ?? o.placeName(id));
  const page = () => {
    const asked = {
      t, tab, line: said, args: kept, onPick: setTab, onCounting: () => setCounting(true),
      people: peopleFound,
      channels: listed.known || !wanted ? channelsFound : null,
    };
    const read = talks ? matches : files;
    return (
      <div className="m-search-page">
        <div className="m-search-results" data-kinds={beside ? "" : undefined}>
          <div className="m-search-head">
            <h1>{t("resultsFor")} <q>{wordsOf(said) || readable}</q></h1>
          </div>
          {beside && <KindsColumn {...asked} />}
          <div className="m-search-found-all">
            <div className="m-search-bar">
              {!beside && <KindsChip {...asked} />}
              {tab === "channels" ? channels.filters : tab === "people" ? people.filters
                : <Filters t={t} language={language} line={said} onLine={setLine} people={o.writers} channels={o.channels} messages={talks} exact={exact} onExact={setExact} />}
            </div>
            {tab === "channels" ? channels.list : tab === "people" ? people.list : (
              <>
                <Sorting t={t} orders={ORDERS} order={sort} onOrder={setSort} />
                {read.known && <Counted t={t} language={language} total={read.total} more={read.more} />}
                {talks ? matches.items.map((match) => <SearchCard key={`${match.channel.id}-${match.ts}`} {...o} match={match} words={words} open={here === `${match.channel.id}-${match.ts}`}
                  onOpen={(one, home) => {
                    // One answered, and a reply, open as their thread.
                    const thread = one.thread_ts || ((one.reply_count ?? 0) > 0 ? one.ts : undefined);
                    open(`${one.channel.id}-${one.ts}`, home, () => o.openMessage(one.channel.id, one.ts, thread));
                  }}
                  onForward={(one) => o.onForward(shownOf(one, o.names), one.channel.id)} />)
                  : <FileResults t={t} language={language} me={o.me} names={o.names} words={words} matches={files.items} open={here} beside={(id, run) => open(id, false, run)} />}
                <ReadEnd t={t} read={read as Read<unknown>} words={t("searchFailed")} />
                {read.known && read.items.length === 0 && !read.why && <NoResults t={t} />}
              </>
            )}
          </div>
        </div>
      </div>
    );
  };
  return { submit, again, query: line === null ? null : readable, line, page: line === null ? undefined : page(), on: line !== null, close };
}

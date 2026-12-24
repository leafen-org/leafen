// Search: the top bar's box (QuickSearch) shows, as one types, "다음에 대한
// 결과 표시: …" and the newest few messages that match (search/RecentMatches);
// choosing it opens the results in the sidebar's place and the conversation's,
// the top box saying "검색: …" ✕: "다음에 대한 결과: …" (what was searched from
// the box, its modifiers too), what to search (메시지 · DM · 파일 · 사람 · 채널
// · 캔버스, with how many of each — search/Kinds), that kind's filters, its
// order, how many, and what was found (search/SearchCard, FileResults,
// DmResults, PeopleResults, ChannelResults), twenty to a page with the pages
// under them (search/Pager). The kind and the order chosen stay for the next
// search while the results are open. What one leads to opens beside the
// results, which stay; they have an address of their own, and are there again
// after a reload. What is searched is one line of words and modifiers
// (search/query), the server's to read (search.messages).
import { useEffect, useMemo, useState } from "react";

import { callMethod } from "./api";
import { useListedChannels } from "./ChannelRows";
import type { Channel, Person } from "./Frame";
import { keepSearched, keepTyped, useTyped } from "./QuickSearch";
import { ReadEnd } from "./ReadEnd";
import { holdsChannel, useChannelResults } from "./search/ChannelResults";
import { useDmResults } from "./search/DmResults";
import { FileResults, type FileMatch } from "./search/FileResults";
import { Filters } from "./search/Filters";
import { KindsChip, KindsColumn, lineFor, tabWords, useKindsBeside, type Tab } from "./search/Kinds";
import { ORDERS, useSearchOrder } from "./search/order";
import { PAGE, Pager, pagesOf } from "./search/Pager";
import { foundPeople, usePeopleResults } from "./search/PeopleResults";
import { asks, shownLine, wordsOf } from "./search/query";
import { searchedWords } from "./search/RecentMatches";
import { SearchCard, type Match, type Shown } from "./search/SearchCard";
import { Counted, NoResults, Sorting } from "./search/Sorting";
import { sayingOf } from "./search/Token";
import type { SearchGroup } from "./searchWire.generated";
import type { ShownMessage } from "./Message";
import { shownOf } from "./raw";
import type { Place } from "./sidebar";
import type { Split } from "./useSplit";
import type { User } from "./usePeople";
import { useRead, type Page, type Read } from "./useRead";

export { RecentMatches } from "./search/RecentMatches";

// How many pages of a search the server reads.
const MOST_PAGES = 100;

// The search open in this tab, kept over a reload.
const keptAt = (me: string) => `leafen-messenger:${me}:search`;
type Kept = { line: string; tab: Tab; asked?: string };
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
  // What was searched from the box, as the results' head says it; the
  // filters change the line searched, not it.
  const [asked, setAsked] = useState("");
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
  const said = line ?? "";
  const { sort, setSort, forget, kept: chose, ordered } = useSearchOrder(said);
  const kept: Record<string, string> = { ...(exact ? { exact: "true" } : {}), ...chose };
  const talks = tab === "messages";
  const filed = tab === "files" || tab === "canvases";
  const key = `${lineFor(tab, said)}|${sort}|${JSON.stringify(kept)}`;
  // The page shown, the first again for another search, order or filter.
  const [paged, setPaged] = useState({ key: "", page: 1 });
  const page = paged.key === key ? paged.page : 1;
  const turn = (next: number) => {
    setPaged({ key, page: next });
    document.querySelector(".m-search-page")?.scrollTo({ top: 0 });
  };
  // A page of one kind's matches, read by its method: the group it answers, or why it couldn't.
  const asking = <Found,>(read: (args: Record<string, string>) => Promise<SearchGroup<Found> | string>) => async (): Promise<Page<Found>> => {
    const args: Record<string, string> = { query: lineFor(tab, said), count: String(PAGE), page: String(page), ...kept, ...ordered };
    const found = await read(args);
    if (typeof found === "string") return { why: found };
    return { items: found.matches, next: "", total: found.total, more: found.total_more };
  };
  const matches = useRead<Match>(line !== null && talks ? `${key}|${page}` : "", asking(async (args) => {
    const answer = await callMethod("search.messages", args);
    return answer.ok ? (answer.messages as SearchGroup<Match>) : answer.error;
  }));
  // Each file whole, as files.info has it.
  const files = useRead<FileMatch>(line !== null && filed ? `${key}|${page}` : "", asking(async (args) => {
    const answer = await callMethod("search.files", args);
    return answer.ok ? answer.files : answer.error;
  }));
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
  const dms = useDmResults({ t, language, me: o.me, names: o.names, writers: o.writers, line: said, words: wanted.split(/\s+/), on: line !== null && tab === "dms", open: here,
    onOpen: (raw) => open(raw.channel.id, false, () => o.openMessage(raw.channel.id, raw.latest?.ts ?? "")), onLine: setLine });

  useEffect(() => {
    if (line === null) return;
    try {
      sessionStorage.setItem(keptAt(o.me), JSON.stringify({ line, tab, asked }));
    } catch {
      // A browser that keeps nothing starts the search anew.
    }
  }, [line, tab, asked]);
  // A search from the box: of the kind asked for, the direct messages for
  // one of them (is:dm), else of the kind shown while the results are open.
  const submit = (text: string, what?: Tab) => {
    const trimmed = text.trim();
    if (!trimmed) return;
    setTab(what ?? (asks(trimmed, "is", "dm") ? "dms" : line === null ? "messages" : tab));
    setExact(false);
    setLine(trimmed);
    setAsked(trimmed);
    o.split.hide();
    keepSearched(trimmed);
    keepTyped("");
  };
  // What its address opens: the search this tab had.
  const again = () => {
    const had = keptSearch(o.me);
    if (had?.line) (setTab(had.tab in tabWords ? had.tab : "messages"), setLine(had.line), setAsked(had.asked ?? had.line), o.split.hide());
    return Boolean(had?.line);
  };
  const close = () => (setLine(null), forget(), setCounting(false));
  const saying = sayingOf(t, o.names, (id) => o.channels.find((one) => one.id === id)?.name ?? o.placeName(id));
  const results = () => {
    const kinds = {
      t, tab, line: said, args: kept, onPick: setTab, onCounting: () => setCounting(true),
      people: peopleFound,
      channels: listed.known || !wanted ? channelsFound : null,
    };
    const read = talks ? matches : files;
    const pages = pagesOf(read.total, MOST_PAGES);
    return (
      <div className="m-search-page">
        <div className="m-search-results" data-kinds={beside ? "" : undefined}>
          <div className="m-search-head">
            <h1>{t("resultsFor")} <q>{shownLine(asked || said, saying)}</q></h1>
          </div>
          {beside && <KindsColumn {...kinds} />}
          <div className="m-search-found-all">
            <div className="m-search-bar">
              {!beside && <KindsChip {...kinds} />}
              {tab === "channels" ? channels.filters : tab === "people" ? people.filters : tab === "dms" ? dms.filters
                : <Filters t={t} language={language} line={said} onLine={setLine} people={o.writers} channels={o.channels} messages={talks} exact={exact} onExact={setExact} />}
            </div>
            {tab === "channels" ? channels.list : tab === "people" ? people.list : tab === "dms" ? dms.list : (
              <>
                <Sorting t={t} orders={ORDERS} order={sort} onOrder={setSort} name={talks ? t("searchSortMessages") : undefined} />
                {read.known && <Counted t={t} total={read.total} more={read.more} />}
                <div role="list" aria-label={pages > 1 ? t(talks ? "searchMessagesPage" : "searchFilesPage", { page: String(page), pages: String(pages) }) : undefined}>
                  {talks ? matches.items.map((match) => <SearchCard key={`${match.channel.id}-${match.ts}`} {...o} match={match} words={words} open={here === `${match.channel.id}-${match.ts}`}
                    onOpen={(one, home) => {
                      // One answered, and a reply, open as their thread.
                      const thread = one.thread_ts || ((one.reply_count ?? 0) > 0 ? one.ts : undefined);
                      open(`${one.channel.id}-${one.ts}`, home, () => o.openMessage(one.channel.id, one.ts, thread));
                    }}
                    onForward={(one) => o.onForward(shownOf(one, o.names), one.channel.id)} />)
                    : <FileResults t={t} language={language} me={o.me} names={o.names} words={words} matches={files.items} open={here} beside={(id, run) => open(id, false, run)} />}
                </div>
                <ReadEnd t={t} read={read as Read<unknown>} words={t("searchFailed")} />
                {read.known && read.items.length === 0 && !read.why && <NoResults t={t} />}
                {read.known && <Pager t={t} page={page} pages={pages} onPage={turn} />}
              </>
            )}
          </div>
        </div>
      </div>
    );
  };
  // The top box says the line without a channel's "#", or what was typed in it last and not gone on with.
  const typed = useTyped();
  const boxed = line ?? (typed || null);
  return {
    submit, again, boxed,
    query: boxed === null ? null : shownLine(boxed, { ...saying, hash: false }),
    page: line === null ? undefined : results(),
    on: line !== null,
    close,
    // The bar's ✕: what it says goes too.
    end: () => (close(), keepTyped("")),
  };
}

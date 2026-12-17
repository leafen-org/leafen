// Search, as Slack's: the top bar's box (QuickSearch) shows, as one types,
// "다음에 대한 결과 표시: …" and the newest few messages that match
// (RecentMatches); choosing it opens the results over the whole client, the
// sidebar gone and the top box saying "검색: …" ✕: "다음에 대한 결과: …", what to
// search (메시지 · DM · 파일 · 사람 · 채널 · 캔버스, with how many of each), the
// filters (search/Filters), the order (가장 관련 있는 항목 · 최신 항목 순 · 오래된
// 항목 순), how many, and a card per match (search/SearchCard) opening it
// where it is. What is searched is one line of words and modifiers
// (search/query), the server's to read (search.messages).
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import type { Channel, Person } from "./Frame";
import * as I from "./icons";
import { openFile, openingOf } from "./fileOpening";
import { broadcast } from "./liveBus";
import { filesOf } from "./MessageFiles";
import { lineText } from "./mrkdwn";
import { clockShape, setMyPref, useMyPref } from "./myPrefs";
import { keepSearched } from "./QuickSearch";
import { ReadEnd } from "./ReadEnd";
import { useSoon } from "./readFiles";
import { Dropping, Filters } from "./search/Filters";
import { pieces, shownLine, wordsOf } from "./search/query";
import { lit, SearchCard, type Match, type Shown } from "./search/SearchCard";
import { Avatar } from "./ui";
import { useRead, type Page, type Read } from "./useRead";
import { calledBy } from "./peopleNames";
import { useHiddenPeople } from "./hidePeople";

// How many pages of a search the server reads, as Slack's.
const MOST_PAGES = 100;

type FileMatch = { id: string; name: string; title?: string; user?: string; created?: number; url_private_download?: string };
type Tab = "messages" | "dms" | "files" | "people" | "channels" | "canvases";
type Sort = "score" | "newest" | "oldest";
const tabWords = { messages: "searchTabMessages", dms: "dms", files: "filesPill", people: "searchTabPeople", channels: "searchTabChannels", canvases: "canvases" } as const;
const sortWords = { score: "mostRelevant", newest: "newestFirst", oldest: "oldestFirst" } as const;

/** The words searched, without modifiers, for lighting them up. */
function searchedWords(line: string): string[] {
  return pieces(line).filter((one) => !one.modifier && !one.raw.startsWith("-")).map((one) => one.raw.replace(/"/g, "").toLowerCase()).filter(Boolean);
}

/** A line as one kind of result is asked for. */
const lineFor = (tab: Tab, line: string) => (tab === "dms" ? `${line} is:dm` : tab === "canvases" ? `${line} type:canvases` : line);

/** A found message under the search box: its sender, where, when, its words
 * with the searched ones lit. */
function MatchCard({ t, language, names, placeName, match, words, onOpen }: Shown & { match: Match; words: string[]; onOpen: () => void }) {
  const where = match.channel.is_im || match.channel.is_mpim ? t("dmWith", { name: placeName(match.channel.id) }) : `# ${match.channel.name}`;
  const when = new Intl.DateTimeFormat(language, { month: "long", day: "numeric", ...clockShape() }).format(new Date(Number(match.ts) * 1000));
  // One of a person the reader hid is said to be there, and no more.
  const covered = useHiddenPeople().includes(match.user ?? "");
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

export function useSearch(o: Shown & {
  me: string;
  writers: Person[];
  people: Person[];
  channels: Channel[];
  openPlace: (id: string, kind: "channel" | "person") => void;
}) {
  const { t } = o;
  const [line, setLine] = useState<string | null>(null);
  const [tab, setTab] = useState<Tab>("messages");
  const [exact, setExact] = useState(false);
  const noBots = useMyPref("search_no_bots") === "true";
  const mine = useMyPref("search_mine") === "true";
  // Searches start in the order the reader chose (환경설정 › 고급), or the one they used last.
  const starts = useMyPref("search_sort"), last = useMyPref("search_sort_last");
  const first = starts === "last" ? last : starts;
  // What was picked since, until the search ends.
  const [picked, setPicked] = useState<Sort | null>(null);
  const sort: Sort = picked ?? (first === "newest" || first === "oldest" ? first : "score");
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
    const args: Record<string, string> = { query: lineFor(tab, line ?? ""), count: "20", page: String(page), ...kept };
    if (sort !== "score") Object.assign(args, { sort: "timestamp", sort_dir: sort === "oldest" ? "asc" : "desc" });
    const answer = await callMethod(method, args);
    if (!answer.ok) return { why: answer.error };
    const found = answer[field] as { total?: number; total_more?: boolean; matches?: unknown[] };
    const items = found.matches ?? [];
    return { items, next: items.length === 20 && page < MOST_PAGES ? String(page + 1) : "", total: found.total ?? 0, more: Boolean(found.total_more) };
  };
  const key = `${lineFor(tab, line ?? "")}|${sort}|${JSON.stringify(kept)}`;
  const matches = useRead<Match>(line !== null && talks ? key : "", asking("search.messages", "messages") as (cursor: string) => Promise<Page<Match>>);
  const files = useRead<FileMatch>(line !== null && filed ? key : "", asking("search.files", "files") as (cursor: string) => Promise<Page<FileMatch>>);

  const submit = (text: string, what: Tab = "messages") => {
    const trimmed = text.trim();
    if (!trimmed) return;
    setTab(what);
    setExact(false);
    setLine(trimmed);
    keepSearched(trimmed);
  };
  const close = () => (setLine(null), setPicked(null));
  const said = line ?? "";
  const words = searchedWords(said);
  const wanted = wordsOf(said).replace(/"/g, "").toLowerCase();
  const channels = o.channels.filter((one) => one.name.toLowerCase().includes(wanted));
  const people = o.people.filter((one) => calledBy(one, wanted));
  const readable = shownLine(said, o.names, (id) => o.channels.find((one) => one.id === id)?.name ?? o.placeName(id));
  // How many were found, "1,000+" where the server stopped counting.
  const counted = (read: Pick<Read<unknown>, "known" | "total" | "more">) =>
    read.known && read.total > 0 && <p className="m-search-count">{t(read.more ? "resultsCountMore" : "resultsCount", { count: read.total.toLocaleString(o.language) })}</p>;
  const none = <div className="m-search-none"><strong>{t("searchNone")}</strong><p>{t("searchNoneHelp")}</p></div>;
  const page =
    line !== null ? (
      <div className="m-page m-all-files m-search-results">
        <div className="m-search-head">
          <h1>{t("resultsFor")} <q>{wordsOf(said) || readable}</q></h1>
        </div>
        <div className="m-search-bar">
          <Dropping label={t(tabWords[tab])} mark={<I.Search size={14} />} on={false}>
            {(shut) => <Kinds t={t} tab={tab} line={said} args={kept} people={people.length} channels={channels.length} onPick={(next) => (shut(), setTab(next))} />}
          </Dropping>
          {(talks || filed) && <Filters t={t} language={o.language} line={said} onLine={setLine} people={o.writers} channels={o.channels} messages={talks} exact={exact} onExact={setExact} />}
        </div>
        {(talks || filed) && (
          <div className="m-search-sort">
            {t("searchSortBy")}{" "}
            <span className="m-search-sorts">
              <Dropping label={t(sortWords[sort])} mark={null} on={false}>
                {(shut) => (
                  <>
                    {(["score", "newest", "oldest"] as const).map((one) => (
                      <button key={one} type="button" role="menuitemradio" aria-checked={sort === one} onClick={() => (shut(), setSort(one))}>
                        <span className="m-menu-check">{sort === one && <I.Check size={14} />}</span>
                        <span>{t(sortWords[one])}</span>
                      </button>
                    ))}
                    <div className="m-menu-line" role="separator" />
                    <button type="button" role="menuitem" onClick={() => (shut(), broadcast({ type: "open_preferences", section: "advanced" }))}><span className="m-menu-check" /><span>{t("searchSortDefault")}</span></button>
                  </>
                )}
              </Dropping>
            </span>
          </div>
        )}
        {talks && (
          <>
            {counted(matches)}
            {matches.items.map((match) => <SearchCard key={`${match.channel.id}-${match.ts}`} {...o} match={match} words={words} onOpened={close} />)}
            <ReadEnd t={t} read={matches} />
            {matches.known && matches.items.length === 0 && !matches.why && none}
          </>
        )}
        {filed && (
          <>
            {counted(files)}
            {files.items.map((file) => (
              <button key={file.id} type="button" className="m-files-line" onClick={() => {
                // A file whose details stand beside the conversation leaves the search, as a channel pressed does.
                const shown = filesOf([file])?.[0];
                if (!shown) return;
                if (openingOf(shown) === "details") close();
                openFile(shown, o.names[file.user ?? ""] ?? "", file.created ? new Date(file.created * 1000) : undefined);
              }}>
                <span className="m-file-mark">{(file.name.split(".").pop() ?? "F").slice(0, 1).toUpperCase()}</span>
                <span className="m-attached-words">
                  <strong>{lit(file.title || file.name, words)}</strong>
                  <small>{o.names[file.user ?? ""] ?? ""}</small>
                </span>
              </button>
            ))}
            <ReadEnd t={t} read={files} />
            {files.known && files.items.length === 0 && !files.why && none}
          </>
        )}
        {tab === "channels" && (channels.length === 0 ? none : channels.map((one) => (
          <button key={one.id} type="button" className="m-files-line" onClick={() => (close(), o.openPlace(one.id, "channel"))}>
            <span className="m-file-mark m-link-mark">{one.isPrivate ? <I.Lock size={16} /> : <I.Hash size={16} />}</span>
            <span className="m-attached-words"><strong>{lit(one.name, words)}</strong></span>
          </button>
        )))}
        {tab === "people" && (people.length === 0 ? none : people.map((one) => (
          <button key={one.id} type="button" className="m-files-line" onClick={() => (close(), o.openPlace(one.id, "person"))}>
            <Avatar name={one.name} size={36} id={one.id} />
            <span className="m-attached-words"><strong>{lit(one.name, words)}</strong></span>
          </button>
        )))}
      </div>
    ) : undefined;

  return { submit, query: line === null ? null : readable, line, page, on: line !== null, close };
}

/** What kind of results to show, how many there are of each read as it opens. */
function Kinds({ t, tab, line, args, people, channels, onPick }: { t: Shown["t"]; tab: Tab; line: string; args: Record<string, string>; people: number; channels: number; onPick: (tab: Tab) => void }) {
  const [counts, setCounts] = useState<Partial<Record<Tab, string>>>({ people: String(people), channels: String(channels) });
  useEffect(() => {
    let alive = true;
    for (const one of ["messages", "dms", "files", "canvases"] as const) {
      const field = one === "messages" || one === "dms" ? "messages" : "files";
      void callMethod(`search.${field}`, { query: lineFor(one, line), count: "1", ...args }).then((answer) => {
        const found = answer.ok ? (answer[field] as { total?: number; total_more?: boolean }) : undefined;
        if (alive && found) setCounts((old) => ({ ...old, [one]: `${(found.total ?? 0).toLocaleString()}${found.total_more ? "+" : ""}` }));
      });
    }
    return () => {
      alive = false;
    };
  }, []);
  return (
    <>
      {(Object.keys(tabWords) as Tab[]).map((one) => (
        <button key={one} type="button" role="menuitemradio" aria-checked={tab === one} onClick={() => onPick(one)}>
          <span className="m-menu-check">{tab === one && <I.Check size={14} />}</span>
          <span>{t(tabWords[one])}</span>
          <span className="m-menu-hint">{counts[one] ?? ""}</span>
        </button>
      ))}
    </>
  );
}

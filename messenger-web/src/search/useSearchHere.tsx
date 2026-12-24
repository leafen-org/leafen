// A search of the open conversation alone, read beside it: the box's "이 대화에서
// 결과 보기" (QuickSearch.tsx) opens what was found there in the pane at the
// right, the conversation staying as it is — pressing one goes to it there, its
// thread in the pane's place with the way back to what was found. All of a
// search is the results' own page (useSearch.tsx), which it leads to.
import { useEffect, useState, type ReactNode } from "react";

import { AT, channelText, ChannelWords, useChannelLocked } from "../channelMark";
import { callMethod } from "../api";
import { conversationName, type Conversation } from "../Frame";
import * as I from "../icons";
import type { ShownMessage } from "../Message";
import { usePaneHead } from "../sidePane";
import { keepTyped } from "../QuickSearch";
import { shownOf, type Thread } from "../raw";
import { ReadEnd } from "../ReadEnd";
import type { SearchGroup } from "../searchWire.generated";
import { IconButton } from "../ui";
import { useRead } from "../useRead";
import "./here.css";
import { ORDERS, useSearchOrder } from "./order";
import { searchedWords } from "./RecentMatches";
import { SearchCard, type Match, type Shown } from "./SearchCard";
import { Counted, NoResults, Sorting } from "./Sorting";

const PAGE = 20;

/** A line searched in one conversation, as the box writes it. */
export const lineIn = (channel: string, words: string) => `in:<#${channel}> ${words}`;

type Here = Shown & {
  me: string;
  // The conversation shown, null for none (a page in its place).
  current: Conversation | null;
  // A thread open stands in the pane's place.
  thread: Thread | null;
  setThread: (thread: null) => void;
  // The whole search, of every conversation.
  onWhole: (line: string) => void;
  onForward: (message: ShownMessage, channel: string) => void;
};

function Found(o: Here & { conversation: Conversation; words: string; chosen: string; onChoose: (ts: string) => void; onClose: () => void }) {
  const { t, conversation, words } = o;
  const head = usePaneHead(o.onClose);
  const line = lineIn(conversation.id, words);
  const { sort, setSort, kept, ordered } = useSearchOrder(line);
  const read = useRead<Match>(`${line}|${sort}|${JSON.stringify(kept)}`, async (cursor) => {
    const page = Number(cursor || 1);
    const answer = await callMethod("search.messages", { query: line, count: String(PAGE), page: String(page), ...kept, ...ordered });
    if (!answer.ok) return { why: answer.error };
    const found = answer.messages as SearchGroup<Match>;
    return { items: found.matches, next: page * PAGE < found.total ? String(page + 1) : "", total: found.total, more: found.total_more };
  });
  const locked = useChannelLocked(conversation.kind === "channel" ? conversation.id : ""), name = conversationName(conversation);
  const said = t("searchHereTitle", { query: words, place: conversation.kind === "channel" ? `# ${AT}` : name });
  const title = channelText(said, name, locked);
  return (
    <aside className="m-thread m-search-here" aria-label={title}>
      <div className="m-thread-head">
        <div>
          {head.back && <IconButton label={t("back")} onClick={head.back}><I.CaretLeft size={18} /></IconButton>}
          <strong className="m-search-here-title" title={title}><ChannelWords said={said} name={name} locked={locked} size={15} /></strong>
        </div>
        {head.close && <div className="m-thread-head-tools"><IconButton label={t("close")} onClick={head.close}><I.Close size={18} /></IconButton></div>}
      </div>
      <div className="m-search-here-bar">
        {read.known && <Counted t={t} total={read.total} more={read.more} />}
        <button type="button" className="m-link-button" onClick={() => o.onWhole(line)}>{t("searchEverywhere")}</button>
        <Sorting t={t} orders={ORDERS} order={sort} onOrder={setSort} name={t("searchSortMessages")} />
      </div>
      <div className="m-search-here-list">
        <div role="list">
          {read.items.map((match) => (
            <SearchCard key={match.ts} {...o} within match={match} words={searchedWords(words)} open={o.chosen === match.ts}
              onOpen={(one) => {
                o.onChoose(one.ts);
                // In the conversation's place, it gives way to it.
                if (!head.close) o.onClose();
                // One answered, and a reply, open as their thread.
                o.goTo(one.channel.id, one.ts, one.thread_ts || ((one.reply_count ?? 0) > 0 ? one.ts : undefined));
              }}
              onForward={(one) => o.onForward(shownOf(one, o.names), one.channel.id)} />
          ))}
        </div>
        <ReadEnd t={t} read={read} words={t("searchFailed")} />
        {read.known && read.items.length === 0 && !read.why && <NoResults t={t} />}
      </div>
    </aside>
  );
}

export function useSearchHere(o: Here): {
  pane: ReactNode;
  search: (words: string) => void;
  close: () => void;
  // From a thread one of them opened, back to them.
  back?: () => void;
} {
  const [at, setAt] = useState<{ channel: string; words: string } | null>(null);
  // The one opened last, still so as they are come back to.
  const [chosen, setChosen] = useState("");
  const { current } = o;
  // Another conversation shown leaves it.
  useEffect(() => setAt((now) => (now && now.channel !== current?.id ? null : now)), [current?.id]);
  const on = current && at?.channel === current.id ? { conversation: current, words: at.words } : null;
  const close = () => setAt(null);
  return {
    pane: on && !o.thread ? <Found key={on.words} {...o} {...on} chosen={chosen} onChoose={setChosen} onClose={close} /> : undefined,
    search: (words) => {
      if (!current) return;
      o.setThread(null);
      setChosen("");
      setAt({ channel: current.id, words });
      // The top bar says it, and goes on from it.
      keepTyped(lineIn(current.id, words));
    },
    close,
    back: on && o.thread ? () => o.setThread(null) : undefined,
  };
}

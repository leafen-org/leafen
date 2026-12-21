// The channels a search finds, as Slack's: by their name or what they are
// for, archived ones among them, with the filters and orders the directory
// has, and the words searched lit. Pressed, one opens beside the results;
// "홈에서 열기" at home, the search left.
import { ReadFailed, whyWords } from "../FailedLine";
import { ChannelRow, useChannelFilters, type ChannelSort, type Listed, type useListedChannels } from "../ChannelRows";
import type { Place } from "../sidebar";
import type { Word, Words } from "../words";
import { lit } from "./SearchCard";
import { Counted, NoResults, Sorting } from "./Sorting";

// A search's own words for the first order, and the directory's for the rest.
const ORDERS: readonly (readonly [ChannelSort, Word])[] = [
  ["recommended", "mostRelevant"], ["az", "sortAZ"], ["za", "sortZA"], ["newest", "sortNewest"], ["oldest", "sortOldest"], ["most", "sortMost"], ["fewest", "sortFewest"],
];

/** Whether a channel is found by what is searched: its name or its description holds it. */
export const holdsChannel = (channel: Listed, wanted: string) =>
  Boolean(channel.name) && `${channel.name}\n${channel.purpose?.value ?? ""}`.toLowerCase().includes(wanted);

export function useChannelResults(o: {
  t: Words;
  language: string;
  wanted: string;
  words: string[];
  listed: ReturnType<typeof useListedChannels>;
  org?: string;
  places?: Place[];
  open: string;
  onOpen: (channel: Listed, home: boolean) => void;
}) {
  const { t, listed } = o;
  const { shown, filters, sort, setSort } = useChannelFilters({
    t, language: o.language, channels: listed.channels, org: o.org, places: o.places, archived: true, typed: o.wanted, holds: (channel) => holdsChannel(channel, o.wanted),
  });
  const light = (text: string) => lit(text, o.words);
  const list = (
    <>
      <Sorting t={t} orders={ORDERS} order={sort} onOrder={setSort} />
      {listed.why && <p className="m-start-error" role="alert">{whyWords(t, listed.why)}</p>}
      {listed.readWhy && <ReadFailed t={t} why={listed.readWhy} words={t("listFailed")} onRetry={() => void listed.load()} />}
      <Counted t={t} language={o.language} total={shown.length} />
      {shown.length > 0 && (
        <div className="m-channel-list" role="list">
          {shown.map((channel) => (
            <ChannelRow
              key={channel.id}
              t={t}
              channel={channel}
              places={o.places}
              name={light}
              purpose={light}
              open={o.open === channel.id}
              onOpen={() => o.onOpen(channel, false)}
              onHome={() => o.onOpen(channel, true)}
              onJoin={(join, until) => void listed.joinOrLeave(channel, join, until)}
            />
          ))}
        </div>
      )}
      {listed.known && shown.length === 0 && <NoResults t={t} />}
    </>
  );
  return { filters, list };
}

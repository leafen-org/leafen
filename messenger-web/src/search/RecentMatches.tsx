// Under the top box as one types, "최근 메시지": the newest few messages that
// match, each a card among the box's suggestions — its sender, where it is and
// when ("오늘, 오전 4:16"), its words with the searched ones lit. Pressing one
// opens it where it was said.
import "./found.css";
import { callMethod } from "../api";
import { AT, ChannelWords } from "../channelMark";
import { conversationLine } from "../conversationLine";
import { useCovered } from "../hidePeople";
import { heldIn, heldWords } from "../messageHeld";
import { lineText, useNamesInLines } from "../mrkdwn";
import { useSoon } from "../readFiles";
import { Avatar } from "../ui";
import { useRead } from "../useRead";
import { pieces } from "./query";
import { foundPlace, foundWhen, lit, type Match, type Shown } from "./SearchCard";

/** The words searched, without modifiers, for lighting them up. */
export function searchedWords(line: string): string[] {
  return pieces(line).filter((one) => !one.modifier && !one.raw.startsWith("-")).map((one) => one.raw.replace(/"/g, "").toLowerCase()).filter(Boolean);
}

/** A found message among the box's suggestions. */
function MatchCard(o: Shown & { me: string; match: Match; words: string[]; onOpen: () => void }) {
  const { t, names, match } = o;
  const { where, talk } = foundPlace(o, match);
  const reply = Boolean(match.thread_ts && match.thread_ts !== match.ts);
  const place = talk ? where : `# ${AT}`;
  const said = reply ? t("threadIn", { place }) : place;
  useNamesInLines();
  // One of a person the reader hid is said to be there, and no more.
  const covered = useCovered()(match.user);
  return (
    <div role="option" aria-selected={false} className="m-quick-match" onMouseDown={(event) => event.preventDefault()} onClick={o.onOpen}>
      <span className="m-quick-match-card">
        <Avatar name={covered ? "" : names[match.user ?? ""] ?? "?"} size={36} id={covered ? undefined : match.user} />
        <span className="m-search-words">
          <span className="m-search-top">
            <strong>{covered ? t("hiddenPerson") : names[match.user ?? ""] ?? match.username ?? match.user}</strong>
            <span className="m-search-place">{talk ? said : <ChannelWords said={said} name={where} locked={match.channel.is_private} />}</span>
            <span className="m-viewer-gap" />
            <span className="m-search-when">{foundWhen(t, o.language, match.ts)}</span>
          </span>
          <span className="m-search-text">{covered ? t("hiddenPersonMessage") : lit(conversationLine(t, match) ?? (lineText(match.text ?? "", names) || heldWords(t, heldIn(match))), o.words)}</span>
        </span>
      </span>
    </div>
  );
}

export function RecentMatches(o: Shown & { me: string; typed: string; onOpened: () => void }) {
  const typed = useSoon(o.typed.trim());
  const read = useRead<Match>(typed, async () => {
    // Three of them and no count: the server stops at the third.
    const answer = await callMethod("search.messages", { query: typed, count: "3", sort: "timestamp", total: "false" });
    return answer.ok ? { items: (answer.messages.matches as Match[]).slice(0, 3), next: "" } : { why: answer.error };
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
      <div className="m-quick-head" role="presentation">{o.t("recentMessages")}</div>
      {found.map((match) => (
        <MatchCard key={`${match.channel.id}-${match.ts}`} {...o} match={match} words={searchedWords(o.typed)} onOpen={() => open(match)} />
      ))}
    </>
  );
}

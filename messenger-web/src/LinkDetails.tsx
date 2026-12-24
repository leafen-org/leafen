// A link's details beside its conversation ("링크 세부정보 보기", the ⓘ of its line
// among the files and links): what it is called over its address, who shared it
// first and when, and every message it is in as a card, the oldest first — of
// the conversations the reader reads: one they don't isn't there, nor counted.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import { callMethod } from "./api";
import type { ConversationLink, ConversationLinkShare } from "./conversationsWire.generated";
import * as I from "./icons";
import { linesOf } from "./LinkLine";
import { useLive } from "./liveBus";
import { linkTarget } from "./mrkdwn";
import { ReadEnd } from "./ReadEnd";
import { SharedCount, SharedOn, type OpenShared } from "./SharedOn";
import { usePaneHead } from "./sidePane";
import { longDay } from "./threadTime";
import { useRead } from "./useRead";
import type { Words } from "./words";

export function LinkDetails(props: {
  t: Words;
  language: string;
  link: ConversationLink;
  me: string;
  names: Record<string, string>;
  channelName: (id: string) => string | undefined;
  openPerson: (id: string) => void;
  openShared: OpenShared;
  onClose: () => void;
}) {
  const { t, link, names } = props;
  const head = usePaneHead(props.onClose);
  const read = useRead<ConversationLinkShare>(link.url, async (cursor) => {
    const answer = await callMethod("conversations.linkShares", { url: link.url, cursor });
    if (!answer.ok) return { why: answer.error };
    return { items: answer.shares, next: answer.response_metadata.next_cursor, total: answer.total, more: answer.total_more };
  });
  useLive((event) => {
    if (event.type === "message" && (event.subtype === "message_deleted" || JSON.stringify(event).includes(link.url))) read.reload();
  });
  const first = read.items[0];
  const target = linkTarget(link.url);
  const at = first && new Date(Number(first.ts) * 1000);
  return (
    <aside className="m-given-details m-thread" aria-label={t("linkDetailsView")}>
      <div className="m-given-details-kind">
        {head.back && <button type="button" className="m-icon-button m-given-details-back" aria-label={t("back")} title={t("back")} onClick={head.back}><I.ArrowLeft size={18} /></button>}
        {t("linkWord")}
        {head.close && <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={head.close}><I.Close size={18} /></button>}
      </div>
      <div className="m-link-details">
        <h2><I.LinkIcon size={20} /><span>{linesOf(link)[0]}</span></h2>
        {target ? <a href={target} target="_blank" rel="noreferrer">{link.url}</a> : <span>{link.url}</span>}
        {first && (
          <div className="m-link-details-first">
            {first.user && (
              <p>
                {sentencePlaces({ name: <button type="button" className="m-link-button" onClick={() => props.openPerson(first.user!)}>{names[first.user] ?? first.user}</button> }, (place) => t("linkFirstShared", place))}
              </p>
            )}
            <p>{at!.toDateString() === new Date().toDateString() ? t("linkSharedToday") : t("linkSharedOn", { date: longDay(props.language, at!) })}</p>
          </div>
        )}
        {read.total > 0 && <SharedCount t={t} count={read.total} more={read.more} />}
        {read.items.map((one) => (
          <SharedOn key={`${one.channel}-${one.ts}`} t={t} language={props.language} place={{ channel: one.channel, name: one.channel_name, ts: one.ts }} names={names} me={props.me}
            title={props.channelName(one.channel) ?? one.channel_name} onOpen={props.openShared} />
        ))}
        <ReadEnd t={t} read={read} words={t("linkSharesFailed")} />
      </div>
    </aside>
  );
}

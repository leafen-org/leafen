// The messages something was shared in, as its details list them: a file's
// (GivenDetails.tsx) and a link's (LinkDetails.tsx), each a card — the thread
// it is in and when, whose it is and its words — that opens that thread in the
// details' place, ← back to them.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import { callMethod } from "./api";
import { MarkOf } from "./channelMark";
import { ReadFailed } from "./FailedLine";
import type { ShownMessage } from "./Message";
import { MrkdwnText, RichBlocks } from "./MessageText";
import { conversationLine } from "./conversationLine";
import { clockShape } from "./myPrefs";
import { shownOf, type RawMessage } from "./raw";
import { richBlocks } from "./richtext";
import { Avatar } from "./ui";
import { useRead } from "./useRead";
import type { Words } from "./words";

/** A message something was shared in; thread is the message its thread began at. */
export type SharedPlace = { channel: string; name: string; ts: string };
export type OpenShared = (place: { channel: string; ts: string; thread: string }) => void;

/** "대화 N", over the cards. */
export function SharedCount({ t, count, more }: { t: Words; count: number; more?: boolean }) {
  const said = more ? `${count}+` : count;
  return (
    <h3 className="m-shared-on-count" aria-label={t("conversationsCount", { count: said })}>
      {sentencePlaces({ conversations: <strong>{t("conversationsWord")}</strong> }, (at) => t("conversationsHead", { count: said, ...at }))}
    </h3>
  );
}

// What a message taken away meanwhile answers.
const GONE = new Set(["thread_not_found", "message_not_found", "channel_not_found", "not_in_channel"]);

/** When a message was sent, as its card says it: the time today, else the day. */
function sentWhen(language: string, at: Date): string {
  const now = new Date();
  if (at.toDateString() === now.toDateString()) return new Intl.DateTimeFormat(language, clockShape()).format(at);
  const year = at.getFullYear() === now.getFullYear() ? {} : { year: "numeric" as const };
  return new Intl.DateTimeFormat(language, { ...year, month: "short", day: "numeric" }).format(at);
}

/** One of them, as its card. */
export function SharedOn(props: { t: Words; language: string; place: SharedPlace; names: Record<string, string>; me: string; title: string; onOpen: OpenShared }) {
  const { t, place, names } = props;
  const read = useRead<ShownMessage>(`${place.channel}|${place.ts}`, async () => {
    // By its thread: a reply isn't among the conversation's own messages.
    const answer = await callMethod("conversations.replies", { channel: place.channel, ts: place.ts, latest: place.ts, oldest: place.ts, inclusive: "true", limit: "2" });
    if (!answer.ok) return GONE.has(answer.error) ? { items: [], next: "" } : { why: answer.error };
    const raw = (answer.messages as RawMessage[] | undefined) ?? [];
    return { items: raw.filter((one) => one.ts === place.ts).map((one) => shownOf(one, names)), next: "" };
  });
  const message = read.items[0];
  if (read.known && !message) return null;
  if (read.why && !message) return <ReadFailed t={t} why={read.why} words={t("messageReadFailed")} onRetry={read.again} />;
  const blocks = message ? richBlocks(message.blocks) : [];
  // A line of the conversation's own is said in the reader's language: a tab an agent made of the file.
  const words = message && (conversationLine(t, { ...message.fields, subtype: message.subtype, text: message.text, agent_views: message.agentViews }) ?? message.text);
  return (
    <button type="button" className="m-shared-on" onClick={() => props.onOpen({ channel: place.channel, ts: place.ts, thread: message?.thread || place.ts })}>
      <span className="m-shared-on-where">
        <span className="m-shared-on-place">
          {sentencePlaces({
            channel: <>{!(place.channel.startsWith("D") || place.channel.startsWith("G")) && <MarkOf id={place.channel} size={12} />}{props.title}</>,
          }, (at) => t("threadOf", at))}
        </span>
        <time>{sentWhen(props.language, new Date(Number(place.ts) * 1000))}</time>
      </span>
      {message && (
        <>
          <span className="m-shared-on-who"><Avatar name={names[message.user] ?? message.name} size={24} id={message.user} /><strong>{names[message.user] ?? message.name}</strong></span>
          {(blocks.length > 0 || words?.trim()) && (
            <span className="m-text">
              {blocks.length > 0 ? <RichBlocks blocks={blocks} names={names} me={props.me} /> : <MrkdwnText text={words ?? ""} names={names} me={props.me} />}
            </span>
          )}
        </>
      )}
      {!message && <span className="m-dim" aria-busy="true">{t("loadingWord")}</span>}
    </button>
  );
}


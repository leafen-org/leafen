// A huddle's thread inside its window: what its people send one another —
// messages, files, links —, kept as the thread of the huddle's message in its
// conversation, there after the huddle ends — one begun in a thread, that
// thread, its first message above its replies. Its box can send to the channel
// too.
import { useCallback, useEffect, useRef, useState } from "react";

import { AT, channelText, ChannelWordsOf } from "../channelMark";
import { channelLockedNow } from "../channelNames";
import { Composer } from "../Composer";
import { ReadFailed } from "../FailedLine";
import type { Conversation, Person } from "../Frame";
import { useLive } from "../liveBus";
import { Message, type ShownMessage } from "../Message";
import { rowKey, useOutgoing, whyNotSent, withWaiting } from "../outgoing";
import { shownOf, type RawMessage } from "../raw";
import { sendFiles } from "../sendFiles";
import type { ActionsIn } from "../UnreadMessages";
import type { useDrafts } from "../useDrafts";
import { SAID, unheard } from "../unheard";
import { readThread } from "../useHistory";
import type { Words } from "../words";
import "./thread.css";
import { listed } from "../namesSaid";

/** What a thread's messages and box need of the messenger: who may be
 * named, the drafts, what a message's buttons do, and where a conversation
 * ID leads. */
export type ThreadTools = {
  me: Person | null;
  people: Person[];
  drafts: ReturnType<typeof useDrafts>;
  actionsIn: ActionsIn;
  conversationOf: (id: string) => Conversation | null;
};

export function HuddleThread(props: { t: Words; language: string; names: Record<string, string>; tools: ThreadTools; channel: string; root: string }) {
  const { t, language, names, tools, channel, root } = props;
  const place = tools.conversationOf(channel);
  const [replies, setReplies] = useState<ShownMessage[] | null>(null);
  // The thread's first message where it is not the huddle's own line.
  const [parent, setParent] = useState<ShownMessage | null>(null);
  const [why, setWhy] = useState("");
  const outgoing = useOutgoing(tools.me);
  const shown = useCallback((raw: RawMessage) => shownOf(raw, names), [names]);
  const load = useCallback(async () => {
    const read = await readThread(channel, root, shown);
    if (read.thread) (setReplies(read.thread.replies), setParent(read.thread.parent.subtype === "huddle_thread" ? null : read.thread.parent));
    setWhy(read.why ?? "");
  }, [channel, root, shown]);
  useEffect(() => void load(), [load]);
  // Read anew as one of its messages comes, changes or goes, or a reaction does.
  const due = useRef(0);
  useLive((event) => {
    const raw = event.message as RawMessage | undefined;
    const here = event.channel === channel || (event.item as { channel?: string } | undefined)?.channel === channel;
    const ours = event.type === "message" && (event.thread_ts === root || raw?.thread_ts === root || event.subtype === "message_deleted");
    if (!(here && (ours || event.type === "reaction_added" || event.type === "reaction_removed")) && !unheard(event, SAID)) return;
    window.clearTimeout(due.current);
    due.current = window.setTimeout(() => void load(), 250);
  });
  const end = useRef<HTMLDivElement>(null);
  const all = replies && withWaiting(replies, outgoing.waiting.filter((sent) => sent.channel === channel && sent.thread === root));
  useEffect(() => { end.current?.scrollIntoView({ block: "end" }); }, [all?.length]);
  if (!place) return null;
  const change = (ts: string, how: (message: ShownMessage) => ShownMessage | null) =>
    setReplies((now) => (now ?? []).flatMap((one) => (one.ts !== ts ? [one] : [how(one)].filter((after): after is ShownMessage => Boolean(after)))));
  const actions = { ...tools.actionsIn(place, change), onThread: undefined };
  const named = place.kind === "channel" ? place.name : place.kind === "dm" ? place.person.name : listed(place.people.map((one) => one.name));
  const said = (word: "huddleThreadIn" | "huddleThreadHelp" | "huddleThreadHelpDm") =>
    place.kind === "channel" ? <ChannelWordsOf id={place.id} said={t(word, { place: `#${AT}` })} name={place.name} /> : t(word, { place: named });
  const key = `${channel}|${root}`;
  const draft = tools.drafts.drafts[key];
  return (
    <section className="m-huddle-thread" aria-label={place.kind === "channel" ? channelText(t("huddleThreadIn", { place: `#${AT}` }), place.name, channelLockedNow(place.id)) : t("huddleThreadIn", { place: named })}>
      <header>{said("huddleThreadIn")}</header>
      <div className="m-huddle-thread-body">
        {parent && all && (
          <>
            <Message t={t} language={language} message={parent} follows={false} actions={actions} names={names} />
            <div className="m-thread-count-line">
              <span>{t("replies", { count: all.length })}</span>
            </div>
          </>
        )}
        {all?.length === 0 && !why && (
          <div className="m-huddle-thread-none">
            <span aria-hidden="true">💬</span>
            <strong>{t("huddleThreadNone")}</strong>
            <p>{said(place.kind === "channel" ? "huddleThreadHelp" : "huddleThreadHelpDm")}</p>
          </div>
        )}
        {all?.map((reply) => <Message key={rowKey(reply)} t={t} language={language} message={reply} follows={false} actions={actions} names={names}
          alsoIn={{ channel, kind: place.kind }} />)}
        {why && <ReadFailed t={t} why={why} words={t("repliesStopped")} onRetry={() => void load()} />}
        <div ref={end} />
      </div>
      <Composer
        t={t}
        current={place}
        people={tools.people}
        thread
        draft={draft?.blocks}
        draftFiles={draft?.files}
        draftsKnown={tools.drafts.known}
        place={key}
        names={names}
        onDraft={(text, blocks, files) => tools.drafts.save(channel, root, text, blocks, false, files)}
        onSend={async (text, also, blocks) =>
          whyNotSent(await outgoing.send({ channel, thread: root, broadcast: Boolean(also) }, text, blocks, (answer) => {
            const reply = shown(answer.message as RawMessage);
            setReplies((now) => (now?.some((one) => one.ts === reply.ts) ? now : [...(now ?? []), reply]));
          }))
        }
        onSendFiles={(text, blocks, files, shown) => sendFiles(channel, root, text, blocks, files, shown)}
      />
    </section>
  );
}

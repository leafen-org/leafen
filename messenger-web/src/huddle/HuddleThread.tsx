// A huddle's thread inside its window, as Slack's: what its people send one
// another — messages, files, links —, kept as the thread of the huddle's
// message in its conversation, there after the huddle ends. Its box can
// send to the channel too.
import { useCallback, useEffect, useRef, useState } from "react";

import { callMethod, failure } from "../api";
import { Composer } from "../Composer";
import { ReadFailed } from "../FailedLine";
import type { Conversation, Person } from "../Frame";
import { useLive } from "../liveBus";
import { Message, type ShownMessage } from "../Message";
import { shownOf, type RawMessage } from "../raw";
import { sendFiles } from "../sendFiles";
import type { ActionsIn } from "../UnreadMessages";
import type { useDrafts } from "../useDrafts";
import { readThread } from "../useHistory";
import type { Words } from "../words";
import "./thread.css";

/** What a thread's messages and box need of the messenger: who may be
 * named, the drafts, what a message's buttons do, and where a conversation
 * ID leads. */
export type ThreadTools = {
  people: Person[];
  drafts: ReturnType<typeof useDrafts>;
  actionsIn: ActionsIn;
  conversationOf: (id: string) => Conversation | null;
};

export function HuddleThread(props: { t: Words; language: string; names: Record<string, string>; tools: ThreadTools; channel: string; root: string }) {
  const { t, language, names, tools, channel, root } = props;
  const place = tools.conversationOf(channel);
  const [replies, setReplies] = useState<ShownMessage[] | null>(null);
  const [why, setWhy] = useState("");
  const shown = useCallback((raw: RawMessage) => shownOf(raw, names), [names]);
  const load = useCallback(async () => {
    const read = await readThread(channel, root, shown);
    if (read.thread) setReplies(read.thread.replies);
    setWhy(read.why ?? "");
  }, [channel, root, shown]);
  useEffect(() => void load(), [load]);
  // Read anew as one of its messages comes, changes or goes, or a reaction does.
  const due = useRef(0);
  useLive((event) => {
    const raw = event.message as RawMessage | undefined;
    const here = event.channel === channel || (event.item as { channel?: string } | undefined)?.channel === channel;
    const ours = event.type === "message" && (event.thread_ts === root || raw?.thread_ts === root || event.subtype === "message_deleted");
    if (!(here && (ours || event.type === "reaction_added" || event.type === "reaction_removed")) && event.type !== "hello") return;
    window.clearTimeout(due.current);
    due.current = window.setTimeout(() => void load(), 250);
  });
  const end = useRef<HTMLDivElement>(null);
  useEffect(() => { end.current?.scrollIntoView({ block: "end" }); }, [replies?.length]);
  if (!place) return null;
  const change = (ts: string, how: (message: ShownMessage) => ShownMessage | null) =>
    setReplies((now) => (now ?? []).flatMap((one) => (one.ts !== ts ? [one] : [how(one)].filter((after): after is ShownMessage => Boolean(after)))));
  const actions = { ...tools.actionsIn(place, change), onThread: undefined };
  const named = place.kind === "channel" ? `#${place.name}` : place.kind === "dm" ? place.person.name : place.people.map((one) => one.name).join(", ");
  const key = `${channel}|${root}`;
  const draft = tools.drafts.drafts[key];
  return (
    <section className="m-huddle-thread" aria-label={t("huddleThreadIn", { place: named })}>
      <header>{t("huddleThreadIn", { place: named })}</header>
      <div className="m-huddle-thread-body">
        {replies?.length === 0 && !why && (
          <div className="m-huddle-thread-none">
            <span aria-hidden="true">💬</span>
            <strong>{t("huddleThreadNone")}</strong>
            <p>{t(place.kind === "channel" ? "huddleThreadHelp" : "huddleThreadHelpDm", { place: named })}</p>
          </div>
        )}
        {replies?.map((reply) => <Message key={reply.ts} t={t} language={language} message={reply} follows={false} actions={actions} names={names} />)}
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
          failure(await callMethod("chat.postMessage", { channel, text, ...(blocks ? { blocks } : {}), thread_ts: root, reply_broadcast: String(Boolean(also)), client_msg_id: crypto.randomUUID() }))
        }
        onSendFiles={(text, blocks, files) => sendFiles(channel, root, text, blocks, files)}
      />
    </section>
  );
}

// The thread open beside its conversation, as Slack's: its parent, how many
// replies, each of them, and a box to reply in — read as it is seen to its
// end.
import { useRef } from "react";

import { SessionBar } from "./AgentSession";
import { useChannelRules } from "./channelRules";
import { Composer } from "./Composer";
import { ReadFailed } from "./FailedLine";
import { conversationName, type Conversation, type FrameProps } from "./Frame";
import * as I from "./icons";
import { TalkOffers, TalkStatus } from "./kit/Talk";
import { Message } from "./Message";
import { useSeen } from "./seen";
import { sendFiles } from "./sendFiles";
import { IconButton } from "./ui";

/** The thread at the conversation's side; or, an app's talked with, in the
 * conversation's place, its first message the app's own mark. */
export function ThreadPane(props: FrameProps & { current: Conversation; talk?: { onNew: () => void } }) {
  const { t, language, current, thread, names, actions, onReply, onCloseThread } = props;
  const body = useRef<HTMLDivElement>(null);
  const atEnd = () => {
    const list = body.current;
    return Boolean(list && !thread?.stopped) && list!.scrollHeight - list!.scrollTop - list!.clientHeight < 40;
  };
  const look = useSeen(thread?.replies.at(-1)?.ts, atEnd, (ts) => thread && props.onSeenThread?.(thread.parent.ts, ts));
  const rules = useChannelRules(current.kind === "channel" ? current.id : undefined);
  if (!thread) return null;
  const name = conversationName(current);
  // The thread's own count, not how many of its replies were read.
  // What only the reader sees counts for nobody.
  const replies = Math.max(thread.parent.replyCount ?? 0, thread.replies.filter((one) => !one.ephemeral).length);
  return (
    <aside className={props.talk ? "m-thread m-talk" : "m-thread"} aria-label={t(props.talk ? "talkNow" : "thread")}>
      {props.talk ? (
        <div className="m-talk-head">
          <strong>{thread.parent.talk?.title}</strong>
          <button type="button" className="m-plain" onClick={props.talk.onNew}>{t("talkNew")}</button>
        </div>
      ) : (
      <div className="m-thread-head">
        <div>
          <strong>{t("thread")}</strong>
          <span className="m-thread-where">{current.kind === "channel" ? `# ${name}` : name}</span>
        </div>
        <IconButton label={t("close")} onClick={onCloseThread}>
          <I.Close size={18} />
        </IconButton>
      </div>
      )}
      <div className="m-thread-body" ref={body} onScroll={look}>
        <SessionBar t={t} channel={current.id} thread={thread.parent.ts} />
        {!thread.parent.talk && <Message t={t} language={language} message={thread.parent} follows={false} actions={{ ...actions, onThread: undefined }} names={names} highlighted />}
        {replies > 0 && !props.talk && (
          <div className="m-thread-count-line">
            <span>{replies === 1 ? t("oneReply") : t("replies", { count: replies })}</span>
          </div>
        )}
        {thread.replies.map((reply) => (
          <Message key={reply.ts} t={t} language={language} message={reply} follows={false} actions={{ ...actions, onThread: undefined }} names={names}
            alsoIn={{ channel: current.id, kind: current.kind }} />
        ))}
        {thread.parent.talk && !thread.replies.some((one) => one.user === actions.me) && <TalkOffers t={t} talk={thread.parent.talk} name={name} onAsk={(words) => onReply?.(words, false)} />}
        <TalkStatus channel={current.id} thread={thread.parent.ts} names={names} />
        {thread.stopped && <ReadFailed t={t} why={thread.stopped} words={t("repliesStopped")} onRetry={() => props.onRetryThread?.()} />}
      </div>
      {!rules.mayThread ? <div className="m-archived-bar">{t("postBarNoThreads")}</div> : <Composer
        key={`${current.id}-${thread.parent.ts}`}
        t={t}
        current={current}
        people={props.people}
        thread
        placeholder={props.talk ? t("messageToPerson", { name }) : undefined}
        draft={props.drafts?.[`${current.id}|${thread.parent.ts}`]?.blocks}
        draftsKnown={props.draftsKnown}
        place={`${current.id}|${thread.parent.ts}`}
        names={names}
        draftFiles={props.drafts?.[`${current.id}|${thread.parent.ts}`]?.files}
        onDraft={(text, blocks, files) => props.onDraft?.(current.id, thread.parent.ts, text, blocks, files)}
        onSend={(text, also, blocks) => onReply?.(text, also, blocks)}
        onSendFiles={(text, blocks, files) => sendFiles(current.id, thread.parent.ts, text, blocks, files)}
      />}
    </aside>
  );
}

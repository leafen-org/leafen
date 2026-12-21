// The thread open beside its conversation, as Slack's: its parent, how many
// replies, each of them, and a box to reply in — read as it is seen to its
// end; at its head a ⋮ (ThreadHeadMenu.tsx).
import { useMemo, useRef } from "react";
import { createPortal } from "react-dom";

import { SessionBar } from "./AgentSession";
import { useChannelRules } from "./channelRules";
import { Composer } from "./Composer";
import { ReadFailed } from "./FailedLine";
import { conversationName, type Conversation, type FrameProps } from "./Frame";
import * as I from "./icons";
import { TalkOffers, TalkStatus } from "./kit/Talk";
import { Message, when } from "./Message";
import { useLive } from "./liveBus";
import { clockShape } from "./myPrefs";
import { newestThere, rowKey } from "./outgoing";
import { useSeen } from "./seen";
import { ThreadBack } from "./threadBack";
import { sendFiles } from "./sendFiles";
import { AloneLine } from "./SystemLine";
import { openInSplit, useSplitOffered } from "./splitView";
import { threadTime, useMinute } from "./threadTime";
import { ThreadHeadMenu } from "./ThreadHeadMenu";
import { PaneResizer } from "./Resizer";
import { IconButton } from "./ui";
import { useSimple } from "./oneAtATime";
import { useViewerSide } from "./viewerSide";

/** The thread at the conversation's side; or, an app's talked with, in the
 * conversation's place, its first message the app's own mark. */
// inSplit: the thread is the split view's (splitView.ts) — not opened there again from its ⋮.
// edge: it stands in the pane's column beside the conversation, its left edge dragged to widen it.
export function ThreadPane(props: FrameProps & { current: Conversation; talk?: { onNew: () => void }; onBack?: () => void; over?: boolean; inSplit?: boolean; edge?: boolean }) {
  const { t, language, current, thread, names, actions, onReply, onCloseThread } = props;
  const body = useRef<HTMLDivElement>(null);
  const offered = useSplitOffered();
  const atEnd = () => {
    const list = body.current;
    return Boolean(list && !thread?.stopped && !thread?.reading) && list!.scrollHeight - list!.scrollTop - list!.clientHeight < 40;
  };
  const look = useSeen(thread ? newestThere(thread.replies)?.ts : undefined, atEnd, (ts) => thread && props.onSeenThread?.(thread.parent.ts, ts));
  const rules = useChannelRules(current.kind === "channel" ? current.id : undefined);
  // What can be done here, but opening the thread it is.
  const inside = useMemo(() => ({ ...actions, onThread: undefined }), [actions]);
  const side = useViewerSide();
  const now = useMinute();
  // In the simplified layout the way back is the trail over the screen: the head is the thread's name and its ⋮ alone, as Slack's.
  const simple = useSimple();
  // Read beside a file opened large, it closes with the file.
  useLive((event) => {
    if (event.type === "close_thread") onCloseThread?.();
  });
  if (!thread) return null;
  const name = conversationName(current);
  // Its messages' times as Slack's thread says them (threadTime.ts).
  const sentAt = (ts: string) => threadTime(t, language, when(ts), now);
  // In the conversation's place (paneRoom.ts), it goes back to it, as Slack's, in place of closing.
  const back = props.over ? onCloseThread : props.onBack;
  // The thread's own count, not how many of its replies were read.
  // What only the reader sees counts for nobody.
  const replies = Math.max(thread.parent.replyCount ?? 0, thread.replies.filter((one) => !one.ephemeral).length);
  const pane = (
    <aside className={props.talk ? "m-thread m-talk" : props.inSplit ? "m-thread m-split-pane" : "m-thread"} aria-label={t(props.talk ? "talkNow" : "thread")}>
      {props.edge && !props.talk && <PaneResizer label={t("paneWidth")} />}
      {props.talk ? (
        <div className="m-talk-head">
          <strong>{thread.parent.talk?.title}</strong>
          <button type="button" className="m-plain" onClick={props.talk.onNew}>{t("talkNew")}</button>
        </div>
      ) : (
      <div className="m-thread-head">
        <div>
          {back && !simple && <IconButton label={t("back")} onClick={back}>{props.over ? <I.CaretLeft size={18} /> : <I.ArrowLeft size={18} />}</IconButton>}
          <strong>{t("thread")}</strong>
          {!simple && <span className="m-thread-where">{current.kind === "channel" ? `# ${name}` : name}</span>}
        </div>
        <div className="m-thread-head-tools">
          <ThreadHeadMenu t={t} language={language} current={current} parent={thread.parent} actions={actions} names={names}
            onSplit={props.inSplit || !offered ? undefined : () => (openInSplit({ kind: "thread", id: current.id, ts: thread.parent.ts }), onCloseThread?.())} />
          {!props.over && !simple && <IconButton label={t("close")} onClick={onCloseThread}>
            <I.Close size={18} />
          </IconButton>}
        </div>
      </div>
      )}
      {/* Esc on a message here gives the focus back to the thread's message in the conversation, the thread staying, as Slack's. */}
      <div className="m-thread-body" ref={body} onScroll={look} onKeyDown={(event) => {
        if (event.key !== "Escape" || !(event.target instanceof HTMLElement) || !event.target.matches("[data-ts]")) return;
        const there = document.querySelector<HTMLElement>(`.m-messages [data-ts="${CSS.escape(thread.parent.ts)}"]`);
        if (there) (event.preventDefault(), there.focus());
      }}>
        <ThreadBack.Provider value={() => actions.onThread?.(thread.parent.ts)}>
        <SessionBar t={t} channel={current.id} thread={thread.parent.ts} />
        {!thread.parent.talk && <Message t={t} language={language} message={thread.parent} follows={false} actions={inside} names={names} highlighted sent={sentAt(thread.parent.ts)} />}
        {replies > 0 && !props.talk && (
          <div className="m-thread-count-line">
            <span>{replies === 1 ? t("oneReply") : t("replies", { count: replies })}</span>
          </div>
        )}
        {thread.replies.map((reply) => reply.subtype === "ephemeral" ? (
          <AloneLine key={reply.ts} t={t} message={reply} who={{ names, me: actions.me ?? "" }} time={new Intl.DateTimeFormat(language, clockShape()).format(when(reply.ts))} />
        ) : (
          <Message key={rowKey(reply)} t={t} language={language} message={reply} follows={false} actions={inside} names={names}
            alsoIn={{ channel: current.id, kind: current.kind }} sent={sentAt(reply.ts)} />
        ))}
        {thread.parent.talk && !thread.replies.some((one) => one.user === actions.me) && <TalkOffers t={t} talk={thread.parent.talk} name={name} onAsk={(words) => onReply?.(words, false)} />}
        <TalkStatus channel={current.id} thread={thread.parent.ts} names={names} />
        {thread.reading && <div className="m-older" aria-busy="true" />}
        {thread.stopped && <ReadFailed t={t} why={thread.stopped} words={t("repliesStopped")} onRetry={() => props.onRetryThread?.()} />}
        </ThreadBack.Provider>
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
        onSendFiles={(text, blocks, files, shown) => sendFiles(current.id, thread.parent.ts, text, blocks, files, shown)}
      />}
    </aside>
  );
  return side && !props.talk ? createPortal(pane, side) : pane;
}

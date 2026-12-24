// The thread open beside its conversation: its parent, how many replies, each
// of them, and a box to reply in right after the last, in the list, scrolled
// with it (on a phone, and in an app's talk, at the pane's foot) — read as it
// is seen to its end; at its head a ⋮ (ThreadHeadMenu.tsx).
import { Fragment, useContext, useMemo, useRef } from "react";
import { createPortal } from "react-dom";

import { SessionBar } from "./AgentSession";
import { AT, ChannelWords, useChannelLocked } from "./channelMark";
import { useChannelRules } from "./channelRules";
import { Composer } from "./Composer";
import { pastLast } from "./focusPlaces";
import { ReadFailed } from "./FailedLine";
import { conversationName, type Conversation, type FrameProps } from "./Frame";
import * as I from "./icons";
import { JoinCard } from "./JoinCard";
import { TalkOffers, TalkStatus } from "./kit/Talk";
import { followsLast, Message, when, type ShownMessage } from "./Message";
import { useLive } from "./liveBus";
import { useCompact } from "./looksPrefs";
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
import { useNarrow } from "./phone";
import { useKeptAtEnd, useOpensAtEnd } from "./threadEnd";
import { PeopleContext } from "./usePeople";
import { useViewerSide } from "./viewerSide";
import "./threadPane.css";

// The reply another may show under: none after what only the reader sees, a line of its own.
const saidBefore = (reply?: ShownMessage) => (reply && reply.subtype !== "ephemeral" ? reply : null);

/** The thread at the conversation's side; or, an app's talked with, in the
 * conversation's place, its first message the app's own mark. */
// inSplit: the thread is the split view's (splitView.ts) — not opened there again from its ⋮.
// edge: it stands in the pane's column beside the conversation, its left edge dragged to widen it.
export function ThreadPane(props: FrameProps & { current: Conversation; talk?: { onNew: () => void }; onBack?: () => void; over?: boolean; inSplit?: boolean; edge?: boolean }) {
  const { t, language, current, thread, names, actions, onReply, onCloseThread } = props;
  const body = useRef<HTMLDivElement>(null);
  const offered = useSplitOffered();
  // The box stands in the list after the last reply, but on a phone and in an app's talk.
  const inList = !useNarrow() && !props.talk;
  // At its end: its last reply in sight, the box after it or not.
  const atEnd = () => {
    const list = body.current;
    if (!list || thread?.stopped || thread?.reading) return false;
    const foot = list.querySelector<HTMLElement>(":scope > :is(.m-composer, .m-archived-bar, .m-join-card)");
    return (foot ? foot.getBoundingClientRect().top - list.getBoundingClientRect().bottom : list.scrollHeight - list.scrollTop - list.clientHeight) < 40;
  };
  const keep = useKeptAtEnd(body, inList, `${current.id}|${thread?.parent.ts ?? ""}`, thread?.replies.length ?? 0);
  useOpensAtEnd(body, Boolean(thread && !thread.reading), `${current.id}|${thread?.parent.ts ?? ""}`);
  const seen = useSeen(thread ? newestThere(thread.replies)?.ts : undefined, atEnd, (ts) => thread && props.onSeenThread?.(thread.parent.ts, ts));
  const look = () => (keep(), seen());
  const { users } = useContext(PeopleContext);
  const rules = useChannelRules(current.kind === "channel" ? current.id : undefined);
  // What can be done here, but opening the thread it is.
  const inside = useMemo(() => ({ ...actions, onThread: undefined }), [actions]);
  const side = useViewerSide();
  const now = useMinute();
  // In the simplified layout the way back is the trail over the screen: the head is the thread's name and its ⋮ alone.
  const simple = useSimple(), compact = useCompact();
  const locked = useChannelLocked(current.id);
  // Read beside a file opened large, it closes with the file.
  useLive((event) => {
    if (event.type === "close_thread") onCloseThread?.();
  });
  const since = useUnreadFrom(thread?.parent);
  if (!thread) return null;
  // Where what the reader hadn't read as it opened begins.
  const fresh = since === undefined ? -1 : thread.replies.findIndex((one) => Number(one.ts) > Number(since) && one.user !== actions.me && !one.ephemeral);
  const name = conversationName(current);
  // Its messages' times as a thread says them (threadTime.ts).
  const sentAt = (ts: string) => threadTime(t, language, when(ts), now);
  // In the conversation's place (paneRoom.ts), it goes back to it, in place of closing.
  const back = props.over ? onCloseThread : props.onBack;
  // The thread's own count, not how many of its replies were read.
  // What only the reader sees counts for nobody.
  const replies = Math.max(thread.parent.replyCount ?? 0, thread.replies.filter((one) => !one.ephemeral).length);
  // Nothing is written to one whose account is deactivated.
  const left = current.kind === "dm" && Boolean(users[current.person.id]?.deleted);
  const place = `${current.id}|${thread.parent.ts}`;
  // A reply scheduled, edited in the box it was written in.
  const edited = props.editingScheduled?.thread === thread.parent.ts ? props.editingScheduled : undefined;
  // In a channel seen from outside, joining it is in the box's place.
  const outside = current.kind === "channel" && current.member === false && !current.archived;
  const foot = left || !rules.mayThread ? <div className="m-archived-bar">{t(left ? "deactivatedBar" : "postBarNoThreads")}</div> : <Composer
    key={edited ? `scheduled-${edited.id}` : `${current.id}-${thread.parent.ts}`}
    t={t} language={language}
    current={current}
    people={props.people}
    thread
    placeholder={props.talk ? t("messageToPerson", { name }) : t("threadsReply")}
    draft={edited ? edited.blocks : props.drafts?.[place]?.blocks}
    draftsKnown={edited ? true : props.draftsKnown}
    place={edited ? undefined : place}
    names={names}
    draftFiles={edited ? edited.files : props.drafts?.[place]?.files}
    editing={edited?.editing} startsAlso={edited?.broadcast}
    onDraft={edited ? undefined : (text, blocks, files) => props.onDraft?.(current.id, thread.parent.ts, text, blocks, files)}
    onSend={(text, also, blocks) => onReply?.(text, also, blocks)}
    onSendFiles={edited ? undefined : (text, blocks, files, shown, also) => sendFiles(current.id, thread.parent.ts, text, blocks, files, shown, also)}
    onSchedule={props.onSchedule && ((said, at) => props.onSchedule!({ channel: current.id, thread: thread.parent.ts, broadcast: said.broadcast }, said, at))}
    onSeeScheduled={() => props.onOutbox?.("scheduled")}
    scheduled={props.scheduled?.[place]}
  />;
  const box = outside ? <JoinCard t={t} name={conversationName(current)} reply outsiders={props.outsiders ?? []} names={names} onJoin={props.onJoin} /> : foot;
  const pane = (
    <aside className={props.talk ? "m-thread m-talk" : props.inSplit ? "m-thread m-split-pane" : "m-thread"} aria-label={t(props.talk ? "talkNow" : "thread")}>
      {props.edge && !props.talk && <PaneResizer label={t("paneWidth")} />}
      {props.talk ? (
        <div className="m-talk-head">
          <strong>{thread.parent.talk?.title}</strong>
          <button type="button" className="m-plain" onClick={props.talk.onNew}>{t("talkNew")}</button>
        </div>
      ) : (
      <div className="m-thread-head" role="toolbar" aria-label={t("toolsPane")}>
        <div>
          {back && !simple && <IconButton label={t("back")} onClick={back}>{props.over ? <I.CaretLeft size={18} /> : <I.ArrowLeft size={18} />}</IconButton>}
          <strong>{t("thread")}</strong>
          {/* Beside its conversation the pane says "스레드" alone; in a split view it names where it is, a channel with its mark. */}
          {!simple && props.inSplit && <span className="m-thread-where">{current.kind === "channel" ? <ChannelWords said={`# ${AT}`} name={name} locked={locked} hashIcon size={13} /> : name}</span>}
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
      {/* Esc on a message here gives the focus back to the thread's message in the conversation, the thread staying. */}
      <div className={compact ? "m-thread-body m-compact-pane" : "m-thread-body"} role="list" ref={body} onScroll={look} onKeyDown={(event) => {
        pastLast(event);
        if (event.key !== "Escape" || !(event.target instanceof HTMLElement) || !event.target.matches("[data-ts]")) return;
        const there = document.querySelector<HTMLElement>(`.m-messages [data-ts="${CSS.escape(thread.parent.ts)}"]`);
        if (there) (event.preventDefault(), there.focus());
      }}>
        <ThreadBack.Provider value={() => actions.onThread?.(thread.parent.ts)}>
        <SessionBar t={t} channel={current.id} thread={thread.parent.ts} />
        {!thread.parent.talk && <Message t={t} language={language} message={thread.parent} follows={false} actions={inside} names={names} sent={sentAt(thread.parent.ts)} />}
        {replies > 0 && !props.talk && (
          <div className="m-thread-count-line" data-new={fresh === 0 || undefined}>
            <span>{t("replies", { count: replies })}</span>
            {fresh === 0 && <span className="m-thread-new">{t("newItems")}</span>}
          </div>
        )}
        {thread.replies.map((reply, at) => reply.subtype === "ephemeral" ? (
          <AloneLine key={reply.ts} t={t} message={reply} who={{ names, me: actions.me ?? "" }} time={new Intl.DateTimeFormat(language, clockShape()).format(when(reply.ts))} />
        ) : (
          <Fragment key={rowKey(reply)}>
            {at === fresh && at > 0 && <div className="m-new-line" role="separator"><span>{t("newItems")}</span></div>}
            <Message t={t} language={language} message={reply} follows={!props.talk && at !== fresh && followsLast(saidBefore(thread.replies[at - 1]), reply)} actions={inside} names={names}
              alsoIn={{ channel: current.id, kind: current.kind }} sent={sentAt(reply.ts)} />
          </Fragment>
        ))}
        {thread.parent.talk && !thread.replies.some((one) => one.user === actions.me) && <TalkOffers t={t} talk={thread.parent.talk} name={name} onAsk={(words) => onReply?.(words, false)} />}
        <TalkStatus channel={current.id} thread={thread.parent.ts} names={names} />
        {thread.reading && <div className="m-older" aria-busy="true" />}
        {thread.stopped && <ReadFailed t={t} why={thread.stopped} words={t("repliesStopped")} onRetry={() => props.onRetryThread?.()} />}
        </ThreadBack.Provider>
        {inList && box}
      </div>
      {!inList && box}
    </aside>
  );
  return side && !props.talk ? createPortal(pane, side) : pane;
}

/** How far the reader had read a thread as it opened with replies waiting; undefined with none waiting. */
function useUnreadFrom(parent: ShownMessage | undefined): string | undefined {
  const at = useRef<{ ts?: string; since?: string }>({});
  if (parent?.ts !== at.current.ts) at.current = { ts: parent?.ts, since: parent?.threadUnread ? parent.threadRead ?? "0" : undefined };
  return at.current.since;
}

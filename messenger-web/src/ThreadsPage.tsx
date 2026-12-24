// The threads the reader follows, the Threads view: those with something
// unread first, a line that says so, and the rest, in each lot the one last
// replied in first; each with its first message, its latest replies — the
// unread ones under a line — and a box to reply in. Each stays where it stood
// as the page opened, while it is read and written in.
import { Fragment, useCallback, useEffect, useRef, useState } from "react";

import { callMethod, failure, list } from "./api";
import { MarkOf } from "./channelMark";
import { Composer } from "./Composer";
import { ReadFailed, whyWords } from "./FailedLine";
import type { Conversation, Person } from "./Frame";
import { useNamed } from "./hidePeople";
import * as I from "./icons";
import { useLive } from "./liveBus";
import { useCompact } from "./looksPrefs";
import { Message, when, type MessageActions, type ShownMessage } from "./Message";
import { namesTogether } from "./namesSaid";
import { rowKey, useOutgoing, whyNotSent, withWaiting } from "./outgoing";
import { shownOf, type RawMessage } from "./raw";
import { scheduleAt, type WaitingAt } from "./scheduled";
import { useInFront } from "./seen";
import { sendFiles } from "./sendFiles";
import type { useDrafts } from "./useDrafts";
import { unheard } from "./unheard";
import { readThread } from "./useHistory";
import { threadTime, useMinute } from "./threadTime";
import type { Words } from "./words";
import "./threads.css";

type Raw = { root_msg: RawMessage & { channel: string }; latest_replies: RawMessage[] | null; unread_count: number; last_read: string };
// waited: whether something in it was unread as it came on the page.
type Followed = { channel: string; root: ShownMessage; replies: ShownMessage[]; unread: number; read: string; waited: boolean };

const keyOf = (one: Followed) => `${one.channel}|${one.root.ts}`;
const latestOf = (one: Followed) => Number(one.replies.at(-1)?.ts ?? 0);

// Threads just followed stand first among the read ones.
function inLots(old: Followed[], come: Followed[]): Followed[] {
  const at = old.findIndex((one) => !one.waited);
  return at < 0 ? [...old, ...come] : [...old.slice(0, at), ...come, ...old.slice(at)];
}

export function ThreadsPage(props: {
  t: Words;
  language: string;
  me: Person;
  names: Record<string, string>;
  people: Person[];
  drafts: ReturnType<typeof useDrafts>;
  // What the reader scheduled in each thread, reading that again, and the page of all of it.
  later: { scheduled: WaitingAt; onScheduled: () => unknown; onSeeScheduled: () => void };
  placeOf: (id: string) => Conversation | null;
  onOpen: (conversation: Conversation) => void;
  actionsIn: (place: Conversation, change: (ts: string, how: (message: ShownMessage) => ShownMessage | null) => void) => MessageActions;
}) {
  const { t, names } = props;
  const [threads, setThreads] = useState<Followed[] | null>(null);
  const [more, setMore] = useState("");
  const [why, setWhy] = useState("");
  const outgoing = useOutgoing(props.me);
  // The threads opened whole, by their key: kept so as they are read anew.
  const whole = useRef(new Map<string, ShownMessage[]>());
  const shown = useCallback((raw: RawMessage) => shownOf(raw, names), [names]);
  const take = (raw: Raw): Followed => ({
    channel: raw.root_msg.channel, root: shown(raw.root_msg), replies: (raw.latest_replies ?? []).map(shown),
    unread: raw.unread_count, read: raw.last_read, waited: raw.unread_count > 0,
  });
  const load = async (after = ""): Promise<void> => {
    const answer = await callMethod("subscriptions.thread.getView", after ? { current_ts: after } : {});
    if (!answer.ok) return setWhy(answer.error);
    const page = (list<Raw>(answer, "threads") ?? []).map(take);
    const next = answer.has_more ? String(answer.max_ts) : "";
    setWhy("");
    const held = new Set((threadsNow.current ?? []).map(keyOf));
    // Threads read since are given again among the rest: a page of them alone is gone past.
    if (after && next && page.every((one) => held.has(keyOf(one)))) return load(next);
    // Read anew at its start, what was read past the first page stays, and
    // where reading on goes on from.
    const kept = !after && held.size > page.length;
    if (!kept) setMore(next);
    setThreads((now) => {
      const fresh = new Map(page.map((one) => [keyOf(one), one]));
      // The page holds every unread one, then those last replied in after its last.
      const end = page.at(-1);
      const reaches = (one: Followed) => !after && (!next || (end !== undefined && !end.unread && latestOf(one) >= latestOf(end)));
      const old = (now ?? []).flatMap((was) => {
        const one = fresh.get(keyOf(was));
        // Not followed any more, or deleted.
        if (!one) return reaches(was) ? [] : [was];
        const first = Number(one.replies[0]?.ts ?? 0);
        const older = was.replies.filter((reply) => !one.replies.some((same) => same.ts === reply.ts) && Number(reply.ts) < first);
        // What was unread as the page opened stays under its line while it is read.
        return [{ ...one, read: was.read, waited: was.waited, replies: was.replies.length > one.replies.length ? [...older, ...one.replies] : one.replies }];
      });
      const come = page.filter((one) => !held.has(keyOf(one)));
      return after || !now ? [...old, ...come] : [...come.filter((one) => one.waited), ...inLots(old, come.filter((one) => !one.waited))];
    });
  };
  const compact = useCompact();
  const threadsNow = useRef(threads);
  threadsNow.current = threads;
  useEffect(() => void load(), [names]);
  // Something in one of them, or a thread newly followed: read anew, once for
  // what comes together.
  const due = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => () => clearTimeout(due.current), []);
  useLive((event) => {
    const inThread = event.type === "message" && (event.thread_ts || (event.message as RawMessage | undefined)?.thread_ts || event.subtype === "message_deleted");
    if (!inThread && !["reaction_added", "reaction_removed", "thread_subscribed"].includes(event.type) && !unheard(event, /^(message|reaction_|thread_)/)) return;
    clearTimeout(due.current);
    due.current = setTimeout(() => void load(), 250);
  });
  const now = useMinute();
  if (!threads) return <div className="m-threads" aria-busy={!why}>{why && <ReadFailed t={t} why={why} words={t("threadsFailed")} onRetry={() => void load()} />}</div>;
  // A reply the server took, in its thread until the threads are read anew.
  const replied = (key: string) => (raw: RawMessage) =>
    setThreads((now) =>
      (now ?? []).map((one) =>
        keyOf(one) !== key || one.replies.some((reply) => reply.ts === raw.ts) ? one : { ...one, root: { ...one.root, replyCount: (one.root.replyCount ?? 0) + 1 }, replies: [...one.replies, shown(raw)] },
      ),
    );
  const changeIn = (key: string) => (ts: string, how: (message: ShownMessage) => ShownMessage | null) =>
    setThreads((now) =>
      (now ?? []).flatMap((one) => {
        if (keyOf(one) !== key) return [one];
        const root = one.root.ts === ts ? how(one.root) : one.root;
        if (!root) return [];
        return [{ ...one, root, replies: one.replies.flatMap((reply) => (reply.ts === ts ? [how(reply)].filter((next): next is ShownMessage => next !== null) : [reply])) }];
      }),
    );
  return (
    <div className="m-threads">
      <div className="m-header"><h1>{t("threads")}</h1></div>
      <div className={compact ? "m-threads-list m-compact-theme" : "m-threads-list"}>
        {threads.length === 0 && (
          <div className="m-threads-none">
            <I.Thread size={40} />
            <h2>{t("threadsNone")}</h2>
            <p>{t("threadsNoneHelp")}</p>
          </div>
        )}
        {threads.map((one, at) => {
          const place = props.placeOf(one.channel);
          if (!place) return null;
          const key = keyOf(one);
          return (
            <Fragment key={key}>
            {!one.waited && threads[at - 1]?.waited && <div className="m-threads-read" role="separator"><span>{t("threadsRead")}</span></div>}
            <OneThread
              {...props}
              now={now}
              one={one}
              place={place}
              whole={Boolean(whole.current.get(key))}
              actions={props.actionsIn(place, changeIn(key))}
              outgoing={outgoing}
              onReplied={replied(key)}
              onWhole={async () => {
                const read = await readThread(one.channel, one.root.ts, shown);
                if (!read.thread) return;
                whole.current.set(key, read.thread.replies);
                setThreads((now) => (now ?? []).map((each) => (keyOf(each) === key ? { ...each, replies: read.thread!.replies } : each)));
              }}
            />
            </Fragment>
          );
        })}
        {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
        {more && <button type="button" className="m-outline m-threads-more" onClick={() => void load(more)}>{t("threadsMore")}</button>}
      </div>
    </div>
  );
}

function OneThread(props: {
  t: Words;
  language: string;
  me: Person;
  names: Record<string, string>;
  people: Person[];
  drafts: ReturnType<typeof useDrafts>;
  // What the reader scheduled in each thread, reading that again, and the page of all of it.
  later: { scheduled: WaitingAt; onScheduled: () => unknown; onSeeScheduled: () => void };
  onOpen: (conversation: Conversation) => void;
  one: Followed;
  place: Conversation;
  now: Date;
  whole: boolean;
  actions: MessageActions;
  outgoing: ReturnType<typeof useOutgoing>;
  onReplied: (raw: RawMessage) => void;
  onWhole: () => void;
}) {
  const { t, language, names, one, place, actions, me } = props;
  const end = useRef<HTMLDivElement>(null);
  const front = useInFront();
  const [tries, setTries] = useState(0);
  const last = one.replies.at(-1)?.ts ?? "";
  // What comes while its end is before the reader stands under no line.
  const inView = useRef(false);
  const looked = useRef({ last, read: 0 });
  if (looked.current.last !== last) looked.current = { last, read: inView.current && front && !one.waited ? Number(last) : looked.current.read };
  // Read as its last reply comes before the reader.
  useEffect(() => {
    const box = end.current;
    if (!box || !front || !last) return;
    let marked = one.unread === 0;
    const look = new IntersectionObserver(([seen]) => {
      inView.current = Boolean(seen?.isIntersecting);
      if (!inView.current || marked) return;
      marked = true;
      void callMethod("subscriptions.thread.mark", { channel: one.channel, thread_ts: one.root.ts, ts: last }).then((answer) => {
        // Not noted: tried again as it is next before the reader.
        if (!answer.ok) setTimeout(() => setTries((now) => now + 1), 5000);
      });
    });
    look.observe(box);
    return () => look.disconnect();
  }, [front, last, one.unread, tries]);
  const wrote = [...new Set([one.root.user, ...(one.root.replyUsers ?? [])])];
  // The others in the order they wrote, the reader after them.
  const ids = [...wrote.filter((id) => id !== me.id), ...wrote.filter((id) => id === me.id)];
  // "나만" is said of a thread the reader alone wrote in; one they hid is unnamed (hidePeople.tsx).
  const named = useNamed(t, language, me.id);
  const who = ids.every((id) => id === me.id) ? [t("threadsOnlyMe")] : ids.map((id) => (id === me.id ? t("youWord") : named.covered(id) ? t("hiddenPerson") : (names[id] ?? ""))).filter(Boolean);
  const hidden = Math.max(0, (one.root.replyCount ?? 0) - one.replies.length);
  const inside = { ...actions, onThread: undefined };
  const firstUnread = one.replies.find((reply) => Number(reply.ts) > Math.max(Number(one.read), looked.current.read) && reply.user !== me.id)?.ts;
  const place_ = `${one.channel}|${one.root.ts}`;
  const sentAt = (ts: string) => threadTime(t, language, when(ts), props.now);
  return (
    <section className="m-threads-one" aria-label={named.conversation(place)}>
      <header>
        <button type="button" data-leads onClick={() => props.onOpen(place)}>{place.kind === "channel" ? <span className="m-channel-named"><MarkOf id={place.id} size={15} />{place.name}</span> : named.conversation(place)}</button>
        <small className="m-dim">{namesTogether(who)}</small>
      </header>
      <div className="m-threads-card">
        <Message t={t} language={language} message={one.root} follows={false} actions={inside} names={names} sent={sentAt(one.root.ts)} />
        {hidden > 0 && <button type="button" className="m-threads-rest" onClick={props.onWhole}>{t("threadsRest", { count: hidden })}</button>}
        {withWaiting(one.replies, props.outgoing.waiting.filter((sent) => sent.channel === one.channel && sent.thread === one.root.ts)).map((reply) => (
          <div key={rowKey(reply)}>
            {reply.ts === firstUnread && <div className="m-new-line" role="separator"><span>{t("newItems")}</span></div>}
            <Message t={t} language={language} message={reply} follows={false} actions={inside} names={names} sent={sentAt(reply.ts)} />
          </div>
        ))}
        <div ref={end} />
        <Composer
          t={t} language={language}
          current={place}
          people={props.people}
          thread
          placeholder={t("threadsReply")}
          draft={props.drafts.drafts[place_]?.blocks}
          draftFiles={props.drafts.drafts[place_]?.files}
          draftsKnown={props.drafts.known}
          place={place_}
          names={names}
          onDraft={(text, blocks, files) => props.drafts.save(one.channel, one.root.ts, text, blocks, false, files)}
          onSend={async (text, also, blocks) =>
            whyNotSent(await props.outgoing.send({ channel: one.channel, thread: one.root.ts, broadcast: Boolean(also) }, text, blocks, (answer) => props.onReplied(answer.message as RawMessage)))
          }
          onSendFiles={(text, blocks, files, shown, also) => sendFiles(one.channel, one.root.ts, text, blocks, files, shown, also)}
          onSchedule={async (said, at) => {
            const answer = await scheduleAt({ channel: one.channel, thread: one.root.ts, broadcast: said.broadcast }, said, at);
            void props.later.onScheduled();
            return failure(answer);
          }}
          scheduled={props.later.scheduled[place_]} onSeeScheduled={props.later.onSeeScheduled}
        />
      </div>
    </section>
  );
}

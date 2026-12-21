// The threads the reader follows, as Slack's Threads view: the one last
// replied in first, each with its first message, its latest replies — the
// unread ones under a line — and a box to reply in.
import { useCallback, useEffect, useRef, useState } from "react";

import { callMethod, list } from "./api";
import { Composer } from "./Composer";
import { ReadFailed, whyWords } from "./FailedLine";
import type { Conversation, Person } from "./Frame";
import { useNamed } from "./hidePeople";
import * as I from "./icons";
import { useLive } from "./liveBus";
import { Message, type MessageActions, type ShownMessage } from "./Message";
import { rowKey, useOutgoing, whyNotSent, withWaiting } from "./outgoing";
import { shownOf, type RawMessage } from "./raw";
import { useInFront } from "./seen";
import { sendFiles } from "./sendFiles";
import type { useDrafts } from "./useDrafts";
import { readThread } from "./useHistory";
import { joined } from "./useRead";
import type { Words } from "./words";
import "./threads.css";

type Raw = { root_msg: RawMessage & { channel: string }; latest_replies: RawMessage[] | null; unread_count: number; last_read: string };
type Followed = { channel: string; root: ShownMessage; replies: ShownMessage[]; unread: number; read: string };

const keyOf = (one: Followed) => `${one.channel}|${one.root.ts}`;

export function ThreadsPage(props: {
  t: Words;
  language: string;
  me: Person;
  names: Record<string, string>;
  people: Person[];
  drafts: ReturnType<typeof useDrafts>;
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
  const take = (raw: Raw): Followed => ({ channel: raw.root_msg.channel, root: shown(raw.root_msg), replies: (raw.latest_replies ?? []).map(shown), unread: raw.unread_count, read: raw.last_read });
  const load = async (after = "") => {
    const answer = await callMethod("subscriptions.thread.getView", after ? { current_ts: after } : {});
    if (!answer.ok) return setWhy(answer.error);
    const page = (list<Raw>(answer, "threads") ?? []).map(take);
    setWhy("");
    // Read anew at its start, what was read past the first page stays, and
    // where reading on goes on from.
    const kept = !after && (threadsNow.current?.length ?? 0) > page.length;
    if (!kept) setMore(answer.has_more ? String(answer.max_ts) : "");
    setThreads((now) => {
      // What was unread as the page opened stays under its line while it is read.
      const before = new Map((now ?? []).map((one) => [keyOf(one), one]));
      const fresh = page.map((one) => {
        const was = before.get(keyOf(one));
        if (!was) return one;
        const first = Number(one.replies[0]?.ts ?? 0);
        const older = was.replies.filter((old) => !one.replies.some((reply) => reply.ts === old.ts) && Number(old.ts) < first);
        return { ...one, read: was.read, replies: was.replies.length > one.replies.length ? [...older, ...one.replies] : one.replies };
      });
      if (!after) return kept && now ? joined(now, fresh, keyOf) : fresh;
      return [...(now ?? []), ...fresh.filter((one) => !before.has(keyOf(one)))];
    });
  };
  const threadsNow = useRef(threads);
  threadsNow.current = threads;
  useEffect(() => void load(), [names]);
  // Something in one of them, or a thread newly followed: read anew, once for
  // what comes together.
  const due = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => () => clearTimeout(due.current), []);
  useLive((event) => {
    const inThread = event.type === "message" && (event.thread_ts || (event.message as RawMessage | undefined)?.thread_ts || event.subtype === "message_deleted");
    if (!inThread && !["reaction_added", "reaction_removed", "thread_subscribed", "hello"].includes(event.type)) return;
    clearTimeout(due.current);
    due.current = setTimeout(() => void load(), 250);
  });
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
      <div className="m-threads-list">
        {threads.length === 0 && (
          <div className="m-threads-none">
            <I.Thread size={40} />
            <h2>{t("threadsNone")}</h2>
            <p>{t("threadsNoneHelp")}</p>
          </div>
        )}
        {threads.map((one) => {
          const place = props.placeOf(one.channel);
          if (!place) return null;
          const key = keyOf(one);
          return (
            <OneThread
              key={key}
              {...props}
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
  onOpen: (conversation: Conversation) => void;
  one: Followed;
  place: Conversation;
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
  // Read as its last reply comes before the reader.
  useEffect(() => {
    const box = end.current;
    if (!box || !front || one.unread === 0 || !last) return;
    const look = new IntersectionObserver(([seen]) => {
      if (!seen?.isIntersecting) return;
      look.disconnect();
      void callMethod("subscriptions.thread.mark", { channel: one.channel, thread_ts: one.root.ts, ts: last }).then((answer) => {
        // Not noted: tried again as it is next before the reader.
        if (!answer.ok) setTimeout(() => setTries((now) => now + 1), 5000);
      });
    });
    look.observe(box);
    return () => look.disconnect();
  }, [front, last, one.unread, tries]);
  const ids = [...new Set([one.root.user, ...(one.root.replyUsers ?? [])])];
  // Slack says "나만" of a thread the reader alone wrote in; one they hid is unnamed (hidePeople.tsx).
  const named = useNamed(t, language, me.id);
  const who = ids.every((id) => id === me.id) ? [t("threadsOnlyMe")] : ids.map((id) => (id === me.id ? t("youWord") : named.covered(id) ? t("hiddenPerson") : (names[id] ?? ""))).filter(Boolean);
  const hidden = Math.max(0, (one.root.replyCount ?? 0) - one.replies.length);
  const inside = { ...actions, onThread: undefined };
  const firstUnread = one.replies.find((reply) => Number(reply.ts) > Number(one.read) && reply.user !== me.id)?.ts;
  const place_ = `${one.channel}|${one.root.ts}`;
  return (
    <section className="m-threads-one" aria-label={named.conversation(place)}>
      <header>
        <button type="button" data-leads onClick={() => props.onOpen(place)}>{place.kind === "channel" ? <><I.Hash size={15} /> {place.name}</> : named.conversation(place)}</button>
        <small className="m-dim">{new Intl.ListFormat(language, { type: "conjunction" }).format(who)}</small>
      </header>
      <div className="m-threads-card">
        <Message t={t} language={language} message={one.root} follows={false} actions={inside} names={names} />
        {hidden > 0 && <button type="button" className="m-threads-rest" onClick={props.onWhole}>{t("threadsRest", { count: hidden })}</button>}
        {withWaiting(one.replies, props.outgoing.waiting.filter((sent) => sent.channel === one.channel && sent.thread === one.root.ts)).map((reply) => (
          <div key={rowKey(reply)}>
            {reply.ts === firstUnread && <div className="m-new-line" role="separator"><span>{t("newItems")}</span></div>}
            <Message t={t} language={language} message={reply} follows={false} actions={inside} names={names} />
          </div>
        ))}
        <div ref={end} />
        <Composer
          t={t}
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
          onSendFiles={(text, blocks, files, shown) => sendFiles(one.channel, one.root.ts, text, blocks, files, shown)}
        />
      </div>
    </section>
  );
}

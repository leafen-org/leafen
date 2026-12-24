// A conversation with an app one talks with: each is a thread of its own in the
// app's direct message, with what the app offers to be asked, what it is at
// while it thinks, and those had before.
import { useContext, useEffect, useRef, useState } from "react";

import { callMethod, cursorOf, list } from "../api";
import { ReadEnd } from "../ReadEnd";
import { useRead } from "../useRead";
import { whyWords } from "../FailedLine";
import { useLive } from "../liveBus";
import type { AssistantStatusEvent, AssistantThread } from "../assistantWire.generated";
import type { Words } from "../words";
import { KitPlaceContext } from "./screen";
import type { AppInfo } from "./AppHome";
import { plain } from "./Words";

export type Assisted = { title?: string; prompts_title?: string; prompts?: { title: string; message: string }[] };

/** Which of an app's conversations is open: one picked, or a new one begun
 * as its place opens. */
export function useTalk(app: AppInfo | null, shown: boolean, channel: string, thread: string | undefined, onThread?: (ts: string) => void) {
  const place = useContext(KitPlaceContext);
  const id = app?.assistant ? app.id : "";
  const going = useRef(false);
  const begin = async () => {
    if (!id || going.current) return;
    going.current = true;
    const answer = await callMethod("apps.threads.start", { app_id: id, ...(cameFrom.current ? { context_channel_id: cameFrom.current } : {}) });
    going.current = false;
    if (answer.ok) onThread?.(String(answer.thread_ts));
    else place?.failed(answer.error);
  };
  // The conversation the reader was in before this one, which the app is
  // told of.
  const cameFrom = useRef("");
  const here = useRef("");
  if (here.current !== channel) {
    cameFrom.current = here.current;
    here.current = channel;
  }
  useEffect(() => {
    if (id && shown && !thread) void begin();
  }, [id, shown, Boolean(thread)]);
  return { begin };
}

/** The conversations had with an app, the latest first. */
export function TalkHistory({ t, language, app, onOpen }: { t: Words; language: string; app: AppInfo; onOpen: (ts: string) => void }) {
  // A page at a time, the rest read on as the list ends (ReadEnd).
  const read = useRead<AssistantThread>(app.id, async (cursor) => {
    const answer = await callMethod("apps.threads.list", { app_id: app.id, ...(cursor ? { cursor } : {}) });
    return answer.ok ? { items: list(answer, "threads") ?? [], next: cursorOf(answer) } : { why: answer.error };
  });
  if (!read.known && read.why) return <p className="m-kit-none" role="alert">{whyWords(t, read.why)}</p>;
  if (!read.known) return <p className="m-kit-none m-dim" role="status">{t("kitLoading")}</p>;
  if (read.items.length === 0 && !read.left) return <p className="m-kit-none m-dim">{t("talkNone", { name: app.name })}</p>;
  const when = new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" });
  return (
    <div className="m-talk-list">
      {read.items.map((one) => (
        <button key={one.thread_ts} type="button" onClick={() => onOpen(one.thread_ts)}>
          <strong>{plain(one.title) || t("talkUntitled")}</strong>
          <small className="m-dim">{when.format(new Date(Number(one.latest_reply) * 1000))}</small>
        </button>
      ))}
      <ReadEnd t={t} read={read} words={t("talkFailed")} />
    </div>
  );
}

/** What an app offers to be asked, until something is. */
export function TalkOffers({ t, talk, name, onAsk }: { t: Words; talk: Assisted; name: string; onAsk: (words: string) => void }) {
  if (!talk.prompts?.length) return null;
  return (
    <div className="m-talk-offers" role="group" aria-label={talk.prompts_title || t("talkOffers", { name })}>
      {talk.prompts_title && <p className="m-dim">{talk.prompts_title}</p>}
      {talk.prompts.map((prompt, at) => <button key={at} type="button" onClick={() => onAsk(prompt.message)}>{prompt.title}</button>)}
    </div>
  );
}

type Status = { user: string; words: string[]; until: number };

/** What the apps answering in a thread say they are at, until they write or
 * their time is up; several lines of it take turns. */
export function TalkStatus({ channel, thread, names }: { channel: string; thread: string; names: Record<string, string> }) {
  const [all, setAll] = useState<Status[]>([]);
  const [turn, setTurn] = useState(0);
  useEffect(() => setAll([]), [channel, thread]);
  useLive((event) => {
    if (event.type !== "assistant_status" || event.channel !== channel || event.thread_ts !== thread) return;
    const user = String(event.user);
    const loading = (event.loading_messages as AssistantStatusEvent["loading_messages"] | undefined) ?? [];
    const words = event.status ? (loading.length > 0 ? loading : [`${names[user] ?? ""} ${String(event.status)}`.trim()]) : [];
    setAll((now) => [...now.filter((one) => one.user !== user), ...(words.length > 0 ? [{ user, words, until: Number(event.expires) * 1000 }] : [])]);
  });
  useEffect(() => {
    if (all.length === 0) return;
    const tick = setInterval(() => {
      setTurn((now) => now + 1);
      setAll((now) => (now.some((one) => one.until < Date.now()) ? now.filter((one) => one.until >= Date.now()) : now));
    }, 2500);
    return () => clearInterval(tick);
  }, [all.length]);
  return (
    <div className="m-talk-status" role="status">
      {all.map((one) => <p key={one.user}>{one.words[turn % one.words.length]}</p>)}
    </div>
  );
}

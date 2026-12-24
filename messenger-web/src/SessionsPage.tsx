// Agents' sessions, a page in the conversation's place: the reader's own — the
// code channels they are in and the threads agents work in with them —, the
// latest first, and every public code channel of the workspace to look around.
// Found by words, and narrowed by who began one, its channel, its agent and
// its kind. A press opens one of the reader's in the split view, so the list
// stays, and one looked around for in the page's place; its ⋮ opens it there,
// copies its link and archives it.
import { useEffect, useRef, useState, type ReactNode } from "react";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { AT, ChannelWordsOf } from "./channelMark";
import { ArchiveAsk } from "./ArchiveAsk";
import { callMethod, list } from "./api";
import { channelNameNow } from "./channelNames";
import { CodeBoxMark, CodeStateLabel } from "./CodeStateMark";
import type { CodeState } from "./codeStates";
import { useCopied } from "./copy";
import { agoWords } from "./DeletedFiles";
import { whyWords } from "./FailedLine";
import type { Channel, Conversation, Group, Person } from "./Frame";
import * as I from "./icons";
import { broadcast, useLive } from "./liveBus";
import { conversationName } from "./Frame";
import { FilterPick, type Pickable } from "./FilterPick";
import { simpleNow } from "./oneAtATime";
import { leaveSplit, openInSplit } from "./splitView";
import { useMinute } from "./threadTime";
import { Avatar } from "./ui";
import { Under } from "./Under";
import type { Word, Words } from "./words";
import "./sessionsPage.css";

type Kind = "" | "code" | "thread";
type Listed = {
  channel: string; channel_type: string; is_private: boolean; is_member: boolean; thread_ts?: string;
  title: string; status: string; pr_status?: string; date_status_processing_expire?: number; is_archived?: boolean; origin_channel?: string;
  latest: string; initiator_user_id: string; agent_user_id: string; faces: string[]; num_people: number;
};
type Asked = { query: string; user: string; channel: string; agent: string; kind: Kind };

const KINDS: [Kind, Word][] = [["", "sessionsEvery"], ["code", "codeSection"], ["thread", "threads"]];
const none: Asked = { query: "", user: "", channel: "", agent: "", kind: "" };
// How soon after something changed in one the list is read again, and after the last letter typed, in milliseconds.
const READ_AGAIN = 1000, TYPED = 250;

const keyOf = (one: Listed) => `${one.channel}|${one.thread_ts ?? ""}`;
const stateOf = (one: Listed): CodeState => ({ session: one.status, until: one.date_status_processing_expire ?? 0, pr: one.pr_status ?? "", archived: Boolean(one.is_archived) });

export function SessionsPage(props: {
  t: Words;
  language: string;
  me: string;
  names: Record<string, string>;
  tab: "mine" | "browse";
  only?: "code" | "thread";
  sidebar: { channels: Channel[]; talks: Person[]; groups: Group[] };
  placeOf: (id: string) => Conversation | null;
  onOpen: (conversation: Conversation) => void;
  onTab: (tab: "mine" | "browse") => void;
}) {
  const { t, language, me, names, tab } = props;
  const [asked, setAsked] = useState<Asked>({ ...none, kind: props.only ?? "" });
  const [typed, setTyped] = useState("");
  const [found, setFound] = useState<{ rows: Listed[]; next: string; users: string[]; agents: string[] } | null>(null);
  const [why, setWhy] = useState("");
  const [archiving, setArchiving] = useState("");
  const { said, copy } = useCopied();
  const reading = useRef(0);
  const timer = useRef(0);
  const field = useRef<HTMLInputElement>(null);
  useMinute();
  const read = async (after = "", wanted = asked) => {
    const turn = ++reading.current;
    const { kind, ...rest } = wanted;
    const answer = await callMethod("agents.sessions.list", { ...rest, ...(tab === "browse" ? { browse: "true" } : { kind }), cursor: after });
    // An answer to what was asked for before isn't the list's.
    if (turn !== reading.current) return;
    if (!answer.ok) return setWhy(String(answer.error));
    setWhy("");
    const rows = list<Listed>(answer, "sessions") ?? [];
    const next = (answer.response_metadata as { next_cursor?: string } | undefined)?.next_cursor ?? "";
    setFound((now) => ({ rows: after && now ? [...now.rows, ...rows] : rows, next, users: (answer.users as string[]) ?? [], agents: (answer.agents as string[]) ?? [] }));
  };
  useEffect(() => {
    setFound(null);
    void read();
  }, [tab, asked]);
  useEffect(() => () => window.clearTimeout(timer.current), []);
  useEffect(() => {
    if (tab === "browse") field.current?.focus();
  }, [tab]);
  const soon = (run: () => void, wait: number) => {
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(run, wait);
  };
  const narrow = (change: Partial<Asked>) => setAsked((now) => ({ ...now, ...change }));
  const codes = props.sidebar.channels.filter((one) => one.agent);
  useLive((event) => {
    const channel = String(event.channel ?? "");
    const about = event.type === "agent_session" || event.type === "agent_channel_changed" || event.type === "channel_created" || /_(archive|unarchive|rename)$/.test(event.type)
      || (event.type === "message" && codes.some((one) => one.id === channel));
    if (about) soon(() => void read(), READ_AGAIN);
  });
  const person = (id: string): Pickable => ({ id, name: names[id] ?? id, mark: <Avatar id={id} name={names[id] ?? ""} size={20} /> });
  const places: Pickable[] = props.sidebar.channels.map((one) => ({ id: one.id, name: one.name, mark: one.agent ? <I.Code size={16} /> : one.isPrivate ? <I.Lock size={16} /> : <I.Hash size={16} /> }));
  const narrowed = Boolean(asked.query || asked.user || asked.channel || asked.agent || asked.kind);
  const open = (one: Listed) => {
    const place = props.placeOf(one.channel);
    if (one.thread_ts && (simpleNow() || !place)) return broadcast({ type: "open_message", channel: one.channel, ts: one.thread_ts, thread: one.thread_ts });
    if (!place) return;
    // One looked around for takes the page's place.
    if (simpleNow() || tab === "browse") return props.onOpen(place);
    openInSplit(one.thread_ts ? { kind: "thread", id: one.channel, ts: one.thread_ts } : { kind: "place", place });
  };
  const linkTo = (one: Listed) => `${linkOrigin()}/messenger/archives/${one.channel}${one.thread_ts ? `/p${one.thread_ts.replace(".", "")}?thread_ts=${one.thread_ts}` : ""}`;
  const row = (one: Listed) => (
    <SessionRow key={keyOf(one)} t={t} language={language} me={me} names={names} one={one} browse={tab === "browse"} place={props.placeOf(one.channel)}
      unread={!one.thread_ts && (codes.find((each) => each.id === one.channel)?.unread ?? 0) > 0}
      onOpen={() => open(one)}
      onMain={one.thread_ts ? undefined : () => {
        const place = props.placeOf(one.channel);
        if (!place) return;
        leaveSplit(one.channel);
        props.onOpen(place);
      }}
      onCopy={() => void copy("link", linkTo(one))}
      onArchive={one.thread_ts || !one.is_member || one.is_archived ? undefined : () => setArchiving(one.channel)} />
  );
  return (
    <div className="m-threads m-sessions">
      <div className="m-header m-sessions-head">
        <h1>{t("agentSessions")}</h1>
        <div className="m-header-end">
          <button type="button" className="m-green" onClick={() => broadcast({ type: "open_code_new" })}><I.Plus size={14} />{t("codeNew")}</button>
        </div>
      </div>
      <div className="m-tabs m-sessions-tabs" role="tablist">
        {(["mine", "browse"] as const).map((one) => (
          <button key={one} type="button" role="tab" aria-selected={tab === one} className="m-tab" onClick={() => (setAsked(none), setTyped(""), props.onTab(one))}>
            {t(one === "mine" ? "sessionsMine" : "sessionsBrowse")}
          </button>
        ))}
      </div>
      <div className="m-huddles-list m-sessions-list">
        <div className="m-sessions-top">
          {tab === "browse" && (
            <div className="m-sessions-about">
              <h2>{t("sessionsBrowseTitle")}</h2>
              <p>{t("sessionsBrowseAbout")}</p>
            </div>
          )}
          <label className="m-sessions-find">
            <I.Search size={18} />
            <input ref={field} value={typed} placeholder={t(tab === "browse" ? "sessionsFindCode" : "sessionsFind")}
              onChange={(event) => (setTyped(event.target.value), soon(() => narrow({ query: event.target.value.trim() }), TYPED))} />
          </label>
          <div className="m-sessions-filters">
            <FilterPick t={t} label={t("sessionsBy")} icon={<I.Person size={16} />} find={t("huddlesFindPerson")} options={(found?.users ?? []).filter(Boolean).map(person)} value={asked.user} onPick={(user) => narrow({ user })} />
            <FilterPick t={t} label={t("huddlesChannel")} icon={<I.Hash size={16} />} find={t("huddlesFindChannel")} options={places} value={asked.channel} onPick={(channel) => narrow({ channel })} />
            <FilterPick t={t} label={t("sessionsAgent")} icon={<I.Apps size={16} />} options={(found?.agents ?? []).filter(Boolean).map(person)} value={asked.agent} onPick={(agent) => narrow({ agent })} />
            {tab === "mine" && (
              <FilterPick t={t} label={t("sessionsKind")} options={KINDS.map(([id, word]) => ({ id, name: t(word) }))} value={asked.kind} onPick={(kind) => narrow({ kind: kind as Kind })} />
            )}
            {narrowed && <button type="button" className="m-marker-link" onClick={() => (setAsked(none), setTyped(""))}>{t("sessionsReset")}</button>}
          </div>
        </div>
        {tab === "mine" && found && found.rows.length > 0 && <h3>{t("sessionsRecent")}</h3>}
        {found && found.rows.length > 0 && <div className="m-sessions-rows" role="list" aria-label={t("agentSessions")}>{found.rows.map(row)}</div>}
        {found?.rows.length === 0 && (
          <div className="m-threads-none">
            <I.Code size={40} />
            <h2>{t(narrowed ? "searchNoOffer" : tab === "browse" ? "sessionsNoneThere" : "sessionsNone")}</h2>
            {!narrowed && <p>{t("sessionsNoneHelp")}</p>}
          </div>
        )}
        {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
        {found?.next && <button type="button" className="m-outline m-threads-more" onClick={() => void read(found.next)}>{t("more")}</button>}
      </div>
      {said && <p className="m-huddle-note" role="status">{t("linkCopied")}</p>}
      {archiving && <ArchiveAsk t={t} channel={archiving} onClose={() => setArchiving("")} onArchived={() => void read()} />}
    </div>
  );
}

function SessionRow(props: {
  t: Words; language: string; me: string; names: Record<string, string>; one: Listed; browse: boolean; place: Conversation | null; unread: boolean;
  onOpen: () => void; onMain?: () => void; onCopy: () => void; onArchive?: () => void;
}) {
  const { t, names, one, place } = props;
  const [open, setOpen] = useState(false);
  const at = Number(one.latest);
  const when = Date.now() / 1000 - at < 60 ? t("justNow") : agoWords(props.language, at);
  const who = names[one.initiator_user_id] ?? names[one.agent_user_id] ?? "";
  const origin = props.browse && one.origin_channel ? channelNameNow(one.origin_channel) : undefined;
  const about = one.thread_ts
    ? place?.kind === "channel" ? <ChannelWordsOf id={place.id} said={t("sessionThreadLine", { channel: AT, when })} name={place.name} /> : t("sessionTalkLine", { name: place ? conversationName(place) : "", when })
    : origin ? sentencePlaces({ origin: <span className="m-session-origin"><ChannelWordsOf id={one.origin_channel!} said={`#${AT}`} name={origin} /></span> }, (at) => t("sessionBrowseFrom", { who, when, count: one.num_people, ...at }))
      : props.browse ? t("sessionBrowseLine", { who, when, count: one.num_people }) : t("sessionCodeLine", { who, when });
  const line = (icon: ReactNode, words: string, run: () => void, danger = false) => (
    <button type="button" role="menuitem" className={danger ? "m-danger-item" : undefined} onClick={() => (setOpen(false), run())}>{icon}<span>{words}</span></button>
  );
  return (
    <div className={`m-session-row${props.unread || props.browse ? " m-unread" : ""}${one.is_archived ? " m-session-archived" : ""}`} role="listitem">
      <button type="button" className="m-session-open" onClick={props.onOpen}>
        {one.thread_ts ? (
          <span className="m-session-face"><Avatar id={one.agent_user_id} name={names[one.agent_user_id] ?? ""} size={36} /><span><I.Thread size={12} /></span></span>
        ) : <span className="m-code-card-icon"><CodeBoxMark state={props.browse ? stateOf(one) : undefined} /></span>}
        <span className="m-session-words">
          <span><strong><bdi>{one.title || t("sessionUntitled")}</bdi></strong>{one.thread_ts ? null : <CodeStateLabel t={t} state={stateOf(one)} sessions />}</span>
          <small>{about}</small>
        </span>
        <span className="m-code-card-people">{one.faces.slice(0, 3).map((id) => <Avatar key={id} id={id} name={names[id] ?? ""} size={24} />)}</span>
      </button>
      <span className="m-menu-holder">
        <button type="button" className="m-icon-button" aria-label={t("moreActions")} title={t("moreActions")} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}><I.Kebab size={20} /></button>
        {open && (
          <Under label={t("moreActions")} role="menu" onClose={() => setOpen(false)}>
            {props.onMain && line(<I.OpenInNew size={18} />, t("sessionOpenMain"), props.onMain)}
            {props.onMain && <div className="m-menu-line" role="separator" />}
            {line(<I.LinkIcon size={18} />, t(one.thread_ts ? "sessionCopyThread" : "sessionCopyChannel"), props.onCopy)}
            {props.onArchive && line(<I.Archive size={18} />, t("sessionArchive"), props.onArchive, true)}
          </Under>
        )}
      </span>
    </div>
  );
}

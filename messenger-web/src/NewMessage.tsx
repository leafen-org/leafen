// A new message: whom it goes to (people as chips, or a channel, offered by
// where the reader was lately), what their conversation already holds — a group's only when it is there — a name for a
// group (optional), and the box to write in. Sending opens, or makes, the
// direct message or the group direct message of those people, posts there and
// then names the group.
import { useCallback, useContext, useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent } from "react";
import { randomUUID } from "@leafen/shared-web/browserCrypto";
import { OutsideDM } from "./OutsideDM";

import { act } from "./act";
import { callMethod, failure } from "./api";
import { ChannelMark } from "./channelMark";
import { FRESH, stepped, type Chosen } from "./chosenRow";
import { Composer } from "./Composer";
import { ReadFailed } from "./FailedLine";
import { focusBox } from "./focusPlaces";
import { GroupWelcome } from "./GroupName";
import type { Channel, Conversation, Group, Person } from "./Frame";
import { useChipPick } from "./chipPick";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import type { MessageActions } from "./Message";
import { MessageList } from "./MessageList";
import { PresenceMark } from "./Presence";
import { readRecent } from "./QuickSearch";
import { shownOf, type RawMessage } from "./raw";
import { scheduleAt, type Said, type WaitingAt } from "./scheduled";
import { sendFiles, type SentFile } from "./sendFiles";
import { peopleNames } from "./sidebar";
import { Avatar, IconButton } from "./ui";
import { onLeaving } from "./leaving";
import { clearBox, type WaitingFile } from "./useAttachments";
import { useHistory } from "./useHistory";
import { PeopleContext } from "./usePeople";
import { useFrontline, useGuest } from "./guest";
import type { Words } from "./words";
import { sought } from "./nameMatch";
import { calledBy } from "./peopleNames";
import { noted } from "./namesSaid";
import "./newMessage.css";

const quiet: MessageActions = { me: "", onReact: () => undefined, onEdit: () => undefined, onDelete: () => undefined, onPin: () => undefined, onSave: () => undefined };

// The window's box among the others' (its files), and what was left in it
// with nobody chosen.
const PLACE = "new message";
let leftHere: { text: string; blocks: string; files: WaitingFile[] } | null = null;
onLeaving(() => leftHere === null);
const hasWords = (what: typeof leftHere) => what !== null && (what.text.trim() !== "" || what.files.length > 0);

// How many places are offered at a time; the rest are found by name.
const MOST_OFFERED = 50;
type Offered = { channel: Channel } | { group: Group } | { person: Person };
const idOf = (row: Offered) => ("channel" in row ? row.channel.id : "group" in row ? row.group.id : row.person.id);
const latestOf = (row: Offered) => ("channel" in row ? row.channel.latest : "group" in row ? row.group.latest : row.person.latest) ?? 0;

export function NewMessage(props: {
  t: Words;
  language: string;
  workspace: string;
  me: Person;
  people: Person[];
  channels: Channel[];
  groups: Group[];
  names: Record<string, string>;
  onOpen: (conversation: Conversation) => void;
  // Which asking for it this is: each comes to its field, with what it offers.
  asked: object;
  // Closing it, where it stands beside the direct messages' list: its ✕, and Esc with its list closed.
  onClose?: () => void;
  onSent: (conversation: Conversation) => void;
  onSendIn: (conversation: Conversation, text: string, blocks?: string) => void;
  // What the reader has waiting to be sent in each conversation, reading that again, and the page of all of it.
  later: { scheduled: WaitingAt; onScheduled: () => unknown; onSeeScheduled: () => void };
  // Words left here unsent, kept as a draft where they were going.
  saveDraft: (channel: string, thread: string, text: string, blocks: string, files: WaitingFile[]) => Promise<boolean>;
}) {
  const { t, language, names } = props;
  // What was written to nobody yet is here again as the window opens.
  const [left] = useState(() => leftHere);
  const [chosen, setChosen] = useState<Person[]>([]);
  const [groupName, setGroupName] = useState("");
  const [query, setQuery] = useState("");
  const [listing, setListing] = useState(true);
  const [chosenRow, setChosenRow] = useState<Chosen>(FRESH);
  const lit = (index: number) => () => setChosenRow((now) => (now.at === index && now.lit ? now : { at: index, lit: true }));
  // The conversation shown below, read the one way a conversation is read
  // (newest page, then older ones scrolling up; its beginning only at its
  // first message).
  const [previewID, setPreviewID] = useState<string | null>(null);
  const previewRef = useRef<string | null>(null);
  const shown = useCallback((raw: RawMessage) => shownOf(raw, names), [names]);
  const preview = useHistory(
    shown,
    useCallback(() => previewRef.current ?? undefined, []),
  );

  const { wanted, sign } = sought(query);
  const profiles = useContext(PeopleContext);
  // Matched by name, or by their whole email.
  const people = sign === "#" ? [] : props.people.filter((person) =>
    calledBy(person, wanted) || (profiles.users[person.id]?.profile?.email ?? "").toLowerCase() === wanted);
  const channels = chosen.length > 0 || sign === "@" ? [] : props.channels.filter((channel) => !wanted || channel.name.toLowerCase().includes(wanted));
  const groups = chosen.length > 0 || sign === "@" ? [] : props.groups.filter((group) => !group.hidden && (!wanted || (group.name || peopleNames(group.people)).toLowerCase().includes(wanted)));
  // Where the reader was last first, then where something was said last.
  const [lately] = useState(() => readRecent().flatMap((one) => (one.kind === "conversation" ? [one.id] : [])));
  const when = (row: Offered) => (lately.includes(idOf(row)) ? lately.indexOf(idOf(row)) : lately.length);
  const rows = [...people.map((person): Offered => ({ person })), ...groups.map((group): Offered => ({ group })), ...channels.map((channel): Offered => ({ channel }))]
    // Of those found by name, a group comes after its people.
    .sort((a, b) => (wanted ? Number("group" in a) - Number("group" in b) : 0) || when(a) - when(b) || latestOf(b) - latestOf(a)).slice(0, MOST_OFFERED);
  // An email no one here has: someone of another organization, asked to
  // direct messages, or a coworker, invited to the workspace.
  const email = rows.length === 0 && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(query.trim()) ? query.trim() : "";
  const [outsider, setOutsider] = useState("");
  // Someone with it found — here, or of a connected organization who lets
  // people find them by email — comes first.
  // One who has it nowhere is no one found; a look that failed is said, with
  // a try again, where who has it would be.
  const [byEmail, setByEmail] = useState<{ email: string; person?: Person; why?: string } | null>(null);
  const [lookAgain, setLookAgain] = useState(0);
  // Typed, it is looked for once typing pauses; asked again, at once.
  const atOnce = useRef(false);
  useEffect(() => {
    if (!email) return;
    let alive = true;
    const wait = atOnce.current ? 0 : 400;
    atOnce.current = false;
    const timer = window.setTimeout(() => void callMethod("users.lookupByEmail", { email }).then((answer) => {
      if (!alive) return;
      if (!answer.ok) return setByEmail(answer.error === "users_not_found" ? null : { email, why: answer.error });
      const user = answer.user;
      setByEmail({ email, person: { id: user.id, name: user.profile?.display_name || user.real_name || user.name || email } });
    }), wait);
    return () => {
      alive = false;
      window.clearTimeout(timer);
    };
  }, [email, lookAgain]);
  const foundByEmail = byEmail && byEmail.email === email ? byEmail.person ?? null : null;
  const lookFailed = byEmail && byEmail.email === email ? byEmail.why ?? "" : "";
  // A guest neither invites nor starts a conversation with another organization, a frontline member no conversation
  // across either (guest.ts).
  const guest = useGuest();
  const frontline = useFrontline();
  const emailRows = foundByEmail
    ? [() => choose({ person: foundByEmail })]
    : guest || frontline ? [] : [() => setOutsider(email), () => broadcast({ type: "open_invite", emails: email })];

  // Their conversation so far, shown below: one person's, or the group's when
  // it is there (asked without making it).
  const only = chosen.length === 1 ? chosen[0] : null;
  const chosenKey = chosen.map((person) => person.id).join(",");
  // Why their conversation couldn't be asked about ("" for nothing wrong),
  // said where it would be, with a try again.
  const [previewFailed, setPreviewFailed] = useState("");
  const [askAgain, setAskAgain] = useState(0);
  useEffect(() => {
    previewRef.current = null;
    setPreviewID(null);
    setPreviewFailed("");
    if (!chosenKey) return;
    let alive = true;
    void callMethod("conversations.open", { users: chosenKey, ...(chosen.length > 1 ? { prevent_creation: "true" } : {}) }).then((opened) => {
      if (!alive) return;
      if (!opened.ok) return setPreviewFailed(opened.error);
      // A group not there yet has nothing to show but its welcome.
      const id = opened.channel?.id;
      if (!id) return;
      previewRef.current = id;
      setPreviewID(id);
      void preview.first(id);
    });
    return () => {
      alive = false;
    };
  }, [chosenKey, askAgain]);

  function choose(row: Offered) {
    // A conversation there already opens, its box written in next.
    if ("channel" in row) return (props.onOpen({ kind: "channel", id: row.channel.id, name: row.channel.name, members: 0 }), focusBox());
    if ("group" in row) return (props.onOpen({ kind: "group", id: row.group.id, people: row.group.people, name: row.group.name }), focusBox());
    setChosen((now) => (now.some((person) => person.id === row.person.id) ? now : [...now, row.person]));
    setQuery("");
    setChosenRow(FRESH);
  }

  // The field's keys: ↑↓ through what it offers, Enter — or Tab, on to what is written next — picks it.
  const offers = listing && (email ? emailRows.length : query || chosen.length === 0 ? rows.length : 0);
  const pickRow = () => (rows.length ? choose(rows[Math.min(chosenRow.at, rows.length - 1)]!) : emailRows[Math.min(chosenRow.at, emailRows.length - 1)]?.());
  const chips = useChipPick(chosen.length, (at) => setChosen((now) => now.filter((_, other) => other !== at)));
  const onKey = (event: KeyboardEvent<HTMLInputElement>) => {
    if (chips.keys(event) || event.nativeEvent.isComposing || event.keyCode === 229) return;
    const plain = !event.shiftKey && !event.metaKey && !event.ctrlKey && !event.altKey;
    if (event.key === "ArrowDown" && offers) setChosenRow((now) => stepped(now, 1, offers));
    else if (event.key === "ArrowUp" && offers) setChosenRow((now) => stepped(now, -1, offers));
    else if ((event.key === "Enter" || (event.key === "Tab" && plain)) && offers) (pickRow(), setListing(false));
    else if (event.key === "Tab" && plain && chosen.length > 0) event.currentTarget.closest(".m-compose")?.querySelector<HTMLElement>(".m-editor")?.focus();
    else if (event.key === "Escape" && offers) setListing(false);
    else if (event.key === "Escape" && props.onClose) props.onClose();
    else return;
    event.preventDefault();
  };
  const field = useRef<HTMLInputElement>(null);
  useEffect(() => (setListing(true), field.current?.focus()), [props.asked]);
  // The line chosen by the arrows stays in sight.
  const list = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (chosenRow.lit) list.current?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: "nearest" });
  }, [chosenRow]);

  // Words written here are kept as they are left: as the draft of whom they
  // were going to, or here for the next time while that is nobody yet —
  // those of a send that failed after the window was gone, too.
  const written = useRef<{ text: string; blocks: string; files: WaitingFile[] } | null>(left);
  const going = useRef({ chosen, gone: false, sent: false });
  going.current.chosen = chosen;
  const keepLeft = useRef(async () => true);
  keepLeft.current = async () => {
    const what = written.current;
    leftHere = null;
    if (going.current.sent || !what || !hasWords(what)) return true;
    written.current = null;
    const users = going.current.chosen.map((person) => person.id).join(",");
    const opened = users ? await callMethod("conversations.open", { users }) : null;
    const id = opened?.ok ? opened.channel?.id : undefined;
    const kept = id ? await props.saveDraft(id, "", what.text, what.blocks, what.files) : false;
    if (kept) clearBox(PLACE);
    else leftHere = what;
    return kept;
  };
  useEffect(() => {
    going.current.gone = false;
    const off = onLeaving(() => keepLeft.current(), () => going.current.sent || !hasWords(written.current));
    return () => {
      off();
      going.current.gone = true;
      // After the box itself has handed over its last words.
      window.setTimeout(() => void keepLeft.current(), 0);
    };
  }, []);

  async function send(text: string, blocks?: string, files: SentFile[] = []): Promise<string | null> {
    if (chosen.length === 0) return "no_recipient";
    // Its conversation known already, the reader is in it at once, the message there (outgoing.ts).
    const known = previewRef.current;
    if (known && files.length === 0 && !(chosen.length > 1 && groupName.trim())) {
      going.current.sent = true;
      props.onSendIn(chosen.length === 1 ? { kind: "dm", id: known, person: chosen[0] } : { kind: "group", id: known, people: chosen }, text, blocks);
      return null;
    }
    const { id, why: shut } = await opened();
    if (!id) return shut;
    if (files.length > 0) {
      const why = await sendFiles(id, undefined, text, blocks, files);
      if (why) return why;
    } else {
      const posted = await callMethod("chat.postMessage", { channel: id, text, ...(blocks ? { blocks } : {}), client_msg_id: randomUUID() });
      if (!posted.ok) return posted.error;
    }
    return await went(id);
  }

  // The conversation with them, there already or begun.
  async function opened(): Promise<{ id: string; why: string }> {
    const answer = await callMethod("conversations.open", { users: chosen.map((person) => person.id).join(",") });
    const id = answer.ok ? answer.channel?.id ?? "" : "";
    return { id, why: id ? "" : answer.ok ? "channel_not_found" : answer.error };
  }

  // Sent, now or later, the reader is in the conversation, named as it was here.
  async function went(id: string): Promise<null> {
    going.current.sent = true;
    const name = chosen.length > 1 ? groupName.trim() : "";
    if (name) await act("conversations.rename", { channel: id, name });
    props.onSent(chosen.length === 1 ? { kind: "dm", id, person: chosen[0] } : { kind: "group", id, people: chosen, name: name || undefined });
    return null;
  }

  async function schedule(said: Said, at: Date): Promise<string | null> {
    if (chosen.length === 0) return "no_recipient";
    const { id, why: shut } = await opened();
    if (!id) return shut;
    const why = failure(await scheduleAt({ channel: id }, said, at));
    if (why) return why;
    void props.later.onScheduled();
    return await went(id);
  }

  const rowClass = (index: number) => (index === chosenRow.at && chosenRow.lit ? "m-suggest-row m-suggest-lit" : "m-suggest-row");
  const enter = (index: number) => index === chosenRow.at && !chosenRow.lit && <span className="m-suggest-enter">{t("enterKey")}</span>;
  const welcome = only ? (
    <div className="m-welcome m-dm-welcome">
      <Avatar name={only.name} size={72} id={only.id} />
      <h2>{only.name}</h2>
      <p>{t("dmIntro", { name: `@${only.name}` })}</p>
      <button type="button" className="m-outline" onClick={() => profiles.open?.(only.id)}>{t("viewProfile")}</button>
    </div>
  ) : (
    <GroupWelcome t={t} language={language} people={chosen} />
  );
  const target: Conversation | null =
    chosen.length === 0 ? null : chosen.length === 1
        ? { kind: "dm", id: previewID ?? "", person: chosen[0] }
        : // A group there already reads by its people in name order, as its own screen does.
          { kind: "group", id: previewID ?? "", people: previewID ? [...chosen].sort((a, b) => a.name.localeCompare(b.name, language)) : chosen };

  return (
    <div className="m-compose">
      <div className="m-header">
        <span className="m-title">{t("newMessage")}</span>
        {props.onClose && <span className="m-header-end"><IconButton label={t("close")} onClick={props.onClose}><I.Close size={18} /></IconButton></span>}
      </div>
      {/* The list is the field's: gone as the keys go on to the message, and back with them. */}
      <div className="m-to" onBlur={(event) => document.hasFocus() && !event.currentTarget.contains(event.relatedTarget) && setListing(false)}>
        <span className="m-to-label">{t("to")}</span>
        {chosen.map((person, index) => (
          <span key={person.id} className="m-chip" {...chips.chip(index)}>
            <Avatar name={person.name} size={20} id={person.id} />
            {person.name}
            <button
              type="button"
              aria-label={t("close")}
              onClick={() => setChosen((now) => now.filter((other) => other.id !== person.id))}
            >
              <I.Close size={14} />
            </button>
          </span>
        ))}
        <input
          ref={field}
          autoFocus
          value={query}
          placeholder={chosen.length === 0 ? t("toPlaceholder") : ""}
          onFocus={() => setListing(true)}
          onChange={(event) => {
            setQuery(event.target.value);
            setListing(true);
            setChosenRow(FRESH);
          }}
          onClick={() => setListing(true)}
          {...chips.words}
          onKeyDown={onKey}
        />
        {listing && email && (
          <div className="m-to-list" role="listbox">
            {foundByEmail ? (
              <button type="button" role="option" tabIndex={-1} aria-selected={chosenRow.at === 0} className={rowClass(0)} onMouseMove={lit(0)}
                onClick={() => choose({ person: foundByEmail })}>
                <Avatar name={foundByEmail.name} size={20} id={foundByEmail.id} />
                <strong>{foundByEmail.name}</strong>
                <span className="m-suggest-dim">{email}</span>
                {enter(0)}
              </button>
            ) : lookFailed ? (
              <ReadFailed t={t} why={lookFailed} words={t("emailLookupFailed", { email })} onRetry={() => ((atOnce.current = true), setLookAgain((now) => now + 1))} />
            ) : (
              <div className="m-suggest-head">{t("noMatchIn", { team: props.workspace, email })}</div>
            )}
            {!foundByEmail && !guest && ([
              { word: t("outsiderRow"), hint: t("outsiderRowHint"), icon: <I.LinkIcon size={18} /> },
              { word: t("coworkerRow"), hint: t("coworkerRowHint", { team: props.workspace }), icon: <I.PersonPlus size={18} /> },
            ]).map(({ word, hint, icon }, index) => {
              return (
              <button key={word} type="button" role="option" tabIndex={-1} aria-selected={index === chosenRow.at} className={`${rowClass(index)} m-suggest-two`}
                onMouseMove={lit(index)} onClick={() => emailRows[index]()}>
                {icon}
                <span><strong>{word}</strong><span className="m-suggest-dim">{hint}</span></span>
                {enter(index)}
              </button>
              );
            })}
          </div>
        )}
        {outsider && <OutsideDM t={t} email={outsider} onClose={() => (setOutsider(""), setQuery(""))} />}
        {listing && (query || chosen.length === 0) && rows.length > 0 && (
          <div className="m-to-list" role="listbox" ref={list}>
            {rows.map((row, index) => (
              <button key={idOf(row)} type="button" role="option" tabIndex={-1} aria-selected={index === chosenRow.at} className={rowClass(index)}
                onMouseDown={(event) => event.preventDefault()} onMouseMove={lit(index)} onClick={() => choose(row)}>
                {"channel" in row ? <ChannelMark locked={row.channel.isPrivate} size={16} />
                  : "group" in row ? <span className="m-group-avatar">{row.group.people.length}</span> : <Avatar name={row.person.name} size={20} id={row.person.id} />}
                <strong>{"channel" in row ? row.channel.name : "group" in row ? row.group.name || peopleNames(row.group.people) : row.person.name}</strong>
                {"person" in row && row.person.me && <span className="m-suggest-dim">{noted("", t("you"))}</span>}
                {"person" in row && !row.person.bot && <PresenceMark t={t} id={row.person.id} size={16} />}
                {enter(index)}
              </button>
            ))}
          </div>
        )}
      </div>
      {chosen.length > 1 && (
        <label className="m-to m-name-row">
          <span className="m-to-label">{t("nameLabel")}</span>
          <input value={groupName} maxLength={80} placeholder={t("namePlaceholder")} onChange={(event) => setGroupName(event.target.value)} />
        </label>
      )}
      {previewID ? (
        <MessageList
          t={t}
          language={language}
          channelName={only ? only.name : peopleNames(chosen)}
          welcome={welcome}
          messages={preview.messages}
          start={preview.start}
          failure={preview.failure}
          onOlder={preview.loadOlder}
          behind={preview.behind}
          onNewer={preview.loadNewer}
          actions={quiet}
          names={names}
          scrollKey={previewID}
        />
      ) : previewFailed ? (
        <div className="m-messages">
          {welcome}
          <ReadFailed t={t} why={previewFailed} words={t("readFailed")} onRetry={() => setAskAgain((now) => now + 1)} />
        </div>
      ) : chosen.length > 1 ? (
        <div className="m-messages">{welcome}</div>
      ) : (
        <div className="m-compose-empty">
          <h2>💡 {t("composeTitle")}</h2>
          <p>
            {t("composeHelp")} <span className="m-link-text">{t("composeInvite")}</span>
          </p>
        </div>
      )}
      <Composer
        t={t}
        language={language}
        current={target ?? { kind: "group", id: "", people: [] }}
        people={props.people}
        placeholder={target ? undefined : t("newMessagePlaceholder")}
        place={PLACE}
        draft={left?.blocks ? JSON.parse(left.blocks) : undefined}
        draftFiles={left?.files}
        names={names}
        onDraft={(text, blocks, files) => {
          written.current = { text, blocks, files };
          if (going.current.gone) void keepLeft.current();
        }}
        onSend={(text, _also, blocks) => send(text, blocks)}
        onSendFiles={(text, blocks, files) => send(text, blocks, files)}
        onSchedule={schedule}
        scheduled={previewID ? props.later.scheduled[`${previewID}|`] : undefined} onSeeScheduled={props.later.onSeeScheduled}
      />
    </div>
  );
}

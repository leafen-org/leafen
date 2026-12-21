// A new message, as Slack's: whom it goes to (people as chips, or a
// channel), what their conversation already holds — a group's only when
// it is there — a name for a group (optional), and the box to write in.
// Sending opens, or makes, the direct message or the group direct message
// of those people, posts there and then names the group.
import { useCallback, useContext, useEffect, useRef, useState } from "react";
import { OutsideDM } from "./OutsideDM";

import { act } from "./act";
import { callMethod } from "./api";
import { Composer } from "./Composer";
import { ReadFailed } from "./FailedLine";
import { GroupWelcome } from "./GroupName";
import type { Channel, Conversation, Person } from "./Frame";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import type { MessageActions } from "./Message";
import { MessageList } from "./MessageList";
import { shownOf, type RawMessage } from "./raw";
import { sendFiles, type SentFile } from "./sendFiles";
import { peopleNames } from "./sidebar";
import { Avatar } from "./ui";
import { onLeaving } from "./leaving";
import { clearBox, type WaitingFile } from "./useAttachments";
import { useHistory } from "./useHistory";
import { PeopleContext } from "./usePeople";
import { useFrontline, useGuest } from "./guest";
import type { Words } from "./words";
import { calledBy } from "./peopleNames";

const quiet: MessageActions = { me: "", onReact: () => undefined, onEdit: () => undefined, onDelete: () => undefined, onPin: () => undefined, onSave: () => undefined };

// The window's box among the others' (its files), and what was left in it
// with nobody chosen.
const PLACE = "new message";
let leftHere: { text: string; blocks: string; files: WaitingFile[] } | null = null;
onLeaving(() => leftHere === null);
const hasWords = (what: typeof leftHere) => what !== null && (what.text.trim() !== "" || what.files.length > 0);

// How many places are offered at a time; the rest are found by name.
const MOST_OFFERED = 50;

export function NewMessage(props: {
  t: Words;
  language: string;
  workspace: string;
  me: Person;
  people: Person[];
  channels: Channel[];
  names: Record<string, string>;
  onOpenChannel: (channel: Channel) => void;
  onSent: (conversation: Conversation) => void;
  onSendIn: (conversation: Conversation, text: string, blocks?: string) => void;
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
  const [highlighted, setHighlighted] = useState(0);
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

  const wanted = query.trim().toLowerCase();
  const profiles = useContext(PeopleContext);
  // Matched by name, or by their whole email.
  const people = props.people.filter((person) =>
    calledBy(person, wanted) || (profiles.users[person.id]?.profile?.email ?? "").toLowerCase() === wanted);
  const channels = chosen.length > 0 ? [] : props.channels.filter((channel) => !wanted || channel.name.toLowerCase().includes(wanted));
  const rows: ({ channel: Channel } | { person: Person })[] = [...channels.map((channel) => ({ channel })), ...people.map((person) => ({ person }))].slice(0, MOST_OFFERED);
  // An email no one here has: someone of another organization, asked to
  // direct messages, or a coworker, invited to the workspace (Slack's two).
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
      const user = answer.user as { id: string; name?: string; real_name?: string; profile?: { display_name?: string } };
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

  // Their conversation so far, as Slack shows it below: one person's, or
  // the group's when it is there (asked without making it).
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

  function choose(row: { channel: Channel } | { person: Person }) {
    if ("channel" in row) {
      props.onOpenChannel(row.channel);
      return;
    }
    setChosen((now) => (now.some((person) => person.id === row.person.id) ? now : [...now, row.person]));
    setQuery("");
    setHighlighted(0);
  }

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
    const opened = await callMethod("conversations.open", { users: chosen.map((person) => person.id).join(",") });
    const id = opened.ok ? opened.channel?.id : undefined;
    if (!id) return opened.ok ? "channel_not_found" : opened.error;
    if (files.length > 0) {
      const why = await sendFiles(id, undefined, text, blocks, files);
      if (why) return why;
    } else {
      const posted = await callMethod("chat.postMessage", { channel: id, text, ...(blocks ? { blocks } : {}), client_msg_id: crypto.randomUUID() });
      if (!posted.ok) return posted.error;
    }
    going.current.sent = true;
    const name = chosen.length > 1 ? groupName.trim() : "";
    if (name) await act("conversations.rename", { channel: id, name });
    props.onSent(chosen.length === 1 ? { kind: "dm", id, person: chosen[0] } : { kind: "group", id, people: chosen, name: name || undefined });
    return null;
  }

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
      </div>
      <div className="m-to">
        <span className="m-to-label">{t("to")}</span>
        {chosen.map((person) => (
          <span key={person.id} className="m-chip">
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
          autoFocus
          value={query}
          placeholder={chosen.length === 0 ? t("toPlaceholder") : ""}
          onFocus={() => setListing(true)}
          onChange={(event) => {
            setQuery(event.target.value);
            setListing(true);
            setHighlighted(0);
          }}
          onKeyDown={(event) => {
            if (event.key === "ArrowDown") setHighlighted((at) => Math.min(at + 1, email ? emailRows.length - 1 : rows.length - 1));
            else if (event.key === "ArrowUp") setHighlighted((at) => Math.max(at - 1, 0));
            else if (event.key === "Enter" && rows[highlighted]) choose(rows[highlighted]);
            else if (event.key === "Enter" && email) emailRows[Math.min(highlighted, emailRows.length - 1)]?.();
            else if (event.key === "Backspace" && !query && chosen.length > 0) setChosen((now) => now.slice(0, -1));
            else if (event.key === "Escape") setListing(false);
            else return;
            event.preventDefault();
          }}
        />
        {listing && email && (
          <div className="m-to-list" role="listbox">
            {foundByEmail ? (
              <button type="button" role="option" aria-selected={highlighted === 0} className="m-suggest-row" onMouseEnter={() => setHighlighted(0)}
                onClick={() => choose({ person: foundByEmail })}>
                <Avatar name={foundByEmail.name} size={20} id={foundByEmail.id} />
                <strong>{foundByEmail.name}</strong>
                <span className="m-suggest-dim">{email}</span>
                {highlighted === 0 && <span className="m-suggest-enter">{t("enterKey")}</span>}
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
              <button key={word} type="button" role="option" aria-selected={index === highlighted} className="m-suggest-row m-suggest-two"
                onMouseEnter={() => setHighlighted(index)} onClick={() => emailRows[index]()}>
                {icon}
                <span><strong>{word}</strong><span className="m-suggest-dim">{hint}</span></span>
                {index === highlighted && <span className="m-suggest-enter">{t("enterKey")}</span>}
              </button>
              );
            })}
          </div>
        )}
        {outsider && <OutsideDM t={t} email={outsider} onClose={() => (setOutsider(""), setQuery(""))} />}
        {listing && (query || chosen.length === 0) && rows.length > 0 && (
          <div className="m-to-list" role="listbox">
            {rows.map((row, index) => {
              const key = "channel" in row ? row.channel.id : row.person.id;
              return (
                <button
                  key={key}
                  type="button"
                  role="option"
                  aria-selected={index === highlighted}
                  className="m-suggest-row"
                  onMouseEnter={() => setHighlighted(index)}
                  onClick={() => choose(row)}
                >
                  {"channel" in row ? <I.Hash size={16} /> : <Avatar name={row.person.name} size={20} id={row.person.id} />}
                  <strong>{"channel" in row ? row.channel.name : row.person.name}</strong>
                  {"person" in row && row.person.me && <span className="m-suggest-dim">({t("you")})</span>}
                  {index === highlighted && <span className="m-suggest-enter">{t("enterKey")}</span>}
                </button>
              );
            })}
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
      />
    </div>
  );
}

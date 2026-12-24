// The dialog adding people to a channel: whom to add as chips in its field, the
// workspace's people not in it suggested below — as one types, those who match
// in a list over the window, or that nobody does; a public channel may take
// everyone of the workspace at once instead. Where people of other
// organizations may come, a band at its foot says so. In an organization of
// several workspaces a line says only its people can be added; right after a
// channel is made it carries a way to skip it for now.
import { copyText } from "@leafen/shared-web/copyText";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useEffect, useState, type KeyboardEvent, type ReactNode } from "react";

import { callMethod, type SlackAnswer } from "./api";
import { AT, ChannelWords, useChannelLocked } from "./channelMark";
import type { ConversationNamed } from "./conversationsWire.generated";
import { readEvery } from "./every";
import { broadcast } from "./liveBus";
import { Over } from "./Confirm";
import { ShareWhy } from "./ShareWhy";
import { useChipPick } from "./chipPick";
import * as I from "./icons";
import { Avatar } from "./ui";
import type { Words } from "./words";
import { calledBy } from "./peopleNames";
import type { UserObject } from "./usersWire.generated";
import { FIRST_CHOICES, OutsideSteps, type OutsideChoices, type OutsideStep } from "./OutsideSteps";

// How many are suggested at a time; the rest are found by name.
const MOST_SUGGESTED = 20;

export function AddPeople(props: {
  t: Words;
  channel: { id: string; name: string };
  people: { id: string; name: string }[];
  members: string[];
  // The workspaces whose people alone can be added, by name and by ID — the
  // channel's own, in an organization of several.
  org?: string;
  teams?: string[];
  // Its title instead of "Add people to #…", and a way on without adding.
  title?: ReactNode;
  // Adding them some other way than inviting them in (a direct message's
  // people make a group direct message with them).
  add?: (ids: string[]) => Promise<SlackAnswer>;
  // Its field's words, and a link to more under its suggestions (apps).
  placeholder?: string;
  more?: { words: string; run: () => void };
  onSkip?: () => void;
  // Everyone of the workspace at once instead of those named: how many they are, whether that is what is
  // chosen as it opens, and adding them, answered why it couldn't be done.
  everyone?: { count: number; chosen?: boolean; add: () => Promise<string> };
  onClose: () => void;
  onAdded: () => void;
  // A private channel warns first that those added read all of it, and
  // offers a new channel instead ("새 채널 생성").
  isPrivate?: boolean;
  // People of other organizations may be invited by their email (channels
  // shared between Leafen servers): each gets an invitation link, after the
  // windows that ask of them (OutsideSteps).
  outside?: boolean;
  // The workspace's name, and whoever invites, as those windows say them.
  workspace?: string;
  inviter?: string;
}) {
  const { t } = props;
  // A private channel is named with a lock (channelMark.tsx).
  const locked = useChannelLocked(props.channel.id, Boolean(props.isPrivate));
  // The people of the channel's workspaces, once read; null for anyone.
  const [placed, setPlaced] = useState<Set<string> | null>(null);
  const teams = props.teams?.join(",") ?? "";
  useEffect(() => {
    if (!teams) return;
    let alive = true;
    void Promise.all(teams.split(",").map((team) => readEvery<UserObject>("users.list", "members", { team_id: team }))).then((answers) => {
      if (!alive) return;
      const ids = new Set<string>();
      for (const answer of answers) if (answer.ok) for (const one of answer.items) ids.add(one.id);
      setPlaced(ids);
    });
    return () => {
      alive = false;
    };
  }, [teams]);
  const [warned, setWarned] = useState(!props.isPrivate || Boolean(props.onSkip || props.add));
  const [fresh, setFresh] = useState(false);
  const [chosen, setChosen] = useState<{ id: string; name: string }[]>([]);
  const [query, setQuery] = useState("");
  // Who matches is listed as one types, until Esc puts the list away.
  const [shut, setShut] = useState(false);
  const [all, setAll] = useState(Boolean(props.everyone?.chosen));
  const [why, setWhy] = useState("");
  // What came of each invitation to another organization: its link, that it
  // waits for an administrator, or why there is none.
  const [links, setLinks] = useState<{ email: string; url?: string; why?: string }[]>([]);
  // The channel they are added to: the new one, from when it is made.
  const [into, setInto] = useState(props.channel.id);
  const [going, setGoing] = useState(false);
  // The windows asking of those by email (0 for none), what they chose, and
  // why what they sent was refused.
  const [step, setStep] = useState<OutsideStep | 0>(0);
  const [choices, setChoices] = useState<OutsideChoices>(FIRST_CHOICES);
  const [stepWhy, setStepWhy] = useState("");
  const wanted = query.trim().toLowerCase();
  // An email no one here has is someone of another organization's.
  const outsider = props.outside && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(wanted) && !chosen.some((one) => one.id === `email:${wanted}`) ? wanted : "";
  const suggested = props.people.filter(
    (person) => !props.members.includes(person.id) && !chosen.some((one) => one.id === person.id) && calledBy(person, wanted) && (!placed || placed.has(person.id)),
  ).slice(0, MOST_SUGGESTED);
  const take = (person: { id: string; name: string }) => {
    setChosen((now) => [...now, person]);
    setQuery("");
  };
  const chips = useChipPick(chosen.length, (at) => setChosen((now) => now.filter((_, other) => other !== at)));
  // Enter takes who matches first; the chips by their keys.
  const onKey = (event: KeyboardEvent<HTMLInputElement>) => {
    if (chips.keys(event) || event.nativeEvent.isComposing) return;
    if (event.key === "Enter" && wanted && (suggested[0] || outsider)) {
      event.preventDefault();
      take(suggested[0] ?? { id: `email:${outsider}`, name: outsider });
    } else if (event.key === "Escape" && wanted && !shut) {
      event.preventDefault();
      setShut(true);
    }
  };
  // The new channel opens once it has come.
  const done = (channel = into) => {
    props.onAdded();
    if (channel !== props.channel.id) setTimeout(() => broadcast({ type: "open_message", channel }), 600);
  };
  // Those by email are asked of first; nothing is sent before the last
  // window's button.
  async function add() {
    if (going) return;
    if (all && props.everyone) {
      setGoing(true);
      const refused = await props.everyone.add();
      setGoing(false);
      return setWhy(refused);
    }
    if (chosen.length === 0) return;
    if (step === 0 && chosen.some((person) => person.id.startsWith("email:"))) return setStep(1);
    setGoing(true);
    setWhy("");
    setStepWhy("");
    const why = await addEach();
    setGoing(false);
    if (why) (step ? setStepWhy : setWhy)(why);
  }
  // The channel first — the new one, where that was chosen —, then everyone
  // to it: nobody added is let into the old one by another way. Whoever is
  // in leaves the field, so adding again asks nobody twice.
  async function addEach(): Promise<string> {
    const outside = chosen.filter((person) => person.id.startsWith("email:"));
    const inside = chosen.filter((person) => !outside.includes(person)).map((one) => one.id);
    const starts = fresh && into === props.channel.id;
    let channel = into;
    if (starts || inside.length > 0) {
      const answer = props.add ? await props.add(inside) : await callMethod(starts ? "conversations.startOver" : "conversations.invite", {
        channel,
        users: inside.join(","),
        // The old one is put away only where they can be invited to the new.
        ...(starts && outside.length > 0 && choices.org === "outside" ? { outside: "true" } : {}),
      });
      if (!answer.ok) return answer.error;
      if (starts) channel = (answer.channel as ConversationNamed).id;
      setInto(channel);
      setChosen(outside);
    }
    // Of this workspace, they are invited into it, and to this channel.
    if (outside.length > 0 && choices.org === "workspace") return inviteIn(outside.map((one) => one.name), channel);
    // Those of other organizations each get an invitation's link, with what
    // they may do in it and the note.
    const made: typeof links = [];
    for (const one of outside) {
      const invited = await callMethod("conversations.inviteShared", {
        channel, emails: one.name, external_limited: String(choices.limited), ...(choices.note.trim() ? { message: choices.note.trim() } : {}),
      });
      made.push(invited.ok ? { email: one.name, url: typeof invited.url === "string" ? invited.url : undefined } : { email: one.name, why: invited.error });
    }
    if (made.length === 0) done(channel);
    else if (made.length === 1 && made[0]!.why && !starts && inside.length === 0) return made[0]!.why;
    else setLinks(made);
    return "";
  }
  // Invitations to the workspace, as its own window sends them: those mailed
  // nothing are handed over there.
  async function inviteIn(emails: string[], channel: string): Promise<string> {
    const answer = await callMethod("users.invites.send", { emails: emails.join(","), message: choices.message.trim(), type: "member", channel_ids: channel });
    if (!answer.ok) return answer.error;
    const sent = answer.invites;
    const refused = sent.find((one) => !one.ok);
    if (refused) return refused.error ?? "";
    if (sent.some((one) => one.link)) broadcast({ type: "invite_links", links: sent.filter((one) => one.link) });
    done(channel);
    return "";
  }
  if (step && links.length === 0) {
    return (
      <OutsideSteps t={t} step={step} emails={chosen.filter((one) => one.id.startsWith("email:")).map((one) => one.name)} channel={props.channel.name}
        workspace={props.workspace ?? ""} inviter={props.inviter ?? ""} choices={choices} going={going} why={stepWhy}
        onChoose={(next) => setChoices((now) => ({ ...now, ...next }))} onStep={(next) => (setStepWhy(""), setStep(next))}
        onSend={() => void add()} onClose={props.onClose} />
    );
  }
  if (links.length > 0) {
    return (
      <Over onClose={() => done()}>
        <div className="m-modal m-edit-dialog" role="dialog" aria-label={t("connectLinksMade")} onClick={(event) => event.stopPropagation()}>
          <div className="m-dialog-head">
            <h2>{t(links.some((one) => one.url) ? "connectLinksMade" : "connectInvites")}</h2>
            <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => done()}><I.Close size={18} /></button>
          </div>
          {links.some((one) => one.url) && <p>{t("connectLinksBody")}</p>}
          {links.map((one) => (
            <div key={one.email} className="m-connect-link">
              <strong>{one.email}</strong>
              {one.url ? (
                <>
                  <div className="m-name-field"><input readOnly value={one.url} onFocus={(event) => event.target.select()} /></div>
                  <button type="button" className="m-plain" onClick={() => void copyText(one.url!)}>{t("copyLink")}</button>
                </>
              ) : one.why ? <ShareWhy t={t} why={one.why} /> : <p className="m-dim">{t("connectWaitsApproval")}</p>}
            </div>
          ))}
          <div className="m-modal-buttons"><button type="button" className="m-green" onClick={() => done()}>{t("done")}</button></div>
        </div>
      </Over>
    );
  }
  if (!warned) {
    const channel = props.channel.name;
    return (
      <Over onClose={props.onClose}>
        <div className="m-modal m-edit-dialog" role="dialog" aria-label={t("privateAddTitle")} onClick={(event) => event.stopPropagation()}>
          <div className="m-dialog-head">
            <h2>{t("privateAddTitle")}</h2>
            <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
          </div>
          <p>{t("privateAddBody", { channel })}</p>
          <label className="m-preferences-choice">
            <input type="radio" name="private-add" checked={!fresh} onChange={() => setFresh(false)} />
            <span><strong>{t("privateAddKeep", { channel })}</strong><br />{t("privateAddKeepSub")}</span>
          </label>
          <label className="m-preferences-choice">
            <input type="radio" name="private-add" checked={fresh} onChange={() => setFresh(true)} />
            <span><strong>{t("privateAddNew")}</strong><br />{t("privateAddNewSub")}</span>
          </label>
          <div className="m-modal-buttons">
            <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
            <button type="button" className="m-green" onClick={() => setWarned(true)}>{t("wfContinue")}</button>
          </div>
        </div>
      </Over>
    );
  }
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-edit-dialog m-add-people" role="dialog" aria-label={t("addPeople")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <div>
            <h2>{props.title ?? <ChannelWords said={t("addPeopleTitle", { channel: `#${AT}` })} name={props.channel.name} locked={locked} size={18} />}</h2>
            <p className="m-dialog-sub-small"><ChannelWords said={`# ${AT}`} name={props.channel.name} locked={locked} /></p>
          </div>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={18} />
          </button>
        </div>
        {props.org && <p className="m-add-only">{t("onlyAddFrom", { org: props.org })}</p>}
        {props.everyone && (
          <div className="m-add-who" role="radiogroup" aria-label={t("addPeople")}>
            <label className="m-choice">
              <input type="radio" name="add-who" checked={all} onChange={() => setAll(true)} />
              <span>{sentencePlaces({ workspace: <b>{props.workspace}</b> }, (at) => t("addEveryone", { count: props.everyone!.count, ...at }))}</span>
            </label>
            <label className="m-choice">
              <input type="radio" name="add-who" checked={!all} onChange={() => setAll(false)} />
              <span>{t("addSpecific")}</span>
            </label>
          </div>
        )}
        {!all && <div className="m-add-field">
          <div className="m-name-field m-chip-field">
            {chosen.map((one, index) => (
              <span key={one.id} className="m-chip" {...chips.chip(index)}>
                {one.id.startsWith("email:") ? <I.Send size={14} /> : <Avatar name={one.name} size={20} id={one.id} />}
                {one.name}
                <button type="button" aria-label={t("close")} onClick={() => setChosen((now) => now.filter((other) => other.id !== one.id))}>
                  <I.Close size={14} />
                </button>
              </span>
            ))}
            <input key={props.everyone ? "either" : "these"} autoFocus={!props.everyone} value={query} aria-label={t("addSpecific")} placeholder={chosen.length === 0 ? (props.placeholder ?? t("addPeopleExample")) : ""}
              onChange={(event) => (setQuery(event.target.value), setShut(false))} {...chips.words} onKeyDown={onKey} />
          </div>
          {wanted && !shut && (
            <div className="m-add-found" role="listbox" aria-label={t("suggestions")} onMouseDown={(event) => event.preventDefault()}>
              {suggested.map((person, at) => (
                <button key={person.id} type="button" role="option" aria-selected={at === 0} onClick={() => take(person)}>
                  <Avatar name={person.name} size={20} id={person.id} />
                  <strong>{person.name}</strong>
                  {at === 0 && <kbd>Enter</kbd>}
                </button>
              ))}
              {outsider && (
                <button type="button" role="option" aria-selected={suggested.length === 0} onClick={() => take({ id: `email:${outsider}`, name: outsider })}>
                  <I.Send size={16} />
                  {/* "{email} 초대", the address plain and the rest strong. */}
                  <span>{sentencePlaces({ email: outsider }, (at) => t("connectOutsideRow", at), (words) => <strong>{words}</strong>)}</span>
                  <kbd>Enter</kbd>
                </button>
              )}
              {suggested.length === 0 && !outsider && <p>{t(props.outside ? "addPeopleNoMatch" : "searchNoOffer")}</p>}
            </div>
          )}
        </div>}
        {!all && !wanted && suggested.length > 0 && <p className="m-field-label">{t("suggestions")}</p>}
        {/* Their list scrolls in itself: the field and the buttons stay in sight. */}
        {!all && !wanted && suggested.length > 0 && <div className="m-suggestions">{suggested.map((person) => (
          <div key={person.id} className="m-suggested">
            <Avatar name={person.name} size={20} id={person.id} />
            <strong>{person.name}</strong>
            <button type="button" className="m-icon-button" aria-label={t("add")} onClick={() => take(person)}>
              <I.Plus size={18} />
            </button>
          </div>
        ))}</div>}
        {!all && !wanted && chosen.some((one) => one.id.startsWith("email:")) && <p className="m-add-hint">{t("addPeopleByName")}</p>}
        {props.more && <button type="button" className="m-link-button m-add-more" onClick={props.more.run}>{props.more.words}</button>}
        {why && <ShareWhy t={t} why={why} />}
        <div className="m-modal-buttons">
          {props.onSkip && !all && chosen.length === 0 ? (
            <button type="button" className="m-plain" onClick={props.onSkip}>{t("skip")}</button>
          ) : (
            <button type="button" className="m-green" disabled={(!all && chosen.length === 0) || going} onClick={() => void add()}>{t("add")}</button>
          )}
        </div>
        {props.outside && (
          <div className="m-add-outside">
            <span aria-hidden="true">💡</span>
            <p><strong>{t("addOutsideAsk")}</strong> {t("addOutsideHow")}</p>
          </div>
        )}
      </div>
    </Over>
  );
}

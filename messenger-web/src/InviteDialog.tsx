// "사용자 초대", as Slack's window: by mail to some addresses, with words of
// one's own (a line put in as one starts writing, the letters left counted),
// as a member or a guest of some channels — those one is in suggested — and,
// a guest, until when; or by one's link (InviteLink.tsx). Closed with
// something written, it asks.
import { useEffect, useState } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { acted } from "./act";
import { callMethod } from "./api";
import { Confirm, Over } from "./Confirm";
import { EmailChips, splitAddresses } from "./EmailChips";
import { whyWords } from "./FailedLine";
import * as I from "./icons";
import { useGuest } from "./guest";
import { GuideLink } from "./guide";
import { LinkSettings, LinkTab, type Link } from "./InviteLink";
import { broadcast, useLive } from "./liveBus";
import { PeoplePicker } from "./PeoplePicker";
import { ReachLine } from "./ReachLine";
import type { RawChannel } from "./raw";
import { SelectField } from "./SelectField";
import { FromServerLink, ServerAccounts } from "./ServerAccounts";
import { picksIn } from "./sidebar";
import type { TeamInfo } from "./teamWire.generated";
import type { Word, Words } from "./words";

// As Slack's window offers them: a member, or a guest of the channels picked —
// one of a single channel unless let into more.
type Kind = "member" | "multi_channel_guest";
const KINDS: [Kind, Word, Word][] = [
  ["member", "roleMember", "roleMemberAbout"],
  ["multi_channel_guest", "roleGuest", "roleGuestAbout"],
];
// The most an inviter writes, as Slack's window counts it down.
const MOST_WORDS = 560;
// How long a guest stays one, as Slack's "만료 날짜 설정" offers it.
const GUEST_TIMES: [string, Word][] = [["", "guestNoLimit"], ["7", "guestDays7"], ["30", "guestDays30"], ["60", "guestDays60"], ["custom", "guestCustom"]];
// How many of one's channels are suggested.
const SUGGESTED = 3;
// An invitation made; its link, to hand over oneself, where the server mails
// nothing, or mails it without its link (mailed), having no public address.
export type Sent = { email: string; ok: boolean; error?: string; link?: string; mailed?: boolean; requested?: boolean };
type Place = { id: string; name: string; isPrivate?: boolean; latest?: number };

/** Opens as anything asks for it (open_invite) — for a guest, who invites
 * nobody (guest.ts), never. It invites into one workspace (place), so of the
 * reader's channels it offers those in that one. */
export function Invites(props: {
  t: Words; workspace: string; place: string; picks: Place[]; every: RawChannel[]; admin: boolean; domain?: string; say: (text: string) => void;
}) {
  // Open with nothing yet, or with the links of invitations sent again.
  const [open, setOpen] = useState<Sent[] | null>(null);
  const [emails, setEmails] = useState("");
  const guest = useGuest();
  useLive((event) => {
    if (event.type === "open_invite" && !guest) (setEmails(typeof event.emails === "string" ? event.emails : ""), setOpen([]));
    if (event.type === "invite_links") setOpen(event.links as Sent[]);
  });
  if (!open) return null;
  return <InviteDialog {...props} channels={picksIn(props.picks, props.every, props.place)} given={open} emails={emails} onClose={() => setOpen(null)} />;
}

// When a guest stops being one: the end (11:59 p.m., as Slack's window says)
// of the day some days on, or of the day picked; 0 for never.
function guestUntil(choice: string, day: string): number {
  const end = choice === "custom" ? (day ? new Date(`${day}T23:59:00`) : null) : choice ? new Date() : null;
  if (!end) return 0;
  if (choice !== "custom") end.setDate(end.getDate() + Number(choice));
  end.setHours(23, 59, 0, 0);
  return Math.floor(end.getTime() / 1000);
}

function InviteDialog(props: {
  t: Words; workspace: string; channels: Place[]; admin: boolean; domain?: string; say: (text: string) => void; given: Sent[]; emails?: string;
  onClose: () => void;
}) {
  const { t, workspace } = props;
  const [tab, setTab] = useState<"mail" | "link">("mail");
  // One's link with its settings open (Slack's "초대 설정"), and as they left it.
  const [settings, setSettings] = useState<Link | null>(null);
  const [kept, setKept] = useState<Link | undefined>();
  // The server's accounts to pick from (ServerAccounts.tsx), open over it.
  const [fromServer, setFromServer] = useState(false);
  // The addresses taken, each a chip as Slack's, and what is being typed.
  const [chips, setChips] = useState<string[]>(() => splitAddresses(props.emails ?? ""));
  const [emails, setEmails] = useState("");
  const [message, setMessage] = useState("");
  const [writing, setWriting] = useState(false);
  const [kind, setKind] = useState<Kind>("member");
  const [roles, setRoles] = useState(false);
  const [channels, setChannels] = useState<string[]>([]);
  const [more, setMore] = useState(false);
  const [until, setUntil] = useState("");
  const [day, setDay] = useState("");
  const [leaving, setLeaving] = useState(false);
  const [going, setGoing] = useState(false);
  // The channels a newcomer comes into anyway, never suggested; whether a
  // member's invitations wait for an administrator.
  const [newcomers, setNewcomers] = useState<string[]>([]);
  const [approval, setApproval] = useState(false);
  useEffect(() => {
    void callMethod("team.info").then((answer) => {
      const team: Partial<TeamInfo> = answer.ok ? answer.team : {};
      setNewcomers(team.newcomer_channels ?? []);
      setApproval(Boolean(team.invites_need_approval));
    });
  }, []);
  // Those that weren't invited, and why.
  const [refused, setRefused] = useState<Sent[]>([]);
  // Invitations nobody mails, or mails without their links: their links, to hand over.
  const [links, setLinks] = useState<Sent[]>(props.given);
  const opening = t("inviteOpening");
  const written = Boolean(chips.length > 0 || emails.trim() || (message.trim() && message !== opening));
  const close = () => (written && links.length === 0 ? setLeaving(true) : props.onClose());
  const addresses = [...chips, ...splitAddresses(emails)];
  const guest = kind !== "member";
  const sentAs = guest && channels.length === 1 && !more ? "single_channel_guest" : kind;
  const ready = addresses.length > 0 && (!guest || channels.length > 0 && (until !== "custom" || Boolean(day)));
  // One's channels by their latest words, but for those everyone comes into.
  const skipped = new Set(newcomers);
  const suggested = [...props.channels]
    .filter((one) => !skipped.has(one.id))
    .sort((a, b) => (b.latest ?? 0) - (a.latest ?? 0))
    .slice(0, SUGGESTED)
    .filter((one) => !channels.includes(one.id));
  const send = async () => {
    setGoing(true);
    const words = message.trim() === opening.trim() ? "" : message.trim();
    const answer = await acted("users.invites.send", {
      emails: addresses.join(","), message: words, type: sentAs, channel_ids: channels.join(","),
      ...(guest && guestUntil(until, day) ? { guest_expiration_ts: String(guestUntil(until, day)) } : {}),
    });
    setGoing(false);
    if (!answer.ok) return;
    const left = (answer.invites as Sent[]).filter((one) => !one.ok);
    const byHand = (answer.invites as Sent[]).filter((one) => one.link);
    if (byHand.length > 0) return setLinks(byHand);
    const went = addresses.length - left.length;
    const asked = (answer.invites as Sent[]).some((one) => one.requested);
    if (went > 0) props.say(t(asked ? "invitesAsked" : "invitesSent", { count: went }));
    if (left.length === 0) return props.onClose();
    // What wasn't invited stays to be looked at.
    setRefused(left);
    setChips(left.map((one) => one.email));
    setEmails("");
  };
  // As Slack's: a member whose invitations an administrator approves asks for them.
  const asking = !props.admin && (approval || guest);
  const title = t(asking ? "inviteAskTo" : "inviteTo", { workspace });
  if (settings) {
    return <LinkSettings t={t} link={settings} onClose={() => (setKept(settings), setSettings(null))} onDone={(link) => (setKept(link), setSettings(null))} />;
  }
  if (fromServer) {
    const add = (picked: string[]) => (setRefused([]), setChips([...chips, ...picked.filter((one) => !chips.includes(one))]), setFromServer(false));
    return <ServerAccounts t={t} taken={addresses} onClose={() => setFromServer(false)} onPick={add} />;
  }
  if (leaving) {
    return <Confirm t={t} title={t("inviteSkip")} help={t("inviteSkipHelp")} yes={t("inviteSkipNow")} danger onClose={() => setLeaving(false)} onYes={props.onClose} />;
  }
  // Another company's people come by a shared channel: the directory's "외부".
  const outside = { label: t("inviteOtherCompany"), about: t("inviteOtherCompanyHow"), onPick: () => (props.onClose(), broadcast({ type: "open_directory", tab: "outside" })) };
  return (
    <Over onClose={close}>
      <div className="m-modal m-invite" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={close}><I.Close size={20} /></button>
        </div>
        {links.length > 0 ? (
          <HandOver {...props} links={links} />
        ) : (
        <>
        <div className="m-tabs m-invite-tabs" role="tablist">
          <button type="button" role="tab" className="m-tab" aria-selected={tab === "mail"} onClick={() => setTab("mail")}><I.Envelope size={20} /> {t("emailWord")}</button>
          <button type="button" role="tab" className="m-tab" aria-selected={tab === "link"} onClick={() => setTab("link")}><I.LinkIcon size={20} /> {t("inviteLinkWord")}</button>
        </div>
        {tab === "link" ? (
          <LinkTab t={t} workspace={workspace} given={kept} onSettings={setSettings} onCloseAll={props.onClose} />
        ) : (
          <div className="m-invite-mail">
            <div className="m-invite-field">
              {/* As Slack's: the label, and at its right where else people come from. */}
              <span className="m-invite-label-row"><span className="m-invite-label">{t("emailAddresses")}</span><FromServerLink t={t} onOpen={() => setFromServer(true)} /></span>
              <EmailChips t={t} chips={chips} typing={emails} autoFocus placeholder={t("inviteEmailsExample", { domain: props.domain || "example.com" })}
                onChips={(next) => (setRefused([]), setChips(next))} onTyping={(words) => (setRefused([]), setEmails(words))} />
            </div>
            {refused.map((one) => (
              <small key={one.email} className="m-wf-missing" role="alert">{one.email}: {one.error === "already_in_team" ? t("alreadyHere") : one.error === "user_disabled" ? t("inviteDeactivated") : one.error === "invalid_email" ? t("notAnAddress") : whyWords(t, one.error ?? "")}</small>
            ))}
            <span className="m-invite-words">
              <textarea rows={3} maxLength={MOST_WORDS} value={message} aria-label={t("inviteWords")} placeholder={t("inviteWords")}
                onFocus={() => (setWriting(true), message || setMessage(opening))} onBlur={() => setWriting(false)} onChange={(event) => setMessage(event.target.value)} />
              {writing && <span className="m-invite-count" aria-hidden="true">{MOST_WORDS - message.length}</span>}
            </span>
            {/* As Slack's: the link stays, the role list under it. */}
            <button type="button" className="m-marker-link m-invite-guest" onClick={() => setRoles(true)}>{t("inviteGuest")}</button>
            {roles && (
              <div className="m-invite-as">
                <SelectField label={t("inviteAs")} value={kind} options={KINDS.map(([value, word, about]) => ({ value, label: t(word), about: t(about) }))} foot={outside}
                  onChange={(value) => (setKind(value as Kind), setChannels([]))} />
              </div>
            )}
            <div className="m-invite-field m-invite-channels">
              <span className="m-invite-label"><strong>{t("addToChannels")}</strong>{t(guest ? "requiredWord" : "optionalWord")}</span>
              {suggested.length > 0 && (
                <div className="m-invite-suggested">
                  <span>{t("suggestedWord")}</span>
                  {suggested.map((one) => (
                    <button key={one.id} type="button" onClick={() => setChannels([...channels, one.id])}>
                      <I.Plus size={16} />{one.isPrivate ? <I.Lock size={14} /> : <I.Hash size={14} />}<span>{one.name}</span>
                    </button>
                  ))}
                </div>
              )}
              <PeoplePicker
                t={t}
                label={t("addToChannels")}
                placeholder={t("searchChannels")}
                choices={props.channels.map(({ id, name }) => ({ id, name: `#${name}` }))}
                picked={channels}
                onPick={setChannels}
              />
              {guest && channels.length === 1 && (
                <label className="m-invite-more">
                  <input type="checkbox" checked={more} onChange={(event) => setMore(event.target.checked)} />
                  <span>{t("guestMoreChannels")}</span>
                </label>
              )}
            </div>
            {guest && (
              <div className="m-invite-field m-invite-until">
                <span className="m-invite-label"><strong>{t("guestUntilLabel")}</strong></span>
                <SelectField label={t("guestUntilLabel")} value={until} options={GUEST_TIMES.map(([value, word]) => ({ value, label: t(word) }))} onChange={setUntil} />
                {until === "custom" && <input type="date" className="m-invite-day" aria-label={t("guestUntilDay")} value={day} min={new Date().toISOString().slice(0, 10)} onChange={(event) => setDay(event.target.value)} />}
                <small>{t("guestUntilHelp")}</small>
              </div>
            )}
            <div className="m-modal-buttons">
              {guest && <GuideLink to="guests" marked>{t("guestLearn")}</GuideLink>}
              <button type="button" className="m-green" disabled={!ready || going} onClick={() => void send()}>{t(asking ? "inviteAskSend" : "sendWord")}</button>
            </div>
          </div>
        )}
        </>
        )}
      </div>
    </Over>
  );
}

/** The links of invitations this server has no mail for, or mails without
 * their links as it has no public address — said as the documents' share
 * window says it —, each to copy and hand over: here and after a new
 * workspace is named. */
export function HandOver(props: { t: Words; links: Sent[]; say: (text: string) => void; onClose: () => void; doneWord?: string }) {
  const { t } = props;
  const whole = (one: Sent) => `${linkOrigin()}${one.link}`;
  return (
    <>
      <p>{t(props.links.some((one) => one.mailed) ? "inviteMailNoLink" : "inviteNoMail")}</p>
      {props.links.map((one) => (
        <label key={one.email} className="m-wf-field">
          <span>{one.email}</span>
          <span className="m-wf-row m-hand-over-row">
            <input readOnly value={whole(one)} onFocus={(event) => event.target.select()} />
            <button type="button" className="m-green" onClick={() => void copyText(whole(one)).then((copied) => copied && props.say(t("linkCopied")))}><I.Copy size={16} /> {t("copy")}</button>
          </span>
        </label>
      ))}
      <ReachLine />
      <div className="m-modal-buttons"><button type="button" className="m-plain" onClick={props.onClose}>{props.doneWord ?? t("close")}</button></div>
    </>
  );
}

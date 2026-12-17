// Slack's step after a new workspace is named: "이메일로 팀원 추가" — the
// addresses of people to invite as members, as the invite window takes them
// (EmailChips) and from this server's accounts where Slack adds from Google
// Contacts (ServerAccounts.tsx), its invite link copied, or the step skipped. Invitations this
// server has no mail for come back as links to hand over, as in the invite
// window, before the workspace opens. A link copied on a server only its
// computer or its network opens says who can open it (shared-web serverFacts.ts).
import { useState } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { readServerFacts, reachSaid } from "@leafen/shared-web/serverFacts";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { callMethod } from "./api";
import { EmailChips, splitAddresses } from "./EmailChips";
import { whyWords } from "./FailedLine";
import * as I from "./icons";
import { HandOver, type Sent } from "./InviteDialog";
import { ServerAccounts } from "./ServerAccounts";
import type { Words } from "./words";

export function AddTeammates({ t, domain, onDone }: { t: Words; domain: string; onDone: () => void }) {
  const [chips, setChips] = useState<string[]>([]);
  const [typing, setTyping] = useState("");
  const [going, setGoing] = useState(false);
  // What is said under the buttons: the link copied, or why something wasn't done.
  const [note, setNote] = useState("");
  const [refused, setRefused] = useState<Sent[]>([]);
  const [links, setLinks] = useState<Sent[]>([]);
  const [fromServer, setFromServer] = useState(false);
  const addresses = [...chips, ...splitAddresses(typing)];
  const send = async () => {
    setGoing(true);
    setNote("");
    const answer = await callMethod("users.invites.send", { emails: addresses.join(","), message: "", type: "member", channel_ids: "" });
    setGoing(false);
    if (!answer.ok) return setNote(whyWords(t, answer.error));
    const sent = answer.invites as Sent[];
    const byHand = sent.filter((one) => one.link);
    if (byHand.length > 0) return setLinks(byHand);
    const left = sent.filter((one) => !one.ok);
    if (left.length === 0) return onDone();
    // What wasn't invited stays to be looked at.
    setRefused(left);
    setChips(left.map((one) => one.email));
    setTyping("");
  };
  const [copying, setCopying] = useState(false);
  const copyLink = async () => {
    setNote("");
    setCopying(true);
    const answer = await callMethod("users.invites.link");
    setCopying(false);
    if (!answer.ok) return setNote(whyWords(t, answer.error));
    const address = answer.link ? `${linkOrigin()}${String(answer.link)}` : "";
    if (!address || !(await copyText(address))) return;
    const facts = await readServerFacts();
    const reach = facts && reachSaid(facts.reach);
    setNote(reach ? `${t("linkCopied")} ${reach.line}` : t("linkCopied"));
  };
  return (
    <div className="m-start">
      <div className="m-start-card m-start-team" role="form" aria-label={t("addTeammatesTitle")}>
        <h1>{t("addTeammatesTitle")}</h1>
        {links.length > 0 ? (
          <HandOver t={t} links={links} say={setNote} onClose={onDone} doneWord={t("next")} />
        ) : (
          <>
            <EmailChips t={t} chips={chips} typing={typing} autoFocus placeholder={t("inviteEmailsExample", { domain: domain || "example.com" })}
              onChips={(next) => (setRefused([]), setNote(""), setChips(next))} onTyping={(words) => (setRefused([]), setNote(""), setTyping(words))} />
            {refused.map((one) => (
              <small key={one.email} className="m-wf-missing" role="alert">
                {one.email}: {one.error === "already_in_team" ? t("alreadyHere") : one.error === "invalid_email" ? t("notAnAddress") : whyWords(t, one.error ?? "")}
              </small>
            ))}
            <div className="m-start-buttons">
              <button type="button" className="m-primary" disabled={addresses.length === 0 || going} aria-busy={going} onClick={() => void send()}>{t("next")}</button>
              <button type="button" className="m-outline" onClick={() => setFromServer(true)}><I.People size={16} /> {t("inviteFromServer")}</button>
              <button type="button" className="m-outline" disabled={copying} aria-busy={copying} onClick={() => void copyLink()}><I.LinkIcon size={16} /> {t("copyInviteLink")}</button>
            </div>
            <button type="button" className="m-link-button m-start-skip" onClick={onDone}>{t("skipThisStep")}</button>
          </>
        )}
        {note && <p className="m-start-note" role="status">{note}</p>}
      </div>
      {fromServer && (
        <ServerAccounts t={t} taken={addresses} onClose={() => setFromServer(false)}
          onPick={(picked) => (setRefused([]), setNote(""), setChips([...chips, ...picked.filter((one) => !chips.includes(one))]), setFromServer(false))} />
      )}
    </div>
  );
}

// The directory's "초대" tab, as Slack's: the invitations to share a channel
// with another organization one sent and was sent, those decided or turned
// off too — each a card with the channel, when, and where it stands —, all
// of them or those sent or those received. A share link's card says until
// when it lets people in, and turns it off at its ⊘, asked first.
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import { Confirm } from "./Confirm";
import { ReadFailed } from "./FailedLine";
import { GuideLink } from "./guide";
import * as I from "./icons";
import { Pick } from "./Pick";
import type { Word, Words } from "./words";

type Invite = {
  direction: "outgoing" | "incoming";
  status: string;
  date_last_updated?: number;
  invite: { id: string; date_created: number; date_expire?: number; recipient_email?: string; inviting_team?: { name?: string } };
  channel?: { id?: string; name?: string; is_private?: boolean };
};
type Shown = "all" | "sent" | "received";

// Where an invitation stands, in the words its card ends with.
const STANDING: Record<string, Word> = {
  sent: "connectInviteWaiting",
  accepted: "connectInviteApproval",
  approved: "connectInviteApproved",
  declined: "connectInviteDeclined",
  revoked: "connectInviteOff",
  expired: "connectInviteExpired",
};

export function DirectoryInvites(props: { t: Words; language: string }) {
  const { t, language } = props;
  const [invites, setInvites] = useState<Invite[] | null>(null);
  const [why, setWhy] = useState("");
  const [shown, setShown] = useState<Shown>("all");
  const [ending, setEnding] = useState<Invite | null>(null);
  const load = async () => {
    const answer = await callMethod("conversations.listConnectInvites", { include_decided: "true" });
    if (answer.ok) (setInvites((answer.invites as Invite[]) ?? []), setWhy(""));
    else setWhy(answer.error);
  };
  useEffect(() => void load(), []);
  const end = async (one: Invite) => {
    setEnding(null);
    const answer = await callMethod("conversations.disableSharedInviteLink", { invite_id: one.invite.id });
    if (answer.ok) void load();
    else setWhy(answer.error);
  };
  // As Slack's card says when: "어제 오후 1:24", "Yesterday at 1:24 PM", a
  // day further back by its date.
  const clock = new Intl.DateTimeFormat(language, { timeStyle: "short" });
  const date = new Intl.DateTimeFormat(language, { dateStyle: "medium" });
  // A link's end, as Slack's card says it: "12월 31일 만료", "Expires December 31st".
  const day = new Intl.DateTimeFormat(language, { month: "long", day: "numeric" });
  const month = new Intl.DateTimeFormat(language, { month: "long" });
  const nth: Record<string, string> = { one: "st", two: "nd", few: "rd", other: "th" };
  const ends = (seconds: number) => {
    const at = new Date(seconds * 1000);
    if (!language.startsWith("en")) return day.format(at);
    return `${month.format(at)} ${at.getDate()}${nth[new Intl.PluralRules("en", { type: "ordinal" }).select(at.getDate())]}`;
  };
  const when = (seconds: number) => {
    const at = new Date(seconds * 1000);
    const days = Math.round((new Date().setHours(0, 0, 0, 0) - new Date(at).setHours(0, 0, 0, 0)) / 86_400_000);
    return t("connectInviteWhen", { day: days === 0 ? t("today") : days === 1 ? t("yesterday") : date.format(at), time: clock.format(at) });
  };
  const parts: [Shown, Word, Invite[]][] = [
    ["sent", "connectInvitesSent", (invites ?? []).filter((one) => one.direction === "outgoing")],
    ["received", "connectInvitesReceived", (invites ?? []).filter((one) => one.direction === "incoming")],
  ];
  return (
    <div className="m-dir-invites">
      <div className="m-filters">
        <Pick<Shown> value={shown} onPick={setShown} items={[["all", t("connectInvitesAll")], ["sent", t("connectInvitesSent")], ["received", t("connectInvitesReceived")]]} />
      </div>
      {why && <ReadFailed t={t} why={why} words={t("listFailed")} onRetry={() => void load()} />}
      {/* Nothing sent or received yet, as Slack's: what the tab is for. */}
      {invites && invites.length === 0 && (
        <div className="m-dir-invites-none">
          <strong>{t("connectInvitesNoneTitle")}</strong>
          <p>{t("connectInvitesNone")} <GuideLink to="channels-with-other-organizations">{t("learnMore")}</GuideLink></p>
        </div>
      )}
      {parts
        .filter(([part, , list]) => list.length > 0 && (shown === "all" || shown === part))
        .map(([part, word, list]) => (
          <section key={part}>
            <h3>{t(word)}</h3>
            {list.map((one) => (
              <div key={one.invite.id} className="m-dir-invite">
                <div className="m-dir-invite-main">
                  <small>
                    {one.direction === "incoming" ? t("connectInviteFrom", { org: one.invite.inviting_team?.name ?? "" }) : t(one.invite.date_expire ? "connectLinkMadeFor" : "connectInviteMadeFor")}
                    {one.invite.recipient_email && <> {one.invite.recipient_email}</>}
                  </small>
                  {/* A link's card keeps when it was made, as Slack's, turned off or not. */}
                  <span className="m-dim">{when(one.invite.date_expire ? one.invite.date_created : one.date_last_updated || one.invite.date_created)}</span>
                </div>
                <div className="m-dir-invite-channel">
                  <span className={`m-dir-invite-icon${one.invite.date_expire && one.status === "sent" ? " m-dir-invite-live" : ""}`}><I.LinkIcon size={18} /></span>
                  <span>
                    <span className="m-dir-invite-name">
                      {one.channel?.is_private ? <I.Lock size={14} /> : <I.Hash size={14} />}
                      <strong>{one.channel?.name}</strong>
                    </span>
                    {one.invite.date_expire && one.status === "sent" && <small className="m-dim">{t("linkExpiresOn", { date: ends(one.invite.date_expire) })}</small>}
                  </span>
                  {one.invite.date_expire && one.status === "sent" && (
                    <span className="m-dir-invite-tools">
                      <button type="button" className="m-icon-button" aria-label={t("linkOff")} title={t("linkOff")} onClick={() => setEnding(one)}><I.Prohibit size={16} /></button>
                    </span>
                  )}
                </div>
                {!(one.invite.date_expire && one.status === "sent") && (
                  <div className="m-dir-invite-foot">
                    {one.status === "revoked" ? <I.Prohibit size={14} /> : one.status === "expired" && <I.Close size={14} />}
                    {t(STANDING[one.status] ?? "connectInviteWaiting")}
                  </div>
                )}
              </div>
            ))}
          </section>
        ))}
      {ending && (
        <Confirm t={t} title={t("linkOffAsk")} help={t("linkOffBody", { channel: `# ${ending.channel?.name ?? ""}` })} yes={t("linkOffYes")} danger
          onClose={() => setEnding(null)} onYes={() => void end(ending)} />
      )}
    </div>
  );
}

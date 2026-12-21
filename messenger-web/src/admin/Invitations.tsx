// The invitations, as Slack's admin page has them: those that wait (or ran
// out) — given more time or taken back —, those taken up, and the links.
// Every page of them is read, the waiting ones sorted from the rest here;
// all those waiting are taken back by the server at once, not those read.
// Requests members make to invite someone come to the administrators from
// Slackbot, approved or denied there, as Slack's do.
import { useState } from "react";

import { act, sayWhy } from "./adminCalls";
import { callMethod } from "./adminCalls";
import { Confirm } from "../Confirm";
import * as I from "../icons";
import { broadcast, useLive } from "../liveBus";
import { ReadEnd } from "../ReadEnd";
import { useEvery } from "./adminCalls";
import type { Word } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";
import { InviteLinks } from "./InviteLinks";

type Invitation = {
  id: string;
  email: string;
  type: string;
  status: string;
  date_created: number;
  date_expires: number;
  date_accepted?: number;
  invited_by?: string;
  user?: string;
};
const INVITED_AS: Record<string, Word> = { member: "roleMember", multi_channel_guest: "roleGuest", single_channel_guest: "roleSingleGuest" };
type Tab = "pending" | "accepted" | "links";

export default function Invitations(props: AdminShared) {
  const { t, say } = props;
  const [tab, setTab] = useState<Tab>("pending");
  const [find, setFind] = useState("");
  const [clearing, setClearing] = useState(false);
  const [dropping, setDropping] = useState(false);
  const read = useEvery<Invitation>("users.invites.list", "invites");
  useLive((event) => {
    // Sent, given more time, taken back or taken up — here or anywhere.
    if (event.type === "invites_changed" || event.type === "team_join") read.reload();
  });
  const wanted = find.trim().toLowerCase();
  const waiting = (one: Invitation) => one.status === "pending" || one.status === "expired";
  const shown = read.items.filter((one) => (tab === "pending" ? waiting(one) : one.status === "accepted") && one.email.toLowerCase().includes(wanted));
  if (tab === "accepted") shown.sort((a, b) => (b.date_accepted ?? 0) - (a.date_accepted ?? 0));
  const day = (at: number) => new Intl.DateTimeFormat(props.language, { dateStyle: "long" }).format(new Date(at * 1000));
  const extend = async (one: Invitation) => {
    const answer = await callMethod("users.invites.extend", { invite_id: one.id });
    if (answer.ok && answer.link) broadcast({ type: "invite_links", links: [{ email: one.email, ok: true, link: answer.link, mailed: answer.mailed === true }] });
    else if (answer.ok) say(t("adminExtended"));
    else sayWhy(answer.error);
    read.reload();
  };
  const drop = async (one: Invitation) => {
    const answer = await callMethod("users.invites.revoke", { invite_id: one.id });
    if (!answer.ok) sayWhy(answer.error);
    read.reload();
  };
  // Every one waiting, as the window says — read or not, matching or not.
  const dropAll = async () => {
    (setClearing(false), setDropping(true));
    await act("users.invites.revokeAll");
    await read.whole();
    setDropping(false);
  };
  const tabs: [Tab, Word][] = [["pending", "adminPending"], ["accepted", "adminAccepted"], ["links", "adminLinks"]];
  const by = (one: Invitation) => props.names[one.invited_by ?? ""] ?? "";
  return (
    <>
      <AdminHead title={t("adminInvites")} help={t("adminInvitesHelp")}>
        <button type="button" className="m-green" onClick={() => broadcast({ type: "open_invite" })}>{t("invitePeople")}</button>
      </AdminHead>
      <div className="m-tabs" role="tablist">
        {tabs.map(([id, word]) => <button key={id} type="button" role="tab" aria-selected={tab === id} onClick={() => setTab(id)}>{t(word)}</button>)}
      </div>
      {tab === "links" && <InviteLinks {...props} />}
      {(tab === "pending" || tab === "accepted") && (
        <>
          <div className="m-admin-bar">
            <label className="m-dms-find">
              <I.Search size={14} />
              <input value={find} placeholder={t(tab === "pending" ? "adminFindInvite" : "adminFindAccepted")} onChange={(event) => setFind(event.target.value)} />
            </label>
            {tab === "pending" && shown.length > 1 && (
              <button type="button" className="m-red" disabled={dropping} aria-busy={dropping || undefined} onClick={() => setClearing(true)}>{t("adminDropAll")}</button>
            )}
          </div>
          <div className="m-admin-table">
            <table>
              <thead>
                {tab === "pending" ? (
                  <tr><th>{t("emailWord")}</th><th>{t("adminDate")}</th><th>{t("adminStatus")}</th><th>{t("adminUntil")}</th><th>{t("adminManageInvite")}</th></tr>
                ) : (
                  <tr><th>{t("emailWord")}</th><th>{t("adminDate")}</th></tr>
                )}
              </thead>
              <tbody>
                {shown.map((one) => (
                  <tr key={one.id}>
                    <td>
                      <strong>{one.email}</strong><br />
                      <small className="m-dim">
                        {tab === "pending" ? t("adminInvitedBy", { name: by(one) }) : t("adminAcceptedBy", { name: props.names[one.user ?? ""] ?? "", by: by(one) })}
                        {" | "}{t(INVITED_AS[one.type] ?? "roleMember")}
                      </small>
                    </td>
                    {tab === "pending" ? (
                      <>
                        <td>{t("adminSentOn", { date: day(one.date_created) })}</td>
                        <td>{t(one.status === "expired" ? "adminExpired" : "adminPending")}</td>
                        <td>{day(one.date_expires)}</td>
                        <td>
                          <span className="m-app-buttons">
                            <button type="button" className="m-plain m-small" onClick={() => void extend(one)}>{t("adminExtend")}</button>
                            <button type="button" className="m-plain m-small" onClick={() => void drop(one)}>{t("adminDropInvite")}</button>
                          </span>
                        </td>
                      </>
                    ) : (
                      <td>{t("adminJoinedOn", { date: day(one.date_accepted || one.date_created) })}</td>
                    )}
                  </tr>
                ))}
              </tbody>
            </table>
            <ReadEnd t={t} read={read} words={t("invitationsFailed")} />
            {read.known && !read.left && shown.length === 0 && <p className="m-empty">{t("adminNoInvites")}</p>}
          </div>
        </>
      )}
      {clearing && <Confirm t={t} danger title={t("adminDropAllAsk")} help={t("adminDropAllHelp")} yes={t("adminDropAll")} onClose={() => setClearing(false)} onYes={() => void dropAll()} />}
    </>
  );
}

// The invitations: those that wait (or ran out) — given more time or taken back
// —, those taken up, and the links. Every page of them is read, the waiting
// ones sorted from the rest here; all those waiting are taken back by the
// server at once, not those read. Requests members make to invite someone come
// to the administrators from the messenger's bot, approved or denied there.
import { useState } from "react";

import { act, sayWhy } from "./adminCalls";
import { callMethod } from "./adminCalls";
import { Confirm } from "../Confirm";
import * as I from "../icons";
import type { Invite } from "../invitesWire.generated";
import { broadcast, useLive } from "../liveBus";
import { ReadEnd } from "../ReadEnd";
import { useEvery } from "./adminCalls";
import type { Word } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";
import { extendInvite } from "./extendInvite";
import { InviteLinks } from "./InviteLinks";
import { SortHead } from "./TableTools";

// What each comes in as: what they were made since they were invited, an administrator or owner too.
const INVITED_AS: Record<string, Word> = {
  member: "roleMember", multi_channel_guest: "roleGuest", single_channel_guest: "roleSingleGuest", admin: "roleAdmin", owner: "roleOwner",
};
type Tab = "pending" | "accepted" | "links";

export default function Invitations(props: AdminShared) {
  const { t, say } = props;
  const [tab, setTab] = useState<Tab>("pending");
  const [find, setFind] = useState("");
  const [down, setDown] = useState(true);
  const [extended, setExtended] = useState<string[]>([]);
  const [clearing, setClearing] = useState(false);
  const [dropping, setDropping] = useState(false);
  const read = useEvery<Invite>("users.invites.list", "invites");
  useLive((event) => {
    // Sent, given more time, taken back or taken up — here or anywhere.
    if (event.type === "invites_changed" || event.type === "team_join") read.reload();
  });
  const wanted = find.trim().toLowerCase();
  const waiting = (one: Invite) => one.status === "pending" || one.status === "expired";
  const shown = read.items.filter((one) => (tab === "pending" ? waiting(one) : one.status === "accepted") && one.email.toLowerCase().includes(wanted));
  // By the day it was sent, or taken up: the latest first, or the other way.
  const at = (one: Invite) => (tab === "accepted" && one.date_accepted) || one.date_created;
  shown.sort((a, b) => (down ? -1 : 1) * (at(a) - at(b)));
  const day = (at: number) => new Intl.DateTimeFormat(props.language, { dateStyle: "long" }).format(new Date(at * 1000));
  // Given more time, its button says so until the page is opened again.
  const extend = async (one: Invite) => {
    if (await extendInvite(t, say, one.id, one.email)) setExtended((ids) => [...ids, one.id]);
    read.reload();
  };
  const drop = async (one: Invite) => {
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
  const date = <SortHead t={t} id="date" words={t("adminDate")} order={{ by: "date", down }} onOrder={(order) => setDown(order.down)} />;
  const by = (one: Invite) => props.names[one.invited_by ?? ""] ?? "";
  return (
    <>
      <AdminHead title={t("adminInvites")} help={<>{t("adminInvitesHelp")} <button type="button" className="m-link-button" onClick={() => props.onPart("rules")}>{t("adminInvitesDomains")}</button></>}>
        <button type="button" className="m-green" onClick={() => broadcast({ type: "open_invite" })}>{t("invitePeople")}</button>
      </AdminHead>
      <div className="m-tabs" role="tablist">
        {tabs.map(([id, word]) => <button key={id} type="button" role="tab" aria-selected={tab === id} onClick={() => setTab(id)}>{t(word)}</button>)}
      </div>
      {tab === "links" && <InviteLinks {...props} />}
      {(tab === "pending" || tab === "accepted") && (
        <>
          <div className="m-admin-bar m-admin-bar-find">
            <label className="m-dms-find">
              <I.Search size={14} />
              <input value={find} placeholder={t(tab === "pending" ? "adminFindInvite" : "adminFindAccepted")} onChange={(event) => setFind(event.target.value)} />
            </label>
            {tab === "pending" && shown.length > 0 && (
              <button type="button" className="m-red" disabled={dropping} aria-busy={dropping || undefined} onClick={() => setClearing(true)}>{t("adminDropAll")}</button>
            )}
          </div>
          <div className="m-admin-table">
            <table>
              <thead>
                {tab === "pending" ? (
                  <tr><th>{t("emailWord")}</th>{date}<th>{t("adminStatus")}</th><th>{t("adminUntil")}</th><th>{t("adminManageInvite")}</th></tr>
                ) : (
                  <tr><th>{t("emailWord")}</th>{date}</tr>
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
                            <button type="button" className="m-plain m-small" disabled={extended.includes(one.id)} onClick={() => void extend(one)}>
                              {extended.includes(one.id) ? <><I.Check size={14} /> {t("adminExtendedNow")}</> : t("adminExtend")}
                            </button>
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

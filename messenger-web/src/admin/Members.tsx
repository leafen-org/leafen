// The workspace's members, as Slack's member management: who they are, what
// each is, and changing it, taking them out or having them back.
import { useState } from "react";

import { callMethod, list } from "../api";
import { dayField, fromDayField } from "../Calendar";
import { Confirm, Over } from "../Confirm";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { broadcast, useLive } from "../liveBus";
import { PeoplePicker } from "../PeoplePicker";
import { ReadEnd } from "../ReadEnd";
import { Avatar } from "../ui";
import { Under } from "../Under";
import { useRead } from "../useRead";
import type { Word } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";
import { MemberProfile } from "./MemberProfile";
import { useFrontline } from "./useFrontline";

export type Member = {
  id: string;
  email?: string;
  username?: string;
  full_name?: string;
  role: string;
  is_active: boolean;
  date_created: number;
  expiration_ts?: number;
  is_frontline?: boolean;
  access_paused_ts?: number;
  has_2fa?: boolean;
  // Invited by address, not come yet: Slack's "초대된 멤버".
  is_invited_user?: boolean;
};

const ROLES: Record<string, Word> = {
  primary_owner: "rolePrimaryOwner",
  owner: "roleOwner",
  admin: "roleAdmin",
  member: "roleMember",
  multi_channel_guest: "roleGuest",
  single_channel_guest: "roleSingleGuest",
};
// What a member may be made, and the method that makes them so.
const KINDS: [string, Word, Word][] = [
  ["admin.users.setOwner", "roleOwner", "roleOwnerAbout"],
  ["admin.users.setAdmin", "roleAdmin", "roleAdminAbout"],
  ["admin.users.setRegular", "roleMember", "roleMemberAbout"],
  ["admin.users.setGuest", "roleGuest", "roleGuestAbout"],
  ["admin.users.setGuest:one", "roleSingleGuest", "roleSingleGuestAbout"],
];

export default function Members(props: AdminShared) {
  const { t, say } = props;
  const [find, setFind] = useState("");
  const [only, setOnly] = useState("");
  const [menu, setMenu] = useState("");
  const [changing, setChanging] = useState<Member | null>(null);
  const [ending, setEnding] = useState<Member | null>(null);
  const [editing, setEditing] = useState<Member | null>(null);
  const read = useRead<Member>("members", async () => {
    const answer = await callMethod("admin.users.list");
    return answer.ok ? { items: list<Member>(answer, "users") ?? [], next: "" } : { why: answer.error };
  });
  useLive((event) => {
    if (event.type === "user_change" || event.type === "team_join" || event.type === "workspace_changed") read.reload();
  });
  const [frontline] = useFrontline();
  const wanted = find.trim().toLowerCase();
  const nameOf = (one: Member) => one.full_name || one.username || one.id;
  const shown = read.items.filter((one) => {
    if (only === "frontline" ? !one.is_active || !one.is_frontline : only === "gone" ? one.is_active : only && (!one.is_active || one.role !== only)) return false;
    return [nameOf(one), one.username, one.email, one.id].some((word) => word?.toLowerCase().includes(wanted));
  });
  const day = (at: number) => new Intl.DateTimeFormat(props.language, { dateStyle: "medium" }).format(new Date(at * 1000));
  const run = async (method: string, args: Record<string, string>, said: Word) => {
    const answer = await callMethod(method, args);
    say(answer.ok ? t(said) : whyWords(t, answer.error));
    if (answer.ok) read.reload();
    return answer.ok;
  };
  const save = () => {
    const rows = [["name", "email", "id", "role", "active", "joined"], ...shown.map((one) => [nameOf(one), one.email ?? "", one.id, one.role, String(one.is_active), new Date(one.date_created * 1000).toISOString()])];
    const cell = (word: string) => `"${word.replace(/"/g, '""').replace(/^([=+\-@])/, "'$1")}"`;
    const link = document.createElement("a");
    link.href = URL.createObjectURL(new Blob([`﻿${rows.map((row) => row.map(cell).join(",")).join("\r\n")}`], { type: "text/csv" }));
    link.download = "members.csv";
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 10_000);
  };
  return (
    <>
      <AdminHead title={t("adminMembersTitle")}>
        <button type="button" className="m-green" onClick={() => broadcast({ type: "open_invite" })}>{t("invitePeople")}</button>
      </AdminHead>
      <div className="m-admin-bar">
        <span>{t("memberCount", { count: shown.length })}</span>
        <button type="button" className="m-marker-link" disabled={!read.known} onClick={save}>{t("adminSaveMembers")}</button>
        <select aria-label={t("adminFilter")} value={only} onChange={(event) => setOnly(event.target.value)}>
          <option value="">{t("adminEveryone")}</option>
          {Object.entries(ROLES).map(([role, word]) => <option key={role} value={role}>{t(word)}</option>)}
          {frontline.on && <option value="frontline">{t("frontlineWord")}</option>}
          <option value="gone">{t("adminGone")}</option>
        </select>
        <input value={find} placeholder={t("adminFindMember")} aria-label={t("adminFindMember")} onChange={(event) => setFind(event.target.value)} />
      </div>
      <div className="m-admin-table">
        <table>
          <thead>
            <tr>
              <th>{t("adminName")}</th><th /><th>{t("adminMemberId")}</th><th>{t("adminDisplayName")}</th><th>{t("adminEmail")}</th><th>{t("adminRole")}</th>
              <th>{t("adminSignIn")}</th><th>{t("adminUntil")}</th><th>{t("adminJoined")}</th>
            </tr>
          </thead>
          <tbody>
            {shown.map((one) => (
              <tr key={one.id} className={one.is_active ? undefined : "m-admin-gone"}>
                <td><span className="m-admin-who"><Avatar name={nameOf(one)} size={20} id={one.id} /> {nameOf(one)}</span></td>
                <td>
                  <span className="m-menu-holder">
                    {one.id !== props.me && one.role !== "primary_owner" && (
                      <button type="button" className="m-icon-button" aria-label={t("adminActionsFor", { name: nameOf(one) })} aria-haspopup="menu" aria-expanded={menu === one.id} onClick={() => setMenu(one.id)}><I.Dots size={16} /></button>
                    )}
                    {menu === one.id && (
                      <Under label={t("adminActionsFor", { name: nameOf(one) })} onClose={() => setMenu("")}>
                        <button type="button" role="menuitem" onClick={() => (setMenu(""), setEditing(one))}>{t("adminEditProfile")}</button>
                        {one.is_active && <button type="button" role="menuitem" onClick={() => (setMenu(""), setChanging(one))}>{t("adminChangeRole")}</button>}
                        {one.is_active && frontline.on && frontline.may && one.role === "member" && (
                          <FrontlineItems t={t} member={one} run={(method, args, said) => (setMenu(""), void run(method, args, said))} />
                        )}
                        {one.is_active ? (
                          <button type="button" role="menuitem" className="m-danger" onClick={() => (setMenu(""), setEnding(one))}>{t("adminDeactivate")}</button>
                        ) : (
                          <button type="button" role="menuitem" onClick={() => (setMenu(""), void run("admin.users.restore", { user_id: one.id }, "adminRestored"))}>{t("adminRestore")}</button>
                        )}
                      </Under>
                    )}
                  </span>
                </td>
                <td>{one.id}</td>
                <td>{one.username}</td>
                <td>{one.email}</td>
                <td>
                  {!one.is_active ? t("adminGone") : one.is_invited_user ? t("invitedMember") : t(frontline.on && one.is_frontline ? "frontlineWord" : (ROLES[one.role] ?? "roleMember"))}
                  {frontline.on && one.is_active && Boolean(one.access_paused_ts) && <small className="m-dim"> {t("frontlinePausedWord")}</small>}
                </td>
                <td>{t(one.has_2fa ? "adminSignIn2fa" : "adminSignInPassword")}</td>
                <td>{one.expiration_ts ? day(one.expiration_ts) : ""}</td>
                <td>{day(one.date_created)}</td>
              </tr>
            ))}
          </tbody>
        </table>
        <ReadEnd t={t} read={read} />
        {read.known && shown.length === 0 && <p className="m-empty">{t("kitNone")}</p>}
      </div>
      {changing && (
        <RoleDialog
          {...props}
          member={changing}
          name={nameOf(changing)}
          onClose={() => setChanging(null)}
          onSave={async (method, args) => {
            if (await run(method, { user_id: changing.id, ...args }, "adminRoleChanged")) setChanging(null);
          }}
        />
      )}
      {editing && <MemberProfile {...props} member={editing} onClose={() => setEditing(null)} onSaved={() => (setEditing(null), read.reload())} />}
      {ending && (
        <Confirm
          t={t}
          danger
          title={t("adminDeactivateAsk", { name: nameOf(ending) })}
          help={t("adminDeactivateHelp")}
          yes={t("adminDeactivate")}
          onClose={() => setEnding(null)}
          onYes={() => (setEnding(null), void run("admin.users.remove", { user_id: ending.id }, "adminDeactivated"))}
        />
      )}
    </>
  );
}

/** What may be done with a member's frontline access, in their menu: made a
 * frontline member or one no longer, and their access paused or resumed. */
function FrontlineItems({ t, member, run }: { t: AdminShared["t"]; member: Member; run: (method: string, args: Record<string, string>, said: Word) => void }) {
  const marked = Boolean(member.is_frontline);
  return (
    <>
      {marked && (member.access_paused_ts ? (
        <button type="button" role="menuitem" onClick={() => run("admin.users.access.resume", { user_ids: member.id }, "frontlineResumed")}>{t("frontlineResume")}</button>
      ) : (
        <button type="button" role="menuitem" onClick={() => run("admin.users.access.pause", { user_ids: member.id }, "frontlinePaused")}>{t("frontlinePause")}</button>
      ))}
      <button type="button" role="menuitem" onClick={() => run("admin.users.setFrontline", { user_id: member.id, frontline: String(!marked) }, "adminRoleChanged")}>
        {t(marked ? "frontlineUnmark" : "frontlineMark")}
      </button>
    </>
  );
}

function RoleDialog(props: AdminShared & { member: Member; name: string; onClose: () => void; onSave: (method: string, args: Record<string, string>) => Promise<void> }) {
  const { t, member } = props;
  const now = { owner: 0, admin: 1, member: 2, multi_channel_guest: 3, single_channel_guest: 4 }[member.role] ?? 2;
  const [kind, setKind] = useState(KINDS[now]![0]);
  const [channels, setChannels] = useState<string[]>([]);
  const [until, setUntil] = useState(dayField(member.expiration_ts ?? 0));
  const [going, setGoing] = useState(false);
  const guest = kind.startsWith("admin.users.setGuest");
  const one = kind.endsWith(":one");
  const ready = !guest || (one ? channels.length === 1 : channels.length > 0);
  const save = async () => {
    setGoing(true);
    // The day read stays the second it was: one changed ends at its last.
    const ends = until === dayField(member.expiration_ts ?? 0) ? (member.expiration_ts ?? 0) : fromDayField(until, true);
    await props.onSave(kind.split(":")[0]!, guest ? { channel_ids: channels.join(","), is_ultra_restricted: String(one), expiration_ts: String(ends) } : {});
    setGoing(false);
  };
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-admin-role" role="dialog" aria-label={t("adminChangeRole")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("adminRoleOf", { name: props.name })}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-kit-options" role="radiogroup" aria-label={t("adminRole")}>
          {KINDS.map(([id, word, about]) => (
            <label key={id}><input type="radio" name="role" checked={kind === id} onChange={() => setKind(id)} /><span>{t(word)}<small>{t(about)}</small></span></label>
          ))}
        </div>
        {guest && (
          <>
            <div className="m-wf-field">
              <span>{t("addToChannels")}</span>
              <PeoplePicker t={t} label={t("addToChannels")} placeholder={t("searchChannels")} choices={props.channels} picked={channels} onPick={(ids) => setChannels(one ? ids.slice(-1) : ids)} />
            </div>
            <label className="m-wf-field"><span>{t("adminUntil")} <small>{t("optionalWord")}</small></span><input type="date" value={until} min={dayField(Date.now() / 1000)} onChange={(event) => setUntil(event.target.value)} /></label>
          </>
        )}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={!ready || going} onClick={() => void save()}>{t("save")}</button>
        </div>
      </div>
    </Over>
  );
}

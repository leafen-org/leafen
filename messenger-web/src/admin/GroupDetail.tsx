// One of the company's groups, as a Grid's organization pages open one: its
// people, the workspaces they come into and the channels they start in, each
// in a tab. Who is in it is the server's to say, so nothing here adds or
// takes anyone; the organization's administrators connect it, and a
// workspace's let it be mentioned.
import { useState, type ReactNode } from "react";

import { sayWhy } from "./adminCalls";
import { callMethod, list, nextCursor } from "./adminCalls";
import { Confirm } from "../Confirm";
import * as I from "../icons";
import { useLive } from "../liveBus";
import { ReadEnd } from "../ReadEnd";
import { Avatar, initials } from "../ui";
import { Under } from "../Under";
import { useRead } from "../useRead";
import type { Word } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";
import { ConnectChannels, ConnectWorkspaces, MentionWindow } from "./GroupWindows";
import type { CompanyGroup } from "./Groups";

export type Team = { id: string; name: string; icon?: { image_132?: string } };
type Member = { id: string; name: string; email: string };
type Channel = { id: string; name: string; team_id: string; is_private?: boolean; num_members?: number };
type Asking = { what: "required" | "optional" | "disconnect"; team: Team } | { what: "channel"; channel: Channel };
type Tab = "members" | "workspaces" | "channels";

const TABS: [Tab, Word][] = [["members", "membersTab"], ["workspaces", "igWorkspacesTab"], ["channels", "channelsTab"]];

export function GroupDetail(props: AdminShared & { group: CompanyGroup; connects: boolean; onBack: () => void; onChanged: () => void }) {
  const { t, group, connects, say } = props;
  const [tab, setTab] = useState<Tab>("members");
  const [find, setFind] = useState("");
  const [menu, setMenu] = useState("");
  const [asking, setAsking] = useState<Asking | null>(null);
  const [shownWindow, setShownWindow] = useState<"workspaces" | "channels" | "mention" | null>(null);
  const [outside, setOutside] = useState(0);
  const members = useRead<Member>(tab === "members" ? `${group.id}|${find.trim()}` : "", async (cursor) => {
    const answer = await callMethod("admin.idpGroups.members", { id: group.id, query: find.trim(), limit: "50", ...(cursor ? { cursor } : {}) });
    if (!answer.ok) return { why: answer.error };
    setOutside(Number(answer.outside_count ?? 0));
    return { items: list<Member>(answer, "members") ?? [], next: nextCursor(answer) };
  });
  const teams = useRead<Team>("teams", async () => {
    const answer = await callMethod("admin.teams.list");
    return answer.ok ? { items: list<Team>(answer, "teams") ?? [], next: "" } : { why: answer.error };
  });
  const channels = useRead<Channel>(tab === "channels" ? group.id : "", async () => {
    const answer = await callMethod("admin.usergroups.listChannels", { usergroup_id: group.id, include_num_members: "true" });
    return answer.ok ? { items: list<Channel>(answer, "channels") ?? [], next: "" } : { why: answer.error };
  });
  useLive((event) => {
    if (event.type !== "idp_groups_changed") return;
    members.reload();
    channels.reload();
  });
  const changed = () => {
    props.onChanged();
    members.reload();
    channels.reload();
  };
  const team = (id: string) => teams.items.find((one) => one.id === id) ?? { id, name: id };
  const run = async (method: string, args: Record<string, string>, said: string) => {
    setAsking(null);
    const answer = await callMethod(method, { usergroup_id: group.id, ...args });
    if (answer.ok) say(said);
    else sayWhy(answer.error);
    changed();
  };
  const dots = (id: string, name: string, items: ReactNode) => (
    <span className="m-menu-holder">
      <button type="button" className="m-icon-button" aria-label={t("adminActionsFor", { name })} aria-haspopup="menu" aria-expanded={menu === id} onClick={() => setMenu(id)}><I.Dots size={16} /></button>
      {menu === id && <Under label={t("adminActionsFor", { name })} onClose={() => setMenu("")}>{items}</Under>}
    </span>
  );
  const ask = (next: Asking, word: Word, danger = false) => (
    <button type="button" role="menuitem" className={danger ? "m-danger" : undefined} onClick={() => (setMenu(""), setAsking(next))}>{t(word)}</button>
  );
  const day = (at: number) => new Intl.DateTimeFormat(props.language, { dateStyle: "medium" }).format(new Date(at * 1000));
  const counts: Record<Tab, number> = { members: group.user_count, workspaces: group.teams.length, channels: group.channel_count };
  const close = () => setShownWindow(null);
  const done = (said: string) => {
    close();
    say(said);
    changed();
  };
  return (
    <>
      <button type="button" className="m-ig-back" onClick={props.onBack}><I.ArrowLeft size={16} /> {t("adminGroups")}</button>
      <AdminHead title={group.name} help={group.is_visible ? `@${group.handle}` : t("igNotMentioned")}>
        <button type="button" className="m-outline" onClick={() => setShownWindow("mention")}>{t("igMentionEdit")}</button>
      </AdminHead>
      <div className="m-tabs m-group-tabs" role="tablist">
        {TABS.map(([id, word]) => (
          <button key={id} type="button" role="tab" className="m-tab" aria-selected={tab === id} onClick={() => setTab(id)}>{t(word, { count: counts[id] })}</button>
        ))}
      </div>
      {tab === "members" && (
        <>
          <div className="m-admin-bar">
            <span className="m-dim">{t("igMembersHelp")}</span>
            <input value={find} placeholder={t("searchByName")} aria-label={t("searchByName")} onChange={(event) => setFind(event.target.value)} />
          </div>
          {outside > 0 && <p className="m-ig-note">{t("igOutside", { count: outside })}</p>}
          <div className="m-admin-table">
            <table>
              <thead><tr><th>{t("holdName")}</th><th>{t("igEmail")}</th></tr></thead>
              <tbody>
                {members.items.map((one) => (
                  <tr key={one.id}>
                    <td><span className="m-ig-person"><Avatar name={one.name} size={28} id={one.id} /> {one.name}</span></td>
                    <td>{one.email}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            <ReadEnd t={t} read={members} words={t("membersFailed")} />
            {members.known && members.items.length === 0 && <p className="m-empty">{t("kitNone")}</p>}
          </div>
        </>
      )}
      {tab === "workspaces" && (
        <>
          <div className="m-admin-bar m-ws-bar">
            <span>{t("igWorkspacesHelp")}</span>
            {connects && <button type="button" className="m-green" onClick={() => setShownWindow("workspaces")}>{t("igConnectWorkspaces")}</button>}
          </div>
          <div className="m-admin-table">
            <table>
              <thead><tr><th>{t("igWorkspaceName")}</th><th>{t("igMembership")}</th><th>{t("igConnected")}</th><th /></tr></thead>
              <tbody>
                {group.teams.map((one) => {
                  const place = team(one.id);
                  return (
                    <tr key={one.id}>
                      <td>
                        <span className="m-ws-icon" aria-hidden="true">{place.icon?.image_132 ? <img src={place.icon.image_132} alt="" /> : initials(place.name)}</span>
                        {place.name}
                      </td>
                      <td>{t(one.auto_provision ? "igRequired" : "igOptional")}</td>
                      <td>{day(one.date_connected)}</td>
                      <td>
                        {connects && dots(one.id, place.name, (
                          <>
                            {one.auto_provision ? ask({ what: "optional", team: place }, "igMakeOptional") : ask({ what: "required", team: place }, "igMakeRequired")}
                            {ask({ what: "disconnect", team: place }, "igDisconnectWorkspace", true)}
                          </>
                        ))}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
            {group.teams.length === 0 && <p className="m-empty">{t("igNoWorkspaces")}</p>}
            {/* The workspaces' names: why not, where they weren't read. */}
            {teams.why && <ReadEnd t={t} read={teams} words={t("workspacesFailed")} />}
          </div>
        </>
      )}
      {tab === "channels" && (
        <>
          <div className="m-admin-bar m-ws-bar">
            <span>{t("igChannelsHelp")}</span>
            {connects && <button type="button" className="m-green" onClick={() => setShownWindow("channels")}>{t("igConnectChannels")}</button>}
          </div>
          <div className="m-admin-table">
            <table>
              <thead><tr><th>{t("igChannelName")}</th><th>{t("igWorkspaceName")}</th><th className="m-ws-count">{t("adminMembers")}</th><th /></tr></thead>
              <tbody>
                {channels.items.map((one) => (
                  <tr key={one.id}>
                    <td>{one.is_private ? <I.Lock size={14} /> : <I.Hash size={14} />} {one.name}</td>
                    <td>{team(one.team_id).name}</td>
                    <td className="m-ws-count">{one.num_members ?? ""}</td>
                    <td>{connects && dots(one.id, one.name, ask({ what: "channel", channel: one }, "igDisconnectChannel", true))}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            <ReadEnd t={t} read={channels} words={t("channelsFailed")} />
            {teams.why && <ReadEnd t={t} read={teams} words={t("workspacesFailed")} />}
            {channels.known && channels.items.length === 0 && <p className="m-empty">{t("igNoChannels")}</p>}
          </div>
        </>
      )}
      {shownWindow === "mention" && <MentionWindow t={t} group={group} onClose={close} onDone={() => done(t("adminSaved"))} />}
      {shownWindow === "workspaces" && <ConnectWorkspaces t={t} group={group} teams={teams} onClose={close} onDone={done} />}
      {shownWindow === "channels" && <ConnectChannels t={t} group={group} teams={teams} connected={channels.items.map((one) => one.id)} onClose={close} onDone={done} />}
      {asking?.what === "required" && (
        <Confirm t={t} title={t("igRequiredAsk")} help={t("igRequiredSays", { group: group.name, team: asking.team.name })} yes={t("igRequiredYes")} onClose={() => setAsking(null)}
          onYes={() => void run("admin.usergroups.addTeams", { team_ids: asking.team.id, auto_provision: "true" }, t("adminSaved"))} />
      )}
      {asking?.what === "optional" && (
        <Confirm t={t} title={t("igOptionalAsk")} help={t("igOptionalSays", { group: group.name, team: asking.team.name })} yes={t("igOptionalYes")} onClose={() => setAsking(null)}
          onYes={() => void run("admin.usergroups.addTeams", { team_ids: asking.team.id, auto_provision: "false" }, t("adminSaved"))} />
      )}
      {asking?.what === "disconnect" && (
        <Confirm t={t} danger title={t("igDisconnectAsk")} help={t("igDisconnectSays", { group: group.name, team: asking.team.name })} yes={t("igDisconnectWorkspace")} onClose={() => setAsking(null)}
          onYes={() => void run("admin.usergroups.removeTeams", { team_ids: asking.team.id }, t("igDisconnected", { group: group.name, team: asking.team.name }))} />
      )}
      {asking?.what === "channel" && (
        <Confirm t={t} danger title={t("igDisconnectChannelAsk")} help={t("igDisconnectChannelSays", { group: group.name, channel: asking.channel.name })} yes={t("igDisconnectChannel")} onClose={() => setAsking(null)}
          onYes={() => void run("admin.usergroups.removeChannels", { channel_ids: asking.channel.id }, t("adminSaved"))} />
      )}
    </>
  );
}

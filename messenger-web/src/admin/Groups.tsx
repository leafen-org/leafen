// The company's groups, its identity provider's among them, listed for the
// whole organization (People › Groups): each with how many of the
// organization's people are in it, whether it may be mentioned and by what
// handle, and how many workspaces and channels it is connected to; one opened
// shows its people, workspaces and channels (GroupDetail.tsx).
import { useState } from "react";

import { callMethod, list, nextCursor } from "./adminCalls";
import { useLive } from "../liveBus";
import { ReadEnd } from "../ReadEnd";
import { useRead } from "../useRead";
import { AdminHead, type AdminShared } from "./AdminPage";
import { GroupDetail } from "./GroupDetail";
import "./groups.css";

export type CompanyGroup = {
  id: string;
  name: string;
  handle: string;
  // Whether it may be mentioned.
  is_visible: boolean;
  user_count: number;
  channel_count: number;
  // The workspaces it is connected to; auto_provision where its people must be in.
  teams: { id: string; auto_provision: boolean; date_connected: number }[];
};

export default function Groups(props: AdminShared) {
  const { t } = props;
  const [find, setFind] = useState("");
  const [open, setOpen] = useState("");
  // Whether the reader looks after the organization: they connect its groups.
  const [connects, setConnects] = useState(false);
  const read = useRead<CompanyGroup>(`groups|${find.trim()}`, async (cursor) => {
    const answer = await callMethod("admin.idpGroups.list", { query: find.trim(), limit: "50", ...(cursor ? { cursor } : {}) });
    if (!answer.ok) return { why: answer.error };
    setConnects(answer.can_connect === true);
    return { items: list<CompanyGroup>(answer, "groups") ?? [], next: nextCursor(answer) };
  });
  useLive((event) => {
    if (event.type === "idp_groups_changed" || event.type === "workspace_changed") read.reload();
  });
  const group = read.items.find((one) => one.id === open);
  if (group) return <GroupDetail {...props} group={group} connects={connects} onBack={() => setOpen("")} onChanged={read.reload} />;
  const none = read.known && read.items.length === 0;
  if (none && !find.trim()) {
    return (
      <>
        <AdminHead title={t("adminGroups")} />
        <div className="m-ig-none" role="status">
          <strong>{t("igNoneTitle")}</strong>
          <p>{t("igNone")}</p>
        </div>
      </>
    );
  }
  return (
    <>
      <AdminHead title={t("adminGroups")} help={t("igHelp")} />
      <div className="m-admin-bar">
        <input value={find} placeholder={t("filterByName")} aria-label={t("filterByName")} onChange={(event) => setFind(event.target.value)} />
      </div>
      <div className="m-admin-table">
        <table>
          <thead>
            <tr>
              <th>{t("igName")}</th>
              <th className="m-ws-count">{t("adminMembers")}</th>
              <th>{t("igMention")}</th>
              <th className="m-ws-count">{t("igWorkspaces")}</th>
              <th className="m-ws-count">{t("igChannels")}</th>
            </tr>
          </thead>
          <tbody>
            {read.items.map((one) => (
              <tr key={one.id}>
                <td><button type="button" className="m-ig-name" onClick={() => setOpen(one.id)}>{one.name}</button></td>
                <td className="m-ws-count">{one.user_count}</td>
                <td>{one.is_visible ? <bdi>@{one.handle}</bdi> : <span className="m-dim">{t("igNotMentioned")}</span>}</td>
                <td className="m-ws-count">{one.teams.length}</td>
                <td className="m-ws-count">{one.channel_count}</td>
              </tr>
            ))}
          </tbody>
        </table>
        <ReadEnd t={t} read={read} words={t("companyGroupsFailed")} />
        {none && <p className="m-empty">{t("kitNone")}</p>}
      </div>
    </>
  );
}

// The organization's workspaces, as a Grid's organization pages list them
// (Workspaces › All workspaces): each by its icon and name, how the
// organization's people come in, its domain and how many are in it, found
// by name; and, for the server's administrator — who makes workspaces here —
// "워크스페이스 생성" (WorkspaceCreate.tsx), where a Grid's organization makes
// one, not the switcher.
import { useServerAdministrator } from "@leafen/shared-web/serverAdministrator";
import { useEffect, useState } from "react";

import { callMethod, list } from "../api";
import { whyWords } from "../FailedLine";
import { useLive } from "../liveBus";
import { initials } from "../ui";
import { AdminHead, type AdminShared } from "./AdminPage";
import { ACCESSES, WorkspaceCreate } from "./WorkspaceCreate";

type Team = { id: string; name: string; discoverability: string; icon?: { image_132?: string } };
// What the workspace directory adds of the ones the reader may see: the domain and the count.
type Card = { id: string; domain?: string; member_count?: number };

export default function Workspaces(props: AdminShared) {
  const { t } = props;
  const makes = useServerAdministrator();
  const [teams, setTeams] = useState<Team[] | null>(null);
  const [cards, setCards] = useState<Record<string, Card>>({});
  const [why, setWhy] = useState("");
  const [find, setFind] = useState("");
  const [making, setMaking] = useState(false);
  const read = () => {
    void callMethod("admin.teams.list").then((answer) => (answer.ok ? setTeams(list<Team>(answer, "teams") ?? []) : setWhy(answer.error)));
    void callMethod("workspaces.list").then((answer) => {
      if (answer.ok) setCards(Object.fromEntries((list<Card>(answer, "teams") ?? []).map((one) => [one.id, one])));
    });
  };
  useEffect(read, []);
  useLive((event) => {
    if (event.type === "team_rename" || event.type === "workspace_changed" || event.type === "team_icon_change") read();
  });
  const shown = (teams ?? []).filter((one) => one.name.toLowerCase().includes(find.trim().toLowerCase()));
  const count = teams?.length ?? 0;
  return (
    <>
      <AdminHead title={t("adminWorkspaces")} help={t("adminWorkspacesHelp")}>
        {makes && <button type="button" className="m-green" onClick={() => setMaking(true)}>{t("createWorkspaceButton")}</button>}
      </AdminHead>
      <div className="m-admin-bar m-ws-bar">
        <span>{count === 1 ? t("adminWorkspaceOne") : t("adminWorkspacesCount", { count })}</span>
        <input value={find} placeholder={t("filterByName")} aria-label={t("filterByName")} onChange={(event) => setFind(event.target.value)} />
      </div>
      <div className="m-admin-table">
        <table>
          <thead><tr><th>{t("holdName")}</th><th>{t("adminAccess")}</th><th>{t("adminDomain")}</th><th className="m-ws-count">{t("adminMembers")}</th></tr></thead>
          <tbody>
            {shown.map((one) => (
              <tr key={one.id}>
                <td>
                  <span className="m-ws-icon" aria-hidden="true">{one.icon?.image_132 ? <img src={one.icon.image_132} alt="" /> : initials(one.name)}</span>
                  {one.name}
                </td>
                <td>{t(ACCESSES.find(([value]) => value === one.discoverability)?.[1] ?? "accessByRequest")}</td>
                <td>{cards[one.id]?.domain ?? ""}</td>
                <td className="m-ws-count">{cards[one.id]?.member_count ?? ""}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {why && <p className="m-empty" role="status">{whyWords(t, why)}</p>}
      </div>
      {making && <WorkspaceCreate t={t} onClose={() => setMaking(false)} />}
    </>
  );
}

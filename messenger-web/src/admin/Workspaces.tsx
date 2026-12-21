// The organization's workspaces, as a Grid's organization pages list them
// (Workspaces › All workspaces): each by its icon and name, how the
// organization's people come in, its domain and how many are in it, found
// by name; and, for the server's administrator — who makes workspaces here —
// "워크스페이스 생성" (WorkspaceCreate.tsx), where a Grid's organization makes
// one, not the switcher.
import { useServerAdministrator } from "@leafen/shared-web/serverAdministrator";
import { useState } from "react";

import { callMethod, list } from "./adminCalls";
import { useLive } from "../liveBus";
import { ReadEnd } from "../ReadEnd";
import { initials } from "../ui";
import { useRead } from "../useRead";
import { AdminHead, type AdminShared } from "./AdminPage";
import { ACCESSES, WorkspaceCreate } from "./WorkspaceCreate";

type Team = { id: string; name: string; discoverability: string; icon?: { image_132?: string } };
// What the workspace directory adds of the ones the reader may see: the domain and the count.
type Card = { id: string; domain?: string; member_count?: number };

export default function Workspaces(props: AdminShared) {
  const { t } = props;
  const makes = useServerAdministrator();
  const [find, setFind] = useState("");
  const [making, setMaking] = useState(false);
  // The workspaces, and what the directory adds of them: each read says why
  // where it couldn't be, with trying again.
  const teams = useRead<Team>("admin-workspaces", async () => {
    const answer = await callMethod("admin.teams.list");
    return answer.ok ? { items: list<Team>(answer, "teams") ?? [], next: "" } : { why: answer.error };
  });
  const cardsRead = useRead<Card>("admin-workspace-cards", async () => {
    const answer = await callMethod("workspaces.list");
    return answer.ok ? { items: list<Card>(answer, "teams") ?? [], next: "" } : { why: answer.error };
  });
  const cards: Record<string, Card> = Object.fromEntries(cardsRead.items.map((one) => [one.id, one]));
  useLive((event) => {
    if (event.type === "team_rename" || event.type === "workspace_changed" || event.type === "team_icon_change") (teams.reload(), cardsRead.reload());
  });
  const shown = teams.items.filter((one) => one.name.toLowerCase().includes(find.trim().toLowerCase()));
  const count = teams.items.length;
  return (
    <>
      <AdminHead title={t("adminWorkspaces")} help={t("adminWorkspacesHelp")}>
        {makes && <button type="button" className="m-green" onClick={() => setMaking(true)}>{t("createWorkspaceButton")}</button>}
      </AdminHead>
      <div className="m-admin-bar m-ws-bar">
        <span>{teams.known && !teams.why && (count === 1 ? t("adminWorkspaceOne") : t("adminWorkspacesCount", { count }))}</span>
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
        <ReadEnd t={t} read={teams} words={t("workspacesFailed")} />
        {cardsRead.why && !teams.why && <ReadEnd t={t} read={cardsRead} words={t("workspacesFailed")} />}
      </div>
      {making && <WorkspaceCreate t={t} onClose={() => setMaking(false)} />}
    </>
  );
}

// The workspace switcher's "+ 워크스페이스 추가", as Slack's: a window of
// three ways to another workspace than the one open, in Slack's order, in a
// browser, the Leafen app's window and on a phone alike.
// - "다른 워크스페이스에 로그인": another server, as Slack's leads to another
//   workspace's sign-in. The app's window goes to its own start screen opened
//   at adding a server (ADD_SERVER_PLACE), where the app adds servers; a
//   browser opens the same in a new tab, as Slack's opens its sign-in in one:
//   the server's address asked, then that server's own sign-in.
// - "워크스페이스 찾기": the workspaces of this server one may join, as the
//   workspace menu's "워크스페이스 참여 또는 나가기" lists them (PlaceDirectory);
//   one joined, or one of one's own launched, opens.
// - "새 워크스페이스 생성": a workspace of this server, made as admin ›
//   워크스페이스 makes one (WorkspaceCreate), by whoever the server lets — its
//   administrator — and opened once made. Anyone else isn't offered it, as a
//   Grid that lets no member ask for a workspace offers them none.
// Finding one's workspaces by email across services and making a new team at
// a sign-up service, where Slack's "find" and "create" lead, have no place
// here: there is no central service.
import { useState } from "react";

import { ADD_SERVER_PLACE, inAppWindow } from "@leafen/shared-web/appWindow";
import { useServerAdministrator } from "@leafen/shared-web/serverAdministrator";

import { openWorkspace, WorkspaceCreate } from "./admin/WorkspaceCreate";
import { Over } from "./Confirm";
import * as I from "./icons";
import { PlaceDirectory } from "./PlaceDirectory";
import type { Words } from "./words";

/** Signs in to another server: the app's own way in its window, a new tab in a browser. */
function signInElsewhere() {
  if (inAppWindow()) window.location.assign(ADD_SERVER_PLACE);
  else window.open(ADD_SERVER_PLACE, "_blank", "noopener");
}

export function WorkspaceAdd(props: { t: Words; org: string; onClose: () => void }) {
  const { t } = props;
  const [way, setWay] = useState<"find" | "make" | null>(null);
  const makes = useServerAdministrator();
  const open = (team: string) => void openWorkspace(team);
  if (way === "find") return <PlaceDirectory t={t} org={props.org} onClose={props.onClose} onOpen={open} onJoined={open} />;
  if (way === "make") return <WorkspaceCreate t={t} onClose={props.onClose} />;
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-workspace-add" role="dialog" aria-label={t("addWorkspace")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("addWorkspace")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={20} /></button>
        </div>
        <button type="button" className="m-workspace-way" onClick={() => (props.onClose(), signInElsewhere())}>
          <I.PersonPlus size={20} /><span>{t("signInOtherWorkspace")}</span>
        </button>
        <button type="button" className="m-workspace-way" onClick={() => setWay("find")}><I.Search size={20} /><span>{t("findWorkspace")}</span></button>
        {makes && <button type="button" className="m-workspace-way" onClick={() => setWay("make")}><I.Plus size={20} /><span>{t("createWorkspace")}</span></button>}
      </div>
    </Over>
  );
}

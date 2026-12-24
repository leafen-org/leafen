// The workspace menu's 도구 및 설정. Of one workspace: the tools — Workflow
// Builder and the workspace's analytics where the reader sees them —, and for
// its administrators "관리자 도구" with the line saying they moved, which opens
// the rail's window (AdminTools.tsx). Of an organization of several workspaces,
// which has no such gear: the tools (analytics ›, Workflow Builder), the
// settings (the organization's, a workspace's ›) and the administration (apps
// and automations ›, people and access ›, the audit logs). The server's
// administrator goes on to the server's management page from its end.
import { Fragment, type ReactNode } from "react";
import { serverAdminFromHere, useServerAdministrator } from "@leafen/shared-web/serverAdministrator";

import type { AdminPart } from "./admin/AdminPage";
import { railAdminDrawn } from "./AdminTools";
import "./adminTools.css";

import * as I from "./icons";
import { broadcast } from "./liveBus";
import { Submenu, SubmenuRow } from "./Submenu";
import { useOrgAdmin } from "./orgAdmin";
import type { Word, Words } from "./words";

type Row = [Word, () => void];
const open = (part: AdminPart, tab?: string) => () => broadcast({ type: "open_admin", part, ...(tab && { tab }) });
const builder = () => broadcast({ type: "open_tools", open: "" });

/** Whether the reader has anything in it. */
export function useHasTools(o: { admin: boolean; guest?: boolean; analytics: boolean }) {
  const serverAdmin = useServerAdministrator();
  return !o.guest || o.analytics || o.admin || serverAdmin;
}

export function ToolsSubmenu(o: {
  t: Words;
  admin: boolean;
  // Whether the reader owns the workspace: the audit log is its owners'.
  owner?: boolean;
  guest?: boolean;
  analytics: boolean;
  // An organization of several workspaces, by its name: its form of the menu.
  org?: string;
  // Closes the workspace menu.
  close: () => void;
  // A workspace's page asked for in such an organization: the workspace picked first.
  ask: (part: AdminPart, title: Word) => void;
  deep: string;
  onDeep: (which: string) => void;
}) {
  const { t } = o;
  const serverAdmin = useServerAdministrator();
  const item = ([word, run]: Row) => <button key={word} type="button" role="menuitem" onClick={() => (o.close(), run())}><span>{t(word)}</span></button>;
  const sub = (id: string, word: Word, rows: Row[]) => (
    <SubmenuRow key={id} open={o.deep === id} onOpen={() => o.onDeep(id)} onClose={() => o.onDeep("")} row={<><span>{t(word)}</span><I.CaretRight size={14} /></>}>
      <Submenu>{rows.map(item)}</Submenu>
    </SubmenuRow>
  );
  // A part: its name, then its rows, in the menu itself.
  const group = (label: Word, rows: ReactNode[]) => (
    <Fragment key={label}>
      <div className="m-menu-group" role="presentation">{t(label)}</div>
      {rows}
    </Fragment>
  );
  const line = (key: string) => <div key={key} className="m-menu-line" role="separator" />;
  const orgAdmin = useOrgAdmin(o.admin && Boolean(o.org));
  const analytics: Row = ["permAnalytics", open("analytics")];
  // The whole organization's, for its own administrators.
  const orgAnalytics: Row[] = orgAdmin ? [["anOrgGroup", open("orgOverview")]] : [];
  const parts = o.org ? [
    (o.analytics || !o.guest) && group("menuTools", [o.analytics && sub("analytics", "analyticsMenu", [analytics, ...orgAnalytics]), !o.guest && item(["wfBuilder", builder])]),
    o.admin && group("adminSettings", [
      // "조직 – <name>": its workspaces, made there.
      <button key="org" type="button" role="menuitem" onClick={() => (o.close(), open("workspaces")())}><span>{t("orgSettingsRow", { org: o.org })}</span></button>,
      sub("workspace", "workspaceRow", [["adminRules", () => o.ask("rules", "adminRules")], ["customizationRow", () => o.ask("customize", "customizationRow")]]),
    ]),
    o.admin && group("adminTitle", [
      sub("apps", "appsAutomationsOrg", [["viewAppRequests", open("apps", "requests")], ["installedAppsOrg", open("apps", "installed")], ["manageWorkflows", builder]]),
      sub("people", "peopleAccess", [["manageChannels", open("channels")], ["adminMembersTitle", open("members")], ["manageRoles", open("accountTypes")], ["externalInvites", open("connections")]]),
      o.owner && item(["auditLogsRow", open("logs")]),
    ]),
  ] : [
    (o.analytics || !o.guest) && group("menuTools", [!o.guest && item(["wfBuilder", builder]), o.analytics && item(analytics)]),
    o.admin && group("adminTitle", [
      item(["adminToolsRow", () => (railAdminDrawn() ? broadcast({ type: "open_admin_tools" }) : open("rules")())]),
      <div key="moved" className="m-menu-about" role="note">{t("adminToolsMoved")}</div>,
    ]),
  ];
  const shown = parts.filter(Boolean);
  return (
    <Submenu className="m-tools-sub">
      {shown.flatMap((part, at) => (at ? [line(`line-${at}`), part] : [part]))}
      {serverAdmin && shown.length > 0 && line("server")}
      {serverAdmin && item(["serverAdmin", () => window.location.assign(serverAdminFromHere())])}
    </Submenu>
  );
}

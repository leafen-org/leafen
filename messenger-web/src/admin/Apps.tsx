// Apps as the administrators decide on them: those members asked for, those
// approved for everyone and those kept out.
import { useState } from "react";

import { sayWhy } from "./adminCalls";
import { callMethod, list, nextCursor } from "./adminCalls";
import { AppMark } from "../apps/AppMark";
import { useLive } from "../liveBus";
import { ReadEnd } from "../ReadEnd";
import { useRead } from "../useRead";
import type { Word } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";
import InstalledApps from "./InstalledApps";

type Said = {
  id?: string;
  app: { id: string; name: string; description?: string; image?: string };
  scopes: { name: string }[];
  message?: string;
  user?: { id: string; name: string };
  date_created?: number;
  date_updated?: number;
  last_resolved_by?: { actor_id?: string };
};
type Tab = "requests" | "approved" | "restricted" | "installed";
const TABS: [Tab, Word, string, Word][] = [
  ["requests", "adminAsked", "app_requests", "adminNoAsked"],
  ["approved", "appsApproved", "approved_apps", "appsNoApproved"],
  ["restricted", "appsRestricted", "restricted_apps", "appsNoRestricted"],
  ["installed", "orgInstalledApps", "installed_apps", "orgNoInstalled"],
];

export default function Apps(props: AdminShared & { onApps: () => void }) {
  const { t } = props;
  const [tab, setTab] = useState<Tab>(TABS.find(([id]) => id === props.tab)?.[0] ?? "requests");
  return (
    <>
      <AdminHead title={t("adminAppsTitle")} help={t("adminAppsHelp")}>
        <button type="button" className="m-plain" onClick={props.onApps}>{t("adminApps")}</button>
      </AdminHead>
      <div className="m-tabs" role="tablist">
        {TABS.map(([id, word]) => <button key={id} type="button" role="tab" aria-selected={tab === id} onClick={() => setTab(id)}>{t(word)}</button>)}
      </div>
      {tab === "installed" ? <InstalledApps {...props} /> : <Listed key={tab} {...props} tab={tab} />}
    </>
  );
}

function Listed({ t, language, names, tab }: AdminShared & { tab: Tab }) {
  const [, , field, none] = TABS.find(([id]) => id === tab)!;
  const read = useRead<Said>(`apps-${tab}`, async (cursor) => {
    const answer = await callMethod(`admin.apps.${tab}.list`, cursor ? { cursor } : {});
    return answer.ok ? { items: list<Said>(answer, field) ?? [], next: nextCursor(answer) } : { why: answer.error };
  });
  useLive((event) => {
    if (event.type === "app_requested" || event.type === "apps_changed") read.reload();
  });
  const decide = async (one: Said, what: "approve" | "restrict" | "clearResolution") => {
    const answer = await callMethod(`admin.apps.${what}`, one.id ? { request_id: one.id } : { app_id: one.app.id });
    if (!answer.ok) sayWhy(answer.error);
    read.reload();
  };
  const day = (at: number) => new Intl.DateTimeFormat(language, { dateStyle: "medium" }).format(new Date(at * 1000));
  const by = (one: Said) => (tab === "requests" ? t("adminAskedBy", { name: one.user?.name ?? "" }) : t("appsDecidedBy", { name: names[one.last_resolved_by?.actor_id ?? ""] ?? "" }));
  return (
    <div className="m-admin-table">
      <table>
        <tbody>
          {read.items.map((one) => (
            <tr key={one.id ?? one.app.id}>
              <td>
                <span className="m-admin-app"><AppMark app={one.app} size={36} /><span><strong>{one.app.name}</strong><br /><small className="m-dim">{by(one)}</small></span></span>
                {one.message && <p>{one.message}</p>}
                <ul className="m-app-scopes">{one.scopes.map((scope) => <li key={scope.name}><code>{scope.name}</code></li>)}</ul>
              </td>
              <td>{day(one.date_created ?? one.date_updated ?? 0)}</td>
              <td>
                <span className="m-app-buttons">
                  {tab !== "approved" && <button type="button" className={tab === "requests" ? "m-green m-small" : "m-plain m-small"} onClick={() => void decide(one, "approve")}>{t("adminApprove")}</button>}
                  {tab !== "restricted" && <button type="button" className="m-plain m-small" onClick={() => void decide(one, "restrict")}>{t("appsRestrict")}</button>}
                  {tab !== "requests" && <button type="button" className="m-plain m-small" onClick={() => void decide(one, "clearResolution")}>{t("appsClear")}</button>}
                </span>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <ReadEnd t={t} read={read} words={t("appsFailed")} />
      {read.known && read.items.length === 0 && <p className="m-empty">{t(none)}</p>}
    </div>
  );
}

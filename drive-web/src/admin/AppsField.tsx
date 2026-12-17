// The apps installed on the server that use the drive, each trusted,
// limited or blocked in the unit or group, as the original's API controls
// list an app's access: a trusted app reaches the drive whatever Drive's own
// access says, a limited one only while Drive is unrestricted, a blocked one
// never. The server's administrator installs apps and says who may use them;
// here is only whether they reach the drive.
import { useEffect, useState } from "react";
import { t } from "../i18n";
import { Icon } from "../icons";
import { call } from "./adminApi";
import type { Values } from "./schema";
import { failed, type Notify } from "./useAdmin";

type App = { id: string; name: string; may: "read" | "change" | ""; opensFiles: boolean; iconUrl?: string };
type Standing = "TRUSTED" | "LIMITED" | "BLOCKED";

let asked: Promise<App[]> | null = null;
let known: App[] = [];
const appsInstalled = () =>
  (asked ??= call<{ apps: App[] }>("/drive/admin/leafen/v1/apps").then((answer) => (known = answer.apps)));

const list = (value: unknown): string[] => (Array.isArray(value) ? value.filter((each): each is string => typeof each === "string") : []);

const standingOf = (values: Values, id: string): Standing =>
  list(values.blockedApps).includes(id) ? "BLOCKED" : list(values.trustedApps).includes(id) ? "TRUSTED" : "LIMITED";

const words: Record<Standing, Parameters<typeof t>[0]> = { TRUSTED: "admin.apps.trusted", LIMITED: "admin.apps.limited", BLOCKED: "admin.apps.blocked" };

export function AppsField({ values, off, change, notify }: { values: Values; off?: boolean; change: (key: string, value: unknown) => void; notify: Notify }) {
  const [apps, setApps] = useState<App[] | null>(asked ? known : null);
  useEffect(() => void appsInstalled().then(setApps, failed(notify)), [notify]);
  const set = (id: string, standing: Standing) => {
    const trusted = list(values.trustedApps).filter((each) => each !== id);
    const blocked = list(values.blockedApps).filter((each) => each !== id);
    change("trustedApps", standing === "TRUSTED" ? [...trusted, id] : trusted);
    change("blockedApps", standing === "BLOCKED" ? [...blocked, id] : blocked);
  };
  if (!apps) return <p className="ac-choice-body">{t("app.loading")}</p>;
  if (!apps.length) return <p className="ac-choice-body">{t("admin.apps.none")}</p>;
  return (
    <fieldset className="ac-field" disabled={off}>
      <legend>{t("admin.apps.list")}</legend>
      <table className="ac-table ac-apps">
        <thead>
          <tr>
            <th>{t("admin.apps.name")}</th>
            <th>{t("admin.apps.asks")}</th>
            <th>{t("admin.apps.accessColumn")}</th>
          </tr>
        </thead>
        <tbody>
          {apps.map((app) => (
            <tr key={app.id}>
              <td>
                <span className="ac-app-name">
                  {app.iconUrl ? <img src={app.iconUrl} alt="" width={24} height={24} /> : <Icon name="grid" size={24} />}
                  {app.name}
                </span>
              </td>
              <td>{t(app.may === "change" ? "admin.apps.mayChange" : "admin.apps.mayRead")}</td>
              <td>
                <select aria-label={t("admin.apps.accessOf", { name: app.name })} value={standingOf(values, app.id)} disabled={off}
                  onChange={(event) => set(app.id, event.target.value as Standing)}>
                  {(Object.keys(words) as Standing[]).map((standing) => <option key={standing} value={standing}>{t(words[standing])}</option>)}
                </select>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </fieldset>
  );
}

/** What the field says on the setting's row: the apps trusted and blocked, or that none is either. */
export function appsSaid(values: Values): { name?: string; value: string }[] {
  const named = (id: string) => known.find((app) => app.id === id)?.name ?? id;
  const trusted = list(values.trustedApps).map(named);
  const blocked = list(values.blockedApps).map(named);
  return [
    { name: t("admin.apps.trusted"), value: trusted.length ? trusted.join(", ") : t("admin.apps.noneSet") },
    { name: t("admin.apps.blocked"), value: blocked.length ? blocked.join(", ") : t("admin.apps.noneSet") },
  ];
}

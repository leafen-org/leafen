import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { AppGrant, AppTenancy } from "@/appPlatformWire.generated";
import { appText } from "@/components/admin/administratorAppsApi";
import { AppGrantPeopleDialog } from "@/components/admin/AppGrantPeopleDialog";
import { AppGrantRow } from "@/components/admin/AppGrantRow";
import { AppRowIcon } from "@/components/admin/AppRowIcon";
import { AppMarket } from "@/components/appMarket/AppMarket";
import { SwitchMark } from "@/components/Switch";
import { Plus } from "@/icons/leafen";
import { OrganizationAppPolicies } from "./OrganizationAppPolicies";
import { OrganizationPlatformApps } from "./OrganizationPlatformApps";
import { onAddPluginRequest, takeAddPluginRequest } from "./addPluginRequest";
import { requestSettingsWindow } from "./settingsWindowRequest";
import { announceAppsChanged, onAppsChanged } from "@/lib/appsChangedEvents";
import { userErrorText } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import {
  listOrganizationAppGroups, listOrganizationAppPeople, listOrganizationApps, setOrganizationAppGrant,
  type OrganizationApp, type OrganizationAppChange, type OrganizationAppGrant, type OrganizationAppSettings,
} from "./organizationAppsApi";
import { EmptyLineReadFailed } from "./SettingsRowNotice";
import own from "./OrganizationApps.module.css";
import rows from "./SettingsRows.module.css";
import { styles } from "./workspaceSettingsOverviewStyles";
import { listed } from "@/lib/sentenceGap";
import { ownWords } from "@/lib/textDirection";
import { showInScreen } from "@/lib/scrollStartBeforePaint";

const OFF: OrganizationAppGrant = { everyone: false, userIds: [], groupIds: [] };
const EVERYONE: OrganizationAppGrant = { everyone: true, userIds: [], groupIds: [] };

const names = (grant: OrganizationAppGrant) => grant.userIds.length > 0 || grant.groupIds.length > 0;

/** An app's row once a change of who may use it is done, as the server answers it: turned off it keeps
 * those it is for, and turned on again it is for them, or for everyone where none were chosen. */
function changedApp(app: OrganizationApp, { on, ...choice }: OrganizationAppChange): OrganizationApp {
  const grant = "everyone" in choice ? { ...OFF, ...choice } : app.grant && names(app.grant) ? app.grant : on ? EVERYONE : OFF;
  return { ...app, on: on ?? (grant.everyone || names(grant)), byDefault: false, grant };
}

/**
 * 조직's Page plugins: the page plugins installed on the server as this
 * organization uses them — they go into its pages, so they are its pages'
 * settings, while the apps on the app platform are Server admin › Apps'. A
 * new install is on for its members until the organization turns it off
 * (guests never use one); its owner and IT admin turn each on or off, for
 * everyone or chosen people and groups, and its other admins read it, who
 * may use each one included. Off and on again, its data in the organization
 * stays, and it is on for those it was on for. Who has opened it is listed by
 * name. Under the list, the apps on the app platform that go into pages, each
 * turned off or on in the organization's pages ("페이지에 넣는 앱",
 * OrganizationPlatformApps), and the organization's strict mode and oversight
 * for its page plugins (OrganizationAppPolicies).
 *
 * "플러그인 추가" browses the page plugins of the catalogs the server trusts
 * (AppMarket, as the page plugins' market) to install one, for the server's
 * administrator, who installs them for every organization; anyone else who
 * presses it reads that the server's administrator installs them. Updating
 * and removing one is Server admin › Apps'.
 */
export function OrganizationApps({ session, organizationId, organizationName, appRow, serverAdministrator, onNavigate }: {
  session: Session;
  organizationId: string;
  organizationName: string;
  /** The app whose row it opens at, as an app's "사용할 사람 정하기" or a turned-off block's "조직의 페이지 플러그인 열기" asks. */
  appRow?: string;
  /** The person administers the server, whose page plugins they install. */
  serverAdministrator: boolean;
  /** Goes to another of the app's addresses — a plugin's own page — closing the settings window. */
  onNavigate?: (path: string) => void;
}) {
  const { t, i18n } = useTranslation(["workspaceSettingsDialog", "serverConsole"]);
  const [apps, setApps] = useState<OrganizationApp[] | null>(null);
  const [canManage, setCanManage] = useState(false);
  const [settings, setSettings] = useState<OrganizationAppSettings | null>(null);
  const [error, setError] = useState("");
  const [turn, setTurn] = useState(0);
  const [busy, setBusy] = useState("");
  const [changeError, setChangeError] = useState<{ installId: string; text: string } | null>(null);
  const [choosing, setChoosing] = useState<OrganizationApp | null>(null);
  // "플러그인 추가": the page plugins' market for the server's administrator; for anyone else, who installs them.
  // Pressed as it opens where another screen asked for it (addPluginRequest.ts), once.
  const add = serverAdministrator ? "market" : "note";
  const [adding, setAdding] = useState<"" | "market" | "note">(() => (takeAddPluginRequest() ? add : ""));
  useEffect(() => onAddPluginRequest(() => { if (takeAddPluginRequest()) setAdding(add); }), [add]);
  // Apps whose everyone check is unticked with no one chosen yet, by
  // organization and install. Nothing is saved then: the app stays on for
  // everyone, as it is, which a line under it says, and its "사람 선택" shows
  // beside the check until the people and groups chosen there are saved or the
  // check is ticked again — an empty choice would turn it off for the whole
  // organization at the untick.
  const [narrowing, setNarrowing] = useState<ReadonlySet<string>>(() => new Set());
  const narrowKey = (app: OrganizationApp) => `${organizationId}/${app.installId}`;
  const narrowed = (app: OrganizationApp) => narrowing.has(narrowKey(app)) && (!app.grant || app.grant.everyone);
  const narrow = (app: OrganizationApp, on: boolean) => setNarrowing((current) => {
    const key = narrowKey(app);
    if (current.has(key) === on) return current;
    const next = new Set(current);
    if (on) next.add(key);
    else next.delete(key);
    return next;
  });
  const tenancy: AppTenancy = { key: `org:${organizationId}`, name: organizationName, overseen: false, strict: false };

  useEffect(() => {
    const controller = new AbortController();
    setError("");
    listOrganizationApps(session, organizationId, controller.signal).then((list) => {
      setApps(list.apps);
      setCanManage(list.canManage);
      setSettings(list.settings ?? null);
    }, (cause) => { if (!controller.signal.aborted) setError(userErrorText(cause, t("organizationApps.readFailed"))); });
    return () => controller.abort();
  }, [organizationId, session, t, turn]);
  // A plugin installed — here, or in a window over it — or changed elsewhere is read again.
  useEffect(() => onAppsChanged(() => setTurn((value) => value + 1)), []);

  // The app asked for comes into sight once its row is drawn.
  const litRef = useRef<HTMLDivElement>(null);
  useEffect(() => { if (apps && appRow) showInScreen(litRef.current, "center"); }, [apps, appRow]);

  // A change shows at once and is rolled back if the organization's settings
  // refuse it; the refusal goes back to whoever asked, so the people window
  // stays open with its choice to try again.
  const save = useCallback(async (app: OrganizationApp, change: OrganizationAppChange) => {
    const before = app;
    const changed = changedApp(app, change);
    setApps((current) => current?.map((item) => item.installId === app.installId ? changed : item) ?? current);
    setBusy(app.installId);
    setChangeError(null);
    try {
      const saved = await setOrganizationAppGrant(session, organizationId, app.installId, change);
      setApps((current) => current?.map((item) => item.installId === app.installId ? saved : item) ?? current);
      announceAppsChanged();
    } catch (cause) {
      setApps((current) => current?.map((item) => item.installId === app.installId ? before : item) ?? current);
      throw cause;
    } finally {
      setBusy("");
    }
  }, [organizationId, session]);

  // A change pressed on the row says its refusal under the row.
  const change = useCallback((app: OrganizationApp, asked: OrganizationAppChange) => {
    save(app, asked).catch((cause: unknown) => setChangeError({ installId: app.installId, text: userErrorText(cause, t("organizationApps.changeFailed")) }));
  }, [save, t]);

  // The everyone check: unticked where no one is chosen yet, it waits for the
  // people chosen (above); ticked again there, the app is as it was. Otherwise
  // it saves, keeping the people and groups chosen before.
  const everyone = (app: OrganizationApp, value: boolean) => {
    if (!value && !(app.grant && names(app.grant))) {
      narrow(app, true);
      return;
    }
    if (value && narrowed(app)) {
      narrow(app, false);
      return;
    }
    change(app, { ...(app.grant ?? OFF), on: true, everyone: value });
  };

  const grantOf = (app: OrganizationApp): AppGrant => ({ tenancyKey: tenancy.key,
    ...(narrowed(app) ? OFF : { ...(app.grant ?? (app.on ? EVERYONE : OFF)), on: app.on }) });
  const facts = (app: OrganizationApp) => {
    const lines: string[] = [];
    if (app.status !== "active") lines.push(t(`serverConsole:apps.status.${app.status}`));
    lines.push(app.on ? t(app.byDefault ? "organizationApps.onByDefault" : "organizationApps.on") : t("organizationApps.off"));
    if (app.users > 0) {
      const names = listed(app.usedBy.slice(0, 3).map((user) => user.name || user.email));
      lines.push(app.users > 3 ? t("organizationApps.usedByMore", { names, count: app.users - 3 }) : t("organizationApps.usedBy", { names, count: app.users }));
    } else lines.push(t("organizationApps.usedByNone"));
    return lines.join(" · ");
  };

  return (
    <>
    <section className={styles.section} aria-label={t("organizationTabs.apps")} aria-busy={apps === null && !error} data-organization-apps>
      <div className={styles.securityRow}>
        <p className={own.lead}>{t(canManage ? "organizationApps.lead" : "organizationApps.leadReadOnly")}</p>
        <button type="button" className={rows.addLink} aria-haspopup={serverAdministrator ? "dialog" : undefined} data-organization-plugin-add
          onClick={() => setAdding(add)}>
          <Plus size="small" aria-hidden="true" />{t("organizationApps.add")}
        </button>
      </div>
      {adding === "note" ? <p className={own.lead} role="status" data-organization-plugin-add-note>{t("organizationApps.addAdministratorsOnly")}</p> : null}
      {apps?.map((app) => {
        const name = appText(app.name, i18n.language);
        const lit = appRow === app.slug || appRow === app.installId;
        return (
          <div key={app.installId} ref={lit ? litRef : undefined} className={own.row} data-organization-app={app.slug}
            data-lit={lit || undefined} data-on={app.on ? "true" : "false"}>
            <AppRowIcon className={own.icon} name={name} iconUrl={app.iconUrl} />
            <span className={own.text}>
              <span className={own.name} {...ownWords()}>{name}</span>
              <span className={own.facts}>{facts(app)}</span>
            </span>
            <button type="button" role="switch" className={own.switch} aria-checked={app.on} aria-label={t("organizationApps.switch", { name })}
              disabled={!canManage || busy === app.installId} data-organization-app-switch={app.slug}
              onClick={() => { narrow(app, false); change(app, { on: !app.on }); }}>
              <SwitchMark on={app.on} />
            </button>
            {/* Who may use it; the organization's other admins see it without changing it. */}
            {app.on ? (
              <span className={own.who}>
                <AppGrantRow tenancyKey={tenancy.key} tenancyName={organizationName || t("organizationFallback")} grant={grantOf(app)}
                  disabled={busy === app.installId} readOnly={!canManage}
                  onEveryone={(value) => everyone(app, value)}
                  onChoose={() => setChoosing(app)} />
                {narrowed(app) ? <span className={own.waiting} role="status" data-organization-app-waiting>{t("organizationApps.notChangedYet")}</span> : null}
              </span>
            ) : null}
            {changeError?.installId === app.installId ? <p className={own.error} role="alert">{changeError.text}</p> : null}
          </div>
        );
      })}
      {apps && !apps.length && !error ? <p className={own.lead} data-organization-apps-none>{t("organizationApps.none")}</p> : null}
      {error ? <EmptyLineReadFailed onRetry={() => setTurn((value) => value + 1)} data-error="true">{error}</EmptyLineReadFailed> : null}
      {choosing ? (
        <AppGrantPeopleDialog session={session} current={grantOf(choosing)} tenancy={tenancy} name={appText(choosing.name, i18n.language)}
          loadPeople={listOrganizationAppPeople} loadGroups={listOrganizationAppGroups}
          onSave={async (grant) => {
            await save(choosing, { everyone: false, userIds: grant.userIds, groupIds: grant.groupIds ?? [] });
            narrow(choosing, false);
            setChoosing(null);
          }}
          onClose={() => setChoosing(null)} />
      ) : null}
    </section>
    <OrganizationPlatformApps session={session} organizationId={organizationId} appRow={appRow} />
    {settings ? (
      <OrganizationAppPolicies session={session} organizationId={organizationId} settings={settings} canManage={canManage} onChange={setSettings} />
    ) : null}
    {adding === "market" ? (
      <AppMarket session={session} kind="page-plugin" back={t("organizationTabs.apps")} onClose={() => setAdding("")}
        open={(path) => onNavigate?.(path)} onInstalledApps={() => requestSettingsWindow({ section: "server-apps", part: "installed" })} />
    ) : null}
    </>
  );
}

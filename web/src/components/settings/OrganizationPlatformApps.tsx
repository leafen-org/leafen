import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { request } from "@/apiTransport";
import { AppRowIcon } from "@/components/admin/AppRowIcon";
import { type PlatformAppListing, readOrganizationPlatformApps } from "@/components/apps/platformPageApps";
import { SwitchMark } from "@/components/Switch";
import { announceAppsChanged, onAppsChanged } from "@/lib/appsChangedEvents";
import { userErrorText } from "@/lib/settingsErrors";
import { organizationOperations, type OrganizationPlatformApp } from "@/organizationWire.generated";
import type { Session } from "@/types";
import { EmptyLineReadFailed } from "./SettingsRowNotice";
import own from "./OrganizationApps.module.css";
import { styles } from "./workspaceSettingsOverviewStyles";
import { ownWords } from "@/lib/textDirection";
import { showInScreen } from "@/lib/scrollStartBeforePaint";

const setPath = (organizationId: string, appId: string) =>
  organizationOperations.setPlatformApp.path.replace("{organizationId}", encodeURIComponent(organizationId)).replace("{appId}", encodeURIComponent(appId));

/**
 * 조직's page plugins' "페이지에 넣는 앱": the apps on the app platform that
 * go into pages — blocks, a panel beside a page, "/" and "…" menu lines —
 * each with one switch, which turns it off in the organization's pages:
 * there its blocks show their names only, and its panel and lines go; on
 * again, it shows as it did. It sits with the page plugins as it is about
 * the pages; who on the server may use an app is Server admin › Apps'. Its
 * owner and IT admins, who turn them off, are listed every one, those they
 * don't use too; its other admins, those they may use, seeing the switches
 * without changing them. A block of an app turned off leads its
 * administrators here, to its row (`appRow`). Nothing shows on a server
 * without the platform or with no such app; a read that failed says so, with
 * a way to read again, under the apps read before it.
 */
export function OrganizationPlatformApps({ session, organizationId, appRow }: {
  session: Session;
  organizationId: string;
  /** The app whose row it opens at, as a turned-off block's "조직의 페이지 플러그인 열기" asks. */
  appRow?: string;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [apps, setApps] = useState<PlatformAppListing[]>([]);
  const [unread, setUnread] = useState("");
  const [off, setOff] = useState<ReadonlySet<string>>(() => new Set());
  const [canManage, setCanManage] = useState(false);
  const [busy, setBusy] = useState("");
  const [changeError, setChangeError] = useState<{ id: string; text: string } | null>(null);
  const [turn, setTurn] = useState(0);

  useEffect(() => {
    let live = true;
    readOrganizationPlatformApps(session, organizationId).then((read) => {
      if (!live) return;
      setOff(new Set(read.off));
      setCanManage(read.canManage);
      setApps(read.apps);
      setUnread("");
    }, (cause: unknown) => { if (live) setUnread(userErrorText(cause, t("organizationPlatformApps.readFailed"))); });
    return () => { live = false; };
  }, [organizationId, session, t, turn]);
  // An app installed or removed on the server, or a switch saved here, is read again.
  useEffect(() => onAppsChanged(() => setTurn((value) => value + 1)), []);

  // The row asked for comes into sight once drawn.
  const litRef = useRef<HTMLDivElement>(null);
  useEffect(() => { if (apps.length && appRow) showInScreen(litRef.current, "center"); }, [apps, appRow]);

  // The switch shows its change at once and goes back if the organization's settings refuse it.
  const change = (app: PlatformAppListing, on: boolean) => {
    const before = off;
    const next = new Set(off);
    if (on) next.delete(app.id);
    else next.add(app.id);
    setOff(next);
    setBusy(app.id);
    setChangeError(null);
    request<OrganizationPlatformApp>(setPath(organizationId, app.id), {
      method: organizationOperations.setPlatformApp.method, body: JSON.stringify({ on }),
    }, session).then(() => announceAppsChanged(), (cause: unknown) => {
      setOff(before);
      setChangeError({ id: app.id, text: userErrorText(cause, t("organizationPlatformApps.changeFailed")) });
    }).finally(() => setBusy(""));
  };

  if (!apps.length && !unread) return null;
  return (
    <section className={styles.section} aria-label={t("organizationPlatformApps.title")} data-organization-platform-apps>
      <div className={styles.sectionTitle}>{t("organizationPlatformApps.title")}</div>
      {apps.length ? <p className={own.lead}>{t(canManage ? "organizationPlatformApps.lead" : "organizationPlatformApps.leadReadOnly")}</p> : null}
      {apps.map((app) => {
        const on = !off.has(app.id);
        const lit = appRow === app.slug || appRow === app.id;
        return (
          <div key={app.id} ref={lit ? litRef : undefined} className={own.row} data-organization-platform-app={app.slug}
            data-lit={lit || undefined} data-on={on ? "true" : "false"}>
            <AppRowIcon className={own.icon} name={app.name} iconUrl={app.icon || undefined} />
            <span className={own.text}>
              <span className={own.name} {...ownWords()}>{app.name}</span>
              <span className={own.facts}>{t(on ? "organizationApps.on" : "organizationPlatformApps.off")}</span>
            </span>
            <button type="button" role="switch" className={own.switch} aria-checked={on} aria-label={t("organizationPlatformApps.switch", { name: app.name })}
              disabled={!canManage || busy === app.id} data-organization-platform-app-switch={app.slug} onClick={() => change(app, !on)}>
              <SwitchMark on={on} />
            </button>
            {changeError?.id === app.id ? <p className={own.error} role="alert">{changeError.text}</p> : null}
          </div>
        );
      })}
      {unread ? (
        <EmptyLineReadFailed onRetry={() => { setUnread(""); setTurn((value) => value + 1); }} data-organization-platform-apps-unread>{unread}</EmptyLineReadFailed>
      ) : null}
    </section>
  );
}

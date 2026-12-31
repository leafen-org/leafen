import { useRef } from "react";
import { useTranslation } from "react-i18next";
import { PhoneSheet } from "@/components/shell/PhoneSheet";
import { announceAppsChanged } from "@/lib/appsChangedEvents";
import type { Session } from "@/types";
import { AppPlaceFrame } from "./AppPlaceFrame";
import { appPlaceName, AppUnavailableNotice, turnedOffInPages, usePagesAppAvailability } from "./AppUnavailable";
import styles from "./AppSidePanel.module.css";
import { usableAppFor } from "./useUsableApps";
import { usePagesApps } from "./platformPageApps";
import { useAppDataOfWorkspaces } from "./useAppDataOfWorkspaces";
import { PlatformSeatFrame } from "./PlatformSeatFrame";

export { useAppPanel } from "./useAppPanel";

// An app beside a page (docs/app-platform.md 2), docked where the
// page's discussions dock and closed by the bar's "»" the same way: the app
// knows the page it is beside and reads it with what the app may read. Where
// it can't dock (a phone, pageSidePanelDocks) it is a sheet over the page,
// closed by its own "완료". A platform app's panel is the platform's place
// for it (PlatformSeatFrame), as its blocks are; one it has that doesn't
// draw here says why as the platform knows it (usePagesAppAvailability). Docked,
// it stays under a comment opened over it, out of sight (`hidden`), with what
// was being written in it.

export function AppSidePanel({ session, appId, pageId, workspaceId, organizationId, docked = true, hidden = false, onClose }: {
  session: Session;
  appId: string;
  pageId: string;
  workspaceId: string;
  organizationId?: string;
  docked?: boolean;
  hidden?: boolean;
  onClose(): void;
}) {
  const { t, i18n } = useTranslation("common");
  const pages = usePagesApps(session, organizationId);
  useAppDataOfWorkspaces(session, pages, workspaceId);
  const { plugins, platform: platformApps, loaded } = pages;
  const platform = platformApps.find((app) => app.id === appId && app.sidePanel);
  const usable = platform ? undefined : usableAppFor(plugins.filter((app) => app.sidePanel), appId, organizationId);
  const port = useRef<MessagePort | null>(null);
  const turnedOff = turnedOffInPages(pages, appId, i18n.language);
  const asked = usePagesAppAvailability(session, appId, organizationId ? `org:${organizationId}` : "", loaded && !usable && !platform && !turnedOff);
  const availability = turnedOff ?? asked;
  const name = platform ? platform.name : appPlaceName(usable, usable ? null : availability, i18n.language);
  // A page plugin's panel is marked as one; an app of the platform's as an app.
  const mark = t(platform || (!usable && availability?.platform) ? "appPlace.platformMark" : "appPlace.mark");

  const body = platform ? (
    <PlatformSeatFrame app={platform} seat="panel" title={name} style={{ flex: "1 1 auto", minHeight: 0 }}
      context={{ pageId, workspaceId }} />
  ) : usable ? (
    <AppPlaceFrame session={session} usable={usable} place="sidePanel" opens={{ surface: "sidePanel" }} title={name} style={{ flex: "1 1 auto", minHeight: 0 }}
      context={() => ({ pageId })} port={port} />
  ) : (
    <div className={styles.state} role="status">{loaded ? <AppUnavailableNotice availability={availability} session={session} onRetry={announceAppsChanged} /> : t("appPlace.loading")}</div>
  );
  if (!docked) {
    return (
      <PhoneSheet title={name || mark} action={{ label: t("actions.done"), onPress: onClose }} onClose={onClose}
        bodyClassName={styles.sheetBody} data={{ "data-app-side-panel": appId }}>{body}</PhoneSheet>
    );
  }
  return (
    <aside className={styles.panel} role="complementary" aria-label={name || mark} data-app-side-panel={appId}
      style={hidden ? { display: "none" } : undefined} data-page-side-panel={hidden ? undefined : "docked"}>
      <div className={styles.header}>
        <span className={styles.title}>{name}</span>
        <span className={styles.mark}>{mark}</span>
      </div>
      {body}
    </aside>
  );
}

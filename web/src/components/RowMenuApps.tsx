import { NativeActionMenuItem, NativeMenuSeparator } from "@/lib/nativeActionMenu";
import { useTranslation } from "react-i18next";
import { appText } from "@/components/admin/administratorAppsApi";
import { AppMenuLines, appLinesFound } from "@/components/apps/AppMenuLines";
import { usePagesApps } from "@/components/apps/platformPageApps";
import { useProductPages } from "@/components/product/productPagesContext";
import { ServerAppsIcon } from "@/icons/leafen";
import type { Session } from "@/types";
import styles from "./RowMenu.module.css";

/**
 * The page menu's apps (docs/app-platform.md 2·10-1): the lines
 * apps add for pages, and, in the open page's own menu, each app with a
 * panel that opens beside the page, the line naming it as an app with the
 * app's name — the platform's apps with a panel too (usePagesApps). The
 * menu's search finds them by their words (appLinesFound).
 */
export function RowMenuApps({ session, pageId, query, onOpenPanel, onClose }: {
  session: Session;
  pageId: string;
  /** What the menu's search holds. */
  query: string;
  onOpenPanel?: (appId: string) => void;
  onClose(): void;
}) {
  const { t, i18n } = useTranslation("rowMenu");
  const product = useProductPages();
  const organizationId = product?.organizationId;
  const { plugins, platform } = usePagesApps(session, organizationId, Boolean(organizationId));
  const panels = appLinesFound(query, onOpenPanel ? [
    ...plugins.filter((app) => app.sidePanel && app.tenancyKey === `org:${organizationId}`)
      .map((app) => ({ key: app.installId, appId: app.appId, label: t("apps.openBeside", { app: appText(app.name, i18n.language) }) })),
    ...platform.filter((app) => app.sidePanel)
      .map((app) => ({ key: `platform:${app.id}`, appId: app.id, label: t("apps.openBeside", { app: app.name }) })),
  ] : [], (panel) => panel.label);
  return (
    <>
      <AppMenuLines menu="page" targetId={pageId} query={query} className={styles.item} dividerClassName={styles.divider}
        hintClassName={styles.itemHint} onDone={onClose} />
      {panels.length && !query.trim() ? <NativeMenuSeparator className={styles.divider} /> : null}
      {panels.map(({ key, appId, label }) => (
        <NativeActionMenuItem key={key} type="button" className={styles.item} data-menu-item role="menuitem"
          data-page-app-panel={appId} onClick={() => { onOpenPanel?.(appId); onClose(); }}>
          <ServerAppsIcon size="regular" aria-hidden="true" />
          <span>{label}</span>
        </NativeActionMenuItem>
      ))}
    </>
  );
}

import { Fragment, type ReactElement } from "react";
import { useTranslation } from "react-i18next";
import { appText } from "@/components/admin/administratorAppsApi";
import { useProductPages } from "@/components/product/productPagesContext";
import { ServerAppsIcon } from "@/icons/leafen";
import { appLineScore } from "@/lib/menuSearch";
import { NativeActionMenuItem } from "@/lib/nativeActionMenu";
import { useOptionalProductToast } from "@/lib/productToast";
import { runAppMenuAction } from "./appMenuAction";
import { runPlatformAppAction } from "./platformAppAction";
import { type PlatformPageApp, usePagesApps } from "./platformPageApps";
import type { UsableApp } from "@/appPlatformWire.generated";
import lineStyles from "./AppMenuLines.module.css";

/**
 * Which of an app's lines a menu's search finds, best first and in the
 * menu's order among equals: each by its name and its app's (appLineScore),
 * as the "/" menu finds an app's item. Untyped, all of them.
 */
export function appLinesFound<T>(query: string, lines: readonly T[], words: (line: T) => string): T[] {
  if (!query.trim().replace(/^\//u, "")) return [...lines];
  return lines.map((line, index) => ({ line, index, score: appLineScore(query, words(line)) }))
    .filter((found) => found.score > 0).sort((a, b) => b.score - a.score || a.index - b.index).map((found) => found.line);
}

/**
 * The lines apps add to a database row's or a page's "…" menu
 * (docs/app-platform.md 10-1): each named as the app names it,
 * with Leafen's "앱" mark and the app's name beside it so no app passes as
 * Leafen or another, running the app's action on that row or page. The
 * menu's search finds them as it finds its own (appLinesFound), after its
 * own rows. The platform's apps add theirs the same way (usePagesApps).
 *
 * Null where no app adds one: the menu parts the rows it is given
 * (menuOrder's "apps"), so a row that draws nothing would still get a
 * divider, and one of its own would double the menu's.
 */
export function useAppMenuLines({ menu, targetId, query = "", className, hintClassName, onDone }: {
  menu: "row" | "page";
  /** The page or row the actions run on; none where the menu takes no app's lines. */
  targetId: string | undefined;
  /** What the menu's search holds. */
  query?: string;
  className: string;
  hintClassName: string;
  /** Closes the menu once a line is chosen. */
  onDone(): void;
}): ReactElement | null {
  const { t, i18n } = useTranslation("common");
  const pages = useProductPages();
  const toast = useOptionalProductToast();
  const organizationId = pages?.organizationId;
  const { plugins, platform } = usePagesApps(pages?.session, organizationId, Boolean(organizationId && targetId));
  type Line = { key: string; id: string; action: string; label: string; appName: string; usable?: UsableApp; platform?: PlatformPageApp };
  const lines = appLinesFound(query, [
    ...plugins.filter((app) => app.tenancyKey === `org:${organizationId}`)
      .flatMap((app) => (app.menuActions ?? []).filter((line) => line.on.includes(menu)).map((line): Line => ({
        key: `${app.installId}:${line.key}`, id: `${app.appId}:${line.key}`, action: line.action, usable: app,
        label: appText(line.name, i18n.language), appName: appText(app.name, i18n.language) }))),
    ...platform.flatMap((app) => app.menuActions.filter((line) => line.on.includes(menu)).map((line): Line => ({
      key: `platform:${app.id}:${line.key}`, id: `${app.id}:${line.key}`, action: line.action, platform: app, label: line.name, appName: app.name }))),
  ], (line) => `${line.label} ${line.appName}`);
  if (lines.length === 0 || !targetId || !pages?.session) return null;
  const session = pages.session;
  return (
    <Fragment key="apps">
      {lines.map(({ key, id, action, usable, platform: platformApp, label, appName }) => (
        <NativeActionMenuItem key={key} type="button" className={className} data-menu-item role="menuitem"
          data-app-menu-line={id}
          onClick={() => {
            onDone();
            const place = menu === "row" ? "rowMenu" : "pageMenu";
            const notice = (message: string, tone: "default" | "success" | "error", open?: { label: string; onClick(): void }) =>
              open && toast ? toast.notify(message, tone, open) : pages.onStatus?.(message, tone);
            const running = (message: string) => {
              toast?.notify(message, "default", { label: t("appPlace.actionRunningDismiss"), onClick: () => {},
                autoDismissMs: null, dismissible: false }, "progress");
              return () => toast?.dismissMessage(message);
            };
            if (platformApp) {
              void runPlatformAppAction({ session, app: platformApp, action, label, t, input: { place }, notice, running,
                from: menu === "row" ? { row: targetId } : { page: targetId }, buttons: Boolean(toast) });
            } else if (usable) {
              void runAppMenuAction({ session, usable, action, label, t, language: i18n.language,
                input: { place, pageId: targetId }, notice, running });
            }
          }}>
          <ServerAppsIcon size="regular" aria-hidden="true" />
          <span>{label}</span>
          <span className={`${hintClassName} ${lineStyles.mark}`} data-app-menu-mark>
            {t(platformApp ? "appPlace.platformMarkNamed" : "appPlace.markNamed", { app: appName })}</span>
        </NativeActionMenuItem>
      ))}
    </Fragment>
  );
}

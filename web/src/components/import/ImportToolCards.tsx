import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import { ServerAppsIcon, Search } from "@/icons/leafen";
import { useOrganizationAdministered } from "@/lib/organizationAdministration";
import { useServerAdministrator } from "@/lib/serverAdministrator";
import { pushRoute } from "@/lib/router";
import { showInScreen } from "@/lib/scrollStartBeforePaint";
import { appText } from "../admin/administratorAppsApi";
import { useUsableAppList } from "../apps/useUsableApps";
import { useProductPages } from "../product/productPagesContext";
import { requestAddPlugin } from "../settings/addPluginRequest";
import { requestSettingsWindow } from "../settings/settingsWindowRequest";
import type { UsableApp, UsableAppImportSource } from "../../appPlatformWire.generated";
import type { Session } from "../../types";
import { ImportSourceCard } from "./ImportBrowse";
import { ToolImportWindow } from "./ToolImportWindow";
import { importToolIn } from "./vaultCards";
import { clearLeftBundlePlaces } from "./useToolImport";

// "다른 도구에서 가져오기":
// a card for each tool an installed app moves content from, named as the app
// names it with Leafen's "앱 · 〈앱〉" mark, and one more to find such apps —
// page plugins, which the organization's owner and admins find under its
// page plugins' "플러그인 추가", the server's administrator outside them at
// the head of Server admin › Apps, and anyone else among the apps they use.
// As the cards show, the places earlier moves from these tools left behind go.
// A card asked for from elsewhere — a chosen ZIP's way to its tool,
// an app's own page — opens its window as soon as the person has its app; an
// app asked for by itself comes into view with its cards.

/** A card asked for: its tool ("<app id>:<key>"), or an app's cards ("<app id>"), and the export to open it with. */
export type ImportToolAsked = { tool: string; file?: File };

export function ImportToolCards({ session, workspaceId, asked, onAskedTaken, onNavigate = pushRoute, onClosed }: {
  session: Session;
  workspaceId: string;
  asked?: ImportToolAsked | null;
  onAskedTaken?: () => void;
  /** Leaves the import screen for another place in Leafen. */
  onNavigate?: (path: string) => void;
  /** A card's window closed, which may have started a move. */
  onClosed?: () => void;
}) {
  const { t, i18n } = useTranslation(["importDialog", "common"]);
  const pages = useProductPages();
  const organizationId = pages?.organizationId;
  const { apps } = useUsableAppList(session, Boolean(organizationId));
  const administers = useOrganizationAdministered(session, organizationId) === true;
  const serverAdministrator = useServerAdministrator(session);
  const [open, setOpen] = useState<{ usable: UsableApp; source: UsableAppImportSource; file?: File } | null>(null);
  const tools = apps.filter((app) => app.tenancyKey === `org:${organizationId}`)
    .flatMap((usable) => (usable.importSources ?? []).map((source) => ({ usable, source })));
  const toolKeys = tools.map(({ usable, source }) => `${usable.appId}:${source.key}`).join("\n");
  useEffect(() => {
    if (!asked) return;
    const found = importToolIn(apps, organizationId, asked.tool);
    if (found) setOpen({ ...found, file: asked.file });
    else if (tools.some(({ usable }) => usable.appId === asked.tool)) {
      showInScreen(document.querySelector(`[data-import-tool-card^="${CSS.escape(asked.tool)}:"]`), "center");
    } else return;
    onAskedTaken?.();
    // The list read again as an app is installed brings the card.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [asked, toolKeys]);
  // Once as the cards first show for the workspace, before any card's window
  // takes a bundle: a session renewed later doesn't read the places again
  // while a window's move is under way.
  const sessionRef = useRef(session);
  sessionRef.current = session;
  const cleared = useRef("");
  useEffect(() => {
    if (!toolKeys || cleared.current === workspaceId) return;
    cleared.current = workspaceId;
    void clearLeftBundlePlaces(sessionRef.current, workspaceId, new Set(toolKeys.split("\n"))).catch(() => undefined);
  }, [toolKeys, workspaceId]);
  return (
    <>
      {tools.map(({ usable, source }) => (
        <ImportSourceCard key={`${usable.installId}:${source.key}`} icon={<ServerAppsIcon size="regular" aria-hidden="true" />}
          title={appText(source.name, i18n.language)} text={appText(source.description, i18n.language)}
          mark={t("common:appPlace.markNamed", { app: appText(usable.name, i18n.language) })}
          data={{ "data-import-tool-card": `${usable.appId}:${source.key}` }} onOpen={() => setOpen({ usable, source })} />
      ))}
      <ImportSourceCard icon={<Search size="regular" aria-hidden="true" />} title={t("importDialog:tools.findTitle")}
        text={tools.length ? t("importDialog:tools.findMore") : t("importDialog:tools.findFirst")}
        data={{ "data-import-tool-card": "find" }}
        onOpen={() => (administers ? requestAddPlugin()
          : serverAdministrator ? requestSettingsWindow({ section: "server-apps", part: "plugins" }) : onNavigate("/apps"))} />
      {open ? <ToolImportWindow usable={open.usable} source={open.source} file={open.file} session={session} workspaceId={workspaceId}
        onClose={() => { setOpen(null); onClosed?.(); }} /> : null}
    </>
  );
}

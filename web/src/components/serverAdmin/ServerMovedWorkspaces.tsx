import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { replaceRoute } from "@/lib/router";
import type { Session, Workspace } from "@/types";
import windowStyles from "@/components/settings/SettingsWindow.module.css";
import { administersOrganization } from "@/lib/organizationAdministration";

/**
 * The page's former list of every workspace on the server, come to by an old
 * address (/server/workspaces, ?section=workspaces): the list is each
 * organization's now, in its settings' Workspaces, for its owner and admins.
 * One who administers the organization of the workspace they came from goes
 * there; anyone else is told plainly that the list isn't theirs to see.
 */
export function ServerMovedWorkspaces({ session, workspace }: { session: Session; workspace: Workspace | null | undefined }) {
  const { t } = useTranslation("serverConsole");
  const [refused, setRefused] = useState(false);
  useEffect(() => {
    if (workspace === undefined) return undefined;
    const organizationId = workspace?.organizationId ?? "";
    if (!organizationId) {
      setRefused(true);
      return undefined;
    }
    let current = true;
    void api.listOrganizations(session).then((list) => {
      if (!current) return;
      if (administersOrganization(list.organizations, organizationId)) replaceRoute("/settings/organization?part=workspaces");
      else setRefused(true);
    }, () => { if (current) setRefused(true); });
    return () => { current = false; };
  }, [session, workspace]);
  if (!refused) return null;
  return (
    <div className={windowStyles.content} data-server-workspaces-moved>
      <h2 className={windowStyles.title}>{t("moved.workspacesTitle")}</h2>
      <p className={windowStyles.subtitle}>{t("moved.workspacesBody")}</p>
    </div>
  );
}

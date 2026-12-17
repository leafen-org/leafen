import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { ListNotice } from "@/components/settings/SettingsRowNotice";
import { replaceRoute } from "@/lib/router";
import { userFailureText } from "@/lib/settingsErrors";
import type { Session, Workspace } from "@/types";
import windowStyles from "@/components/settings/SettingsWindow.module.css";
import { administersOrganization } from "@/lib/organizationAdministration";

/**
 * The page's former list of every workspace on the server, come to by an old
 * address (/server/workspaces, ?section=workspaces): the list is each
 * organization's now, in its settings' Workspaces, for its owner and admins.
 * One who administers the organization of the workspace they came from goes
 * there; anyone else is told plainly that the list isn't theirs to see. A
 * read that failed — the person's workspaces (`failure`, read again by
 * `onReadAgain`) or their organizations — is no answer: it says so with a way
 * to read again, not that the list isn't theirs.
 */
export function ServerMovedWorkspaces({ session, workspace, failure, onReadAgain }: {
  session: Session; workspace: Workspace | null | undefined; failure?: unknown; onReadAgain?: () => void;
}) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const [refused, setRefused] = useState(false);
  const [failed, setFailed] = useState<unknown>(null);
  const [attempt, setAttempt] = useState(0);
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
      setFailed(null);
      if (administersOrganization(list.organizations, organizationId)) replaceRoute("/settings/organization?part=workspaces");
      else setRefused(true);
    }, (cause: unknown) => { if (current) setFailed(cause ?? new Error("The organizations weren't read.")); });
    return () => { current = false; };
  }, [session, workspace, attempt]);
  const unread = workspace === undefined ? failure : failed;
  if (!refused && unread) {
    return (
      <div className={windowStyles.content} data-server-workspaces-moved>
        <h2 className={windowStyles.title}>{t("moved.workspacesTitle")}</h2>
        <ListNotice role="alert" data-server-workspaces-moved-read-failed
          onRetry={() => (workspace === undefined ? onReadAgain?.() : setAttempt((count) => count + 1))}>
          {userFailureText(unread, t("moved.readFailed"), t("common:labels.reference"))}
        </ListNotice>
      </div>
    );
  }
  if (!refused) return null;
  return (
    <div className={windowStyles.content} data-server-workspaces-moved>
      <h2 className={windowStyles.title}>{t("moved.workspacesTitle")}</h2>
      <p className={windowStyles.subtitle}>{t("moved.workspacesBody")}</p>
    </div>
  );
}

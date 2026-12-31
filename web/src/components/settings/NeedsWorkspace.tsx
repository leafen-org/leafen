import { useTranslation } from "react-i18next";
import { PAGES_PATH } from "@/lib/pagesEntrance";
import { pushRoute } from "@/lib/router";
import { useNoWorkspaceOffer } from "@/lib/workspaceAllowedEmailDomains";
import type { Session } from "@/types";
import { styles } from "./workspaceSettingsOverviewStyles";

/**
 * Where something takes a workspace and the person is in none: what it is
 * for, that this is why it can't be made now, and the way to a workspace —
 * the pages' start, which offers one to make or to join. Where neither is
 * theirs to do, an invitation is waited for, and no button promises more.
 */
export function NeedsWorkspace({ session, what, onNavigate }: {
  session: Session;
  what: "mcpToken" | "accessToken";
  /** Goes there closing the window this is in; without one, the page goes. */
  onNavigate?: (path: string) => void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "sidebar", "homeView"]);
  const offer = useNoWorkspaceOffer(session, true);
  return (
    <div className={styles.plainGroup} data-needs-workspace={what}>
      <div className={styles.securityRow}>
        <div className={styles.securityInstruction}>
          <span>{t(`needsWorkspace.${what}`)}</span>
          <span>{t(offer?.creationRestricted && !offer.workspaces.length ? "needsWorkspace.invited" : "needsWorkspace.then")}</span>
        </div>
        {offer && (!offer.creationRestricted || offer.workspaces.length > 0) ? (
          <button type="button" className={styles.secondaryButton} onClick={() => (onNavigate ?? pushRoute)(PAGES_PATH)} data-needs-workspace-open>
            {t(offer.creationRestricted ? "homeView:noWorkspaceJoin" : "sidebar:profiles.createOrJoinWorkspace")}
          </button>
        ) : null}
      </div>
    </div>
  );
}

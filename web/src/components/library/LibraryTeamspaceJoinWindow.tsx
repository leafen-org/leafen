import { useMemo, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { DotsHorizontal } from "@/icons/leafen";
import { TeamspaceWindow } from "@/components/page/TeamspaceWindow";
import { useTeamspaceCrumbJoin } from "@/components/page/useTeamspaceCrumbJoin";
import teamspaceStyles from "@/components/page/TopBarTeamspace.module.css";
import { rootTreePages } from "@/components/sidebar/pageTreeModel";
import { TeamspaceJoinButton } from "@/components/teamspace/TeamspaceJoinButton";
import { teamspaceLeaveLock, type DialogTeamspace } from "@/components/teamspace/teamspaceDialogModel";
import { useRouter } from "@/lib/router";
import { useKeptTeamspaces } from "@/lib/workspaceTeamspaces";
import type { Page, Session } from "@/types";

// Over the library, as the page path's teamspace window over a page.
const WINDOW_LAYER = 130;

/**
 * A touch screen's way in to a teamspace the reader may join, from its name
 * in the library's "팀스페이스 더 보기": the teamspace's window, its
 * "참여하기" or "요청" on the head's right, its "⋯" its settings and its top
 * pages under it (TeamspaceWindow). A teamspace with no pages would
 * otherwise leave a touch screen no way in; its name opens the window.
 */
export function LibraryTeamspaceJoinWindow({ anchor, session, teamspace, pages, onManage, onClose }: {
  anchor: RefObject<HTMLElement | null>;
  session: Session;
  teamspace: DialogTeamspace;
  /** The workspace's pages, of which the window lists the teamspace's top ones. */
  pages: readonly Page[];
  onManage(teamspaceId: string, invite: boolean): void;
  onClose(): void;
}) {
  const { t } = useTranslation("topBar");
  const router = useRouter();
  const kept = useKeptTeamspaces(session.user.id, teamspace.workspaceId);
  const joining = useTeamspaceCrumbJoin(session, teamspace.workspaceId, kept);
  const [asking, setAsking] = useState(false);
  const topPages = useMemo(() => rootTreePages(pages).filter((item) => item.teamspaceId === teamspace.id), [pages, teamspace.id]);
  return (
    <TeamspaceWindow anchor={anchor} teamspace={teamspace} memberCount={teamspace.summary.memberCount} layer={WINDOW_LAYER}
      holdOpen={asking} pages={topPages} onClose={onClose}
      onGo={(href) => { onClose(); router.push(href); }}
      more={(
        <button type="button" className={teamspaceStyles.settings} aria-label={t("teamspaceSettingsAndMembers")}
          data-icon-tip={t("teamspaceSettingsAndMembers")} data-tip-on-focus
          onClick={() => { onClose(); onManage(teamspace.id, false); }}>
          <DotsHorizontal size="small" aria-hidden="true" />
        </button>
      )}
      place={(
        <TeamspaceJoinButton teamspace={teamspace} leaveLock={teamspaceLeaveLock(teamspace, teamspace.summary.ownerCount)} busy={joining.busy}
          onJoin={() => void joining.join(teamspace)} onRequest={(message) => joining.request(teamspace, message)}
          onLeave={() => void joining.leave(teamspace)} onAskingChange={setAsking} />
      )} />
  );
}

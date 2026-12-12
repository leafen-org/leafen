package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page of an open teamspace may stop letting everyone else in the
// workspace in, as general access "초대받은 사용자만" does there: after
// "변경 후 연결 해제", only the workspace-wide access goes — the teamspace's
// owners and members keep their roles, the page's own shares stay — and the
// page no longer follows the teamspace's default, which "설정 복원" gives it
// again. The page holds that as the third of its teamspace roles
// (page_teamspace_roles.go), the role of everyone outside the teamspace:
// none, where the teamspace's own role is any other. A page under it follows
// it, as it follows its owners' and members' roles there.

// pageTeamspaceGroupEveryone names, in a teamspace_role change, everyone in
// the workspace outside the teamspace, whom an open teamspace lets in.
const pageTeamspaceGroupEveryone = "everyone"

// pageTeamspaceOutsideRole is the role everyone in the workspace outside a
// teamspace has on a page of it: the page's own where its sharing sets one,
// else the teamspace's (none for a closed or private one).
func pageTeamspaceOutsideRole(app core.App, workspaceID string, teamspace storedTeamspace, pageID string) (string, error) {
	roles, held, err := pageTeamspaceRoles(app, workspaceID, teamspace.ID, pageID)
	if err != nil || !held || roles.OpenRole == "" {
		return teamspaceOutsideRole(teamspace), err
	}
	return roles.OpenRole, nil
}

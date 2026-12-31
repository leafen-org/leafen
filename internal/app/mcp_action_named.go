package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/meant"
)

// What an action is called, which its question says first and by which a yes
// for an hour goes (meant.Hour): one that opens a page to the web, hands its
// ownership on or takes someone's access away has a name of its own, whatever
// route it goes by and whatever else that route does. Whom it is done to and
// how much they may then do are its question's to say and never its name's.
// An action that does two things is called by the one that opens more.

// mcpActionBodyPicks name what a route does by what its body sends besides
// an action of its own (mcpActionBodyLines, mcpActionBodyNames), where that
// makes it another thing: false with no words for one its action names, and
// with the route's where the body doesn't say which, which the route refuses.
var mcpActionBodyPicks = map[string]func(sent mcpActionPicked, language string) (meant.Line, bool){
	"POST /pages/{pageId}/public-mutations": func(sent mcpActionPicked, _ string) (meant.Line, bool) {
		switch {
		case sent.Action == publicMutationActionSetWebSharing && sent.Enabled == nil:
			return meant.PagesChangesWebSharing, false
		case sent.Action == publicMutationActionSetWebSharing:
			return webSharing(*sent.Enabled), true
		case sent.Action == publicMutationActionGrantPermission && sent.PrincipalType == publicMutationPrincipalWorkspace:
			return meant.PagesSharesWithWorkspace, true
		}
		return meant.Line{}, false
	},
	"POST /pages/{pageId}/share-inheritance": func(sent mcpActionPicked, _ string) (meant.Line, bool) {
		none := sent.Role == "" || sent.Role == teamspacePageRoleNone
		switch sent.Action {
		case pageShareInheritanceRelink, pageShareInheritanceDetach:
			return meant.PagesChangesInheritedShares, true
		case pageShareInheritanceWebRole:
			return webSharing(!none), true
		case pageShareInheritanceUnlink, pageShareInheritanceTeamspace, pageShareInheritanceTeamspacePerson, pageShareInheritancePrivateOwner:
			if none {
				return meant.PagesRemovesAccess, true
			}
			return meant.PagesChangesAccess, true
		}
		return meant.Line{}, false
	},
	"POST /take-links": func(sent mcpActionPicked, language string) (meant.Line, bool) {
		if sent.Follow != nil && *sent.Follow {
			return mcpWords{"다른 리펜에서 가져가게 하고, 고친 것도 바로 나가게 하기", "Let other Leafens take this, with every later change"}.line(language), true
		}
		return mcpActionNames["POST /take-links"].line(language), true
	},
	"POST /take-links/{linkId}/renew": func(sent mcpActionPicked, language string) (meant.Line, bool) {
		switch {
		case sent.Follow == nil:
			return mcpActionNames["POST /take-links/{linkId}/renew"].line(language), true
		case *sent.Follow:
			return mcpWords{"가져가게 하는 링크에 고친 것도 바로 나가게 하기", "Give every later change to other Leafens by a link"}.line(language), true
		}
		return mcpWords{"가져가게 하는 링크를 지금 것으로 굳히기", "Keep a link other Leafens take things by at what’s there now"}.line(language), true
	},
	"PUT /workspaces/{workspaceId}/members/{userId}/owner": func(sent mcpActionPicked, language string) (meant.Line, bool) {
		if sent.Owner {
			return mcpWords{"워크스페이스 소유자로 지정", "Make someone a workspace owner"}.line(language), true
		}
		return mcpWords{"멤버의 역할 바꾸기", "Change a member’s role"}.line(language), true
	},
	"PATCH /admin/accounts/{accountId}/state": func(sent mcpActionPicked, language string) (meant.Line, bool) {
		if sent.Status == administratorAccountStatusDisabled {
			return mcpWords{"계정 비활성화", "Disable an account"}.line(language), true
		}
		return mcpWords{"계정 복원", "Restore an account"}.line(language), sent.Status == administratorAccountStatusActive
	},
	"PUT /admin/accounts/{accountId}/administrator": func(sent mcpActionPicked, language string) (meant.Line, bool) {
		if sent.Administrator {
			return mcpWords{"관리자로 지정", "Make someone an admin"}.line(language), true
		}
		return mcpWords{"관리자에서 해제", "Remove someone as admin"}.line(language), true
	},
}

// mcpActionPicked are the fields those bodies are told apart by.
type mcpActionPicked struct {
	Action        string `json:"action"`
	Enabled       *bool  `json:"enabled"`
	PrincipalType string `json:"principalType"`
	PermissionID  string `json:"permissionId"`
	Role          string `json:"role"`
	Owner         bool   `json:"owner"`
	Status        string `json:"status"`
	Administrator bool   `json:"administrator"`
	Follow        *bool  `json:"follow"`
}

func webSharing(on bool) meant.Line {
	if on {
		return meant.PagesSharesToWeb
	}
	return meant.PagesStopsWebSharing
}

// mcpActionCalled is what the action does, and whether that names all of it:
// false for a route whose body picks what it does, where the body picks
// nothing known, and for one with no words of its own.
func mcpActionCalled(operation string, body []byte, language string) (meant.Line, bool) {
	sent := mcpActionPicked{}
	readable := readUserKeyBodyInto(body, &sent) == nil
	picks, byBody := mcpActionBodyPicks[operation]
	if byBody && readable {
		if line, whole := picks(sent, language); line.In(language) != "" {
			return line, whole
		}
	}
	action := mcpActionBodyAction(body)
	lines, byLine := mcpActionBodyLines[operation]
	if line, found := lines[action]; found {
		return line, true
	}
	names, byName := mcpActionBodyNames[operation]
	if words, found := names[action]; found {
		return words.line(language), true
	}
	whole := !byBody && !byLine && !byName
	if line, found := mcpActionLines[operation]; found {
		return line, whole
	}
	if words, found := mcpActionNames[operation]; found {
		return words.line(language), whole
	}
	if words, found := mcpActionFamilyNames[mcpActionFamily(operation)]; found {
		return words.line(language), false
	}
	return meant.Plain(operation), false
}

// mcpActionName is what the action does, in the language.
func mcpActionName(operation string, body []byte, language string) string {
	line, _ := mcpActionCalled(operation, body, language)
	return line.In(language)
}

// mcpRequestCalled is mcpActionCalled of a request a person is asked about, by
// what it is done to besides what its body says: a share of one database of
// the page, everyone's in the workspace raised, the person themself, and what
// it opens (opened).
func mcpRequestCalled(app core.App, personID, operation, preview string, opened pageOpening, language string) (meant.Line, bool) {
	if opened.widens() {
		return opened.does(), true
	}
	path, body := mcpActionRequestParts(preview)
	line, whole := mcpActionCalled(operation, body, language)
	switch mcpActionBodyAction(body) {
	case publicMutationActionGrantPermission:
		if mcpActionSharedDatabase(operation, preview) != "" && line.Means == meant.PagesSharesPage.Means {
			line = meant.PagesSharesDatabase
		}
	case publicMutationActionUpdatePermission:
		// dropped read: unread, the share may be everyone's, so its person is asked this once with no hour
		if raises, err := raisesWorkspaceShare(app, body); err != nil {
			whole = false
		} else if raises {
			line = meant.PagesSharesWithWorkspace
		}
	}
	// Done to the person themself, the action is what that does.
	if self, named := mcpActionSelfNames[operation]; named && slices.Contains(mcpActionPathValues(operation, path), [2]string{"userId", personID}) {
		line = self.line(language)
	}
	return line, whole
}

// raisesWorkspaceShare says whether a change of a page's share lets everyone
// in the workspace do more with it than they may now.
func raisesWorkspaceShare(app core.App, body []byte) (bool, error) {
	sent := mcpActionPicked{}
	if readUserKeyBodyInto(body, &sent) != nil || sent.PermissionID == "" {
		return false, nil
	}
	roles := []string{}
	err := app.DB().NewQuery(`SELECT [[role]] FROM {{leafen_page_permissions}} WHERE [[id]]={:id} AND [[principal_type]]={:workspace}`).
		Bind(dbx.Params{"id": sent.PermissionID, "workspace": publicMutationPrincipalWorkspace}).Column(&roles)
	return slices.ContainsFunc(roles, func(now string) bool { return shareRoleRank(sent.Role) > shareRoleRank(now) }), err
}

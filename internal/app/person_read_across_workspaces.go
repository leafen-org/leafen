package app

import (
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A read across a person's workspaces — My tasks by when they are due
// (database_my_tasks_across.go), a tab of the inbox such as its unread
// mentions (notification_inbox_across.go) — answers in one call what each
// workspace's own route answers for it, so an app or an agent that tells a
// person what is on their plate everywhere makes one call, not two a
// workspace (2026-12-14: the Daily Briefing reached 90 workspaces in the
// 200 calls a run of it makes). It covers the workspaces named
// (?workspaceId=, once for each), or else every one the caller reaches: a
// browser's, each workspace of the person's; a key's — an agent's, or an
// app's acting as its person —, those it was let reach, held to those whose
// organizations take it now, as each workspace's own route holds a key
// (userKeyPolicyDenial); a page plugin's, those it was granted. Each is
// read as its own route reads it, by the person's role there, and one they
// can't read now, or that the caller doesn't reach, is named unreached
// rather than refusing the others.

// acrossWorkspacesMost is how many workspaces a read across them names at most.
const acrossWorkspacesMost = 500

// acrossWorkspace is a workspace a read across them covers.
type acrossWorkspace struct {
	ID   string `db:"id"`
	Name string `db:"name"`
}

// readAcrossWorkspaces is the workspaces a read across them covers, by name
// and then ID, and those named that it doesn't; too many named is refused
// as invalid says.
func readAcrossWorkspaces(event *core.RequestEvent, personID string, invalid error) ([]acrossWorkspace, []string, error) {
	named := event.Request.URL.Query()["workspaceId"]
	if len(named) > acrossWorkspacesMost {
		return nil, nil, refuseFields(invalid, apiErrorField{Name: "?workspaceId",
			Problem: "workspaceId names at most 500 workspaces, the parameter once for each (?workspaceId=…&workspaceId=…)"})
	}
	reach, err := acrossWorkspaceReach(event, personID)
	if err != nil {
		return nil, nil, err
	}
	covered, unreached := reach, []string{}
	if len(named) > 0 {
		covered = []string{}
		for _, raw := range named {
			id := strings.TrimSpace(raw)
			switch {
			case id == "" || slices.Contains(covered, id) || slices.Contains(unreached, id):
			case slices.Contains(reach, id):
				covered = append(covered, id)
			default:
				unreached = append(unreached, id)
			}
		}
	}
	workspaces := []acrossWorkspace{}
	if len(covered) > 0 {
		ids := make([]any, len(covered))
		for index, id := range covered {
			ids[index] = id
		}
		if err := event.App.DB().Select("id", "name").From(workspacesCollection).Where(dbx.In("id", ids...)).
			OrderBy("name", "id").All(&workspaces); err != nil {
			return nil, nil, err
		}
	}
	for _, id := range covered {
		if !slices.ContainsFunc(workspaces, func(workspace acrossWorkspace) bool { return workspace.ID == id }) {
			unreached = append(unreached, id)
		}
	}
	return workspaces, unreached, nil
}

// acrossWorkspaceReach is every workspace the caller reaches.
func acrossWorkspaceReach(event *core.RequestEvent, personID string) ([]string, error) {
	key, keyed := userKeyOf(event)
	if !keyed {
		return userKeyPersonWorkspaces(event.App, personID)
	}
	// An organization decides on page plugins through their grants, not its key policy.
	if key.pagePlugin() {
		return slices.Clone(key.WorkspaceIDs), nil
	}
	madeAt, endsAt, err := userKeyLife(event.App, key)
	if err != nil {
		return nil, err
	}
	taking, _, err := organizationKeyTaking(event.App, key.WorkspaceIDs, madeAt, endsAt)
	return taking, err
}

// noteAcrossWorkspacesRead keeps what a key's read across workspaces read
// in each, as a read in one of them keeps it: the workspaces an agent's
// connection worked in, and an app's reads of its person's data.
func noteAcrossWorkspacesRead(event *core.RequestEvent, read []string) {
	key, keyed := userKeyOf(event)
	if !keyed {
		return
	}
	noteUserKeyWorkedIn(event, key, read)
	if key.pagePlugin() && !key.AppAccount {
		for _, workspaceID := range read {
			appReadRecorder(key, userKeyPlaceWorkspaceParam, workspaceID, time.Now())
		}
	}
}

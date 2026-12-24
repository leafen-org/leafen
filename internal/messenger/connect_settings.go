package messenger

import (
	"context"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// What a workspace lets go to other organizations (관리 › 권한, the rows for
// other organizations): canvases and lists of shared channels — made, shared
// and seen there — files uploaded or shared into them, direct messages with
// organizations not yet connected, and members found by email. Each is asked
// where it would cross: of the caller's workspace on its own server, and of the
// channel's on the host.

// connectKind is what a method on a shared channel's tabs or canvases
// carries across: "canvases", "lists", or "" for tabs alone.
func connectKind(method string) string {
	switch {
	case strings.HasPrefix(method, "canvases.") || method == "conversations.canvases.create":
		return "canvases"
	case strings.HasPrefix(method, "slackLists."):
		return "lists"
	}
	return ""
}

// connectLets says whether a workspace lets that kind cross ("connect":
// sharing with other servers at all).
func (w *web) connectLets(ctx context.Context, me caller, workspace, kind string) bool {
	set, err := settingsOf(ctx, me.data, workspace)
	if err != nil {
		return false
	}
	if !set.ConnectOn {
		return false
	}
	switch kind {
	case "canvases":
		return set.ConnectCanvases
	case "lists":
		return set.ConnectLists
	case "files":
		return set.ConnectFiles
	case "findable":
		return set.ConnectFindable
	case "dms":
		if !set.ConnectDMs {
			return false
		}
		switch set.ConnectDMsWho {
		case "admins":
			return w.isAdminCaller(ctx, me)
		case "admins_and":
			if w.isAdminCaller(ctx, me) || slices.Contains(set.ConnectDMsChosen, me.user.ID) {
				return true
			}
			in, err := me.data.InAnyUsergroup(ctx, me.workspace.Org, me.user.PK, set.ConnectDMsChosen)
			return err == nil && in
		case "owners":
			person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
			return err == nil && (person.Role == "owner" || person.Role == "primary_owner")
		}
		return true
	}
	return true
}

// refuseAcross refuses what a workspace keeps inside it.
func (w *web) refuseAcross(ctx context.Context, me caller, workspace, kind string) error {
	if kind != "" && !w.connectLets(ctx, me, workspace, kind) {
		return slackapi.Refuse("restricted_action")
	}
	return nil
}

// mayMakeGroupPrivate refuses making a group direct message with people of
// other organizations a private channel where the caller's workspace keeps
// it one (changing it to a private channel shared with them).
func (w *web) mayMakeGroupPrivate(ctx context.Context, me caller) error {
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return err
	}
	if set.ConnectGroupPrivate == "off" || set.ConnectGroupPrivate == "" && set.ConnectApproval {
		return slackapi.Refuse("restricted_action")
	}
	return nil
}

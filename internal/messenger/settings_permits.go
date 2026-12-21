package messenger

import (
	"context"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What the Permissions tab's lines and the canvas and list settings keep
// from whom, as each place that does it asks (settings.go keeps them).

// analyticsReader is who reads a workspace's analytics (Slack's "Workspace
// analytics"): its administrators; its members but guests while the
// workspace lets them. Each member's own figures (perPerson) are its
// administrators' alone, while member analytics is on.
func (w *web) analyticsReader(ctx context.Context, call *slackapi.Call, perPerson bool) (caller, error) {
	me, err := w.adminIn(ctx, call)
	if err == nil || perPerson {
		if err == nil && perPerson {
			set, err := settingsOf(ctx, me.data, me.workspace.ID)
			if err == nil && !set.MemberAnalytics {
				err = slackapi.Refuse("feature_not_enabled")
			}
			return me, err
		}
		return me, err
	}
	if me, err = w.people.member(ctx, call); err != nil {
		return me, err
	}
	if team := arg(call, "team_id"); team != "" && team != me.workspace.ID {
		return me, slackapi.Refuse("not_an_admin")
	}
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return me, err
	}
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return me, err
	}
	if set.StatsAdminsOnly || strings.HasSuffix(person.Role, "_guest") {
		return me, slackapi.Refuse("not_an_admin")
	}
	return me, nil
}

// mayPublish refuses whoever may not publish a workflow here: a guest; one
// not an administrator while they alone may; one neither chosen nor in a
// chosen user group while some are.
func (w *web) mayPublish(ctx context.Context, me caller) error {
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return err
	}
	if strings.HasSuffix(person.Role, "_guest") {
		return slackapi.Refuse("restricted_action")
	}
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil || set.Publish == "all" || isAdmin(person.Role) {
		return err
	}
	if set.Publish == "chosen" {
		if slices.Contains(set.Publishers, me.user.ID) {
			return nil
		}
		if in, err := me.data.InAnyUsergroup(ctx, me.workspace.Org, me.user.PK, set.Publishers); err != nil || in {
			return err
		}
	}
	return slackapi.Refuse("restricted_action")
}

// workflowMessageRight says whether a person may edit (or delete) what a
// workflow posted, by the workspace's rule: its managers, or nobody.
func (w *web) workflowMessageRight(ctx context.Context, me caller, message store.Stored, deleting bool) (bool, error) {
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return false, err
	}
	if rule := map[bool]string{false: set.WorkflowEdits, true: set.WorkflowDeletes}[deleting]; rule != "managers" {
		return false, nil
	}
	workflow, err := me.data.WorkflowByID(ctx, message.Bot)
	if err != nil {
		return false, nil
	}
	role, err := me.data.WorkflowRole(ctx, workflow, me.user.PK)
	return role == "manager", err
}

// postedByWorkflow says whether a message is one a workflow posted.
func postedByWorkflow(message store.Stored) bool {
	return message.Subtype == "bot_message" && strings.HasPrefix(message.Bot, "Wf")
}

// fieldsAddedBy refuses an administrator who may not add profile fields: one
// not an owner while the workspace keeps them to its owners.
func (w *web) fieldsAddedBy(ctx context.Context, me caller) error {
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil || set.ProfileFields != "owners" {
		return err
	}
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err == nil && person.Role != "owner" && person.Role != "primary_owner" {
		err = slackapi.Refuse("restricted_action")
	}
	return err
}

// versionsAllowed refuses a canvas's earlier versions where the workspace
// keeps them from its editors (Slack's "Canvas" setting).
func (w *web) versionsAllowed(ctx context.Context, me caller) error {
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err == nil && !set.CanvasVersions {
		err = slackapi.Refuse("restricted_action")
	}
	return err
}

// shareAllowed refuses sharing a canvas or a list by one not its owner,
// where the workspace keeps that to owners.
func (w *web) shareAllowed(ctx context.Context, me caller, file store.File) error {
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil || file.User == me.user.PK {
		return err
	}
	// Another organization's people open what is shared with them, and
	// share it on to no one, as Slack's.
	if me.remote != "" || file.OwnerShares || file.Filetype == store.CanvasFiletype && set.CanvasOwnerShares || file.Filetype == store.ListFiletype && set.ListOwnerShares {
		return slackapi.Refuse("restricted_action")
	}
	return nil
}

// givesAtTop says whether one who puts a canvas or a list at the top of a
// conversation — a tab, a line of a folder — gives it to the conversation's
// people, as sharing it with the conversation does: one who edits it and may
// share it does. One who only reads it, or whom its owner or the workspace
// keeps from sharing it (shareAllowed), puts it there for whoever may open
// it already, as Slack's others ask its owner for access then.
func (w *web) givesAtTop(ctx context.Context, me caller, file store.File, access string) (bool, error) {
	if access != "write" && access != "owner" {
		return false, nil
	}
	err := w.shareAllowed(ctx, me, file)
	if refusal := (&slackapi.Error{}); errors.As(err, &refusal) {
		return false, nil
	}
	return err == nil, err
}

// listsAllowed refuses making and changing lists where the workspace's
// members may only read them (Slack's "Lists" turned off).
func (w *web) listsAllowed(ctx context.Context, me caller) error {
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err == nil && !set.ListsMade {
		err = slackapi.Refuse("restricted_action")
	}
	return err
}

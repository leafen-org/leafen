package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// Account types, as Slack's 역할 및 권한 › 계정 유형 table: what each kind
// of account may do, row by row, in the original's order. A row's answer
// is read from where the messenger decides it — the workspace's rules
// (rules.go) and settings (settings.go), and what a guest may do
// (guests.go) —, so the table says what is so. A row the administrators
// change names the rule or setting it changes (written by admin.rules.set
// and admin.settings.set, as on the Permissions tab) and the kinds whose
// box it is; the workspace's primary owner keeps every right. Rows for
// what Leafen has not — moving to Grid, Slackbot's skills, a channel's
// email address — are left out.

// accountKinds are the table's columns, in Slack's order.
var accountKinds = []string{"single_channel_guest", "multi_channel_guest", "member", "admin", "owner", "primary_owner"}

// accountRow is one row: who may, and what changes it.
type accountRow struct {
	Key string `json:"key"`
	// Allowed are the kinds that may.
	Allowed []string `json:"allowed"`
	// Rule or Setting is what an administrator's change writes; Kinds the
	// boxes it changes.
	Rule    string   `json:"rule,omitempty"`
	Setting string   `json:"setting,omitempty"`
	Kinds   []string `json:"editable,omitempty"`
}

var (
	ownersUp  = []string{"owner", "primary_owner"}
	adminsUp  = []string{"admin", "owner", "primary_owner"}
	membersUp = []string{"member", "admin", "owner", "primary_owner"}
	allKinds  = accountKinds
)

// accountRows are the table as the workspace's rules and settings have it.
func accountRows(set rules, settled settings) []accountRow {
	// who is the kinds a rule of "all" (full members) or "admins" lets.
	who := func(rule string) []string {
		if rule == "admins" {
			return adminsUp
		}
		return membersUp
	}
	privateMakers := membersUp
	if settled.GuestPrivate {
		privateMakers = append([]string{"multi_channel_guest"}, membersUp...)
	}
	member := []string{"member"}
	// @channel and @here are everyone's, guests' too, unless the rule keeps
	// them (with @everyone) to the administrators.
	atChannel := allKinds
	if set.Everyone == "admins" {
		atChannel = adminsUp
	}
	return []accountRow{
		{Key: "guest_invite_requests", Allowed: adminsUp},
		{Key: "guest_to_member", Allowed: adminsUp},
		{Key: "public_message_activity", Allowed: adminsUp},
		{Key: "create_public_channel", Allowed: membersUp},
		{Key: "remove_from_public_channel", Allowed: adminsUp},
		{Key: "public_to_private", Allowed: adminsUp},
		{Key: "group_dm_to_private", Allowed: membersUp},
		{Key: "member_to_guest", Allowed: adminsUp},
		{Key: "create_private_channel", Allowed: privateMakers, Setting: "guests_create_private_channels", Kinds: []string{"multi_channel_guest"}},
		{Key: "remove_from_private_channel", Allowed: membersUp},
		{Key: "private_to_public", Allowed: ownersUp},
		{Key: "manage_permissions", Allowed: adminsUp},
		{Key: "disable_usergroups", Allowed: who(set.Groups)},
		{Key: "create_usergroups", Allowed: who(set.Groups), Rule: "groups", Kinds: member},
		{Key: "edit_usergroups", Allowed: who(set.Groups)},
		{Key: "delete_emoji", Allowed: adminsUp},
		{Key: "add_emoji", Allowed: who(set.Emoji), Rule: "emoji", Kinds: member},
		{Key: "delete_app_messages", Allowed: adminsUp},
		{Key: "manage_private_channels", Allowed: []string{"primary_owner"}},
		{Key: "invite_guests", Allowed: adminsUp},
		{Key: "update_full_name", Allowed: allKinds},
		{Key: "edit_automated_messages", Allowed: who(set.AutoReplies), Rule: "auto_replies", Kinds: member},
		{Key: "delete_own_messages", Allowed: who(set.Deletes), Rule: "deletes", Kinds: member},
		{Key: "manage_public_channels", Allowed: adminsUp},
		{Key: "edit_channel_properties", Allowed: adminsUp},
		{Key: "edit_channel_tabs", Allowed: allKinds},
		{Key: "archive_channel", Allowed: membersUp},
		{Key: "unarchive_channel", Allowed: membersUp},
		{Key: "delete_channel", Allowed: adminsUp},
		{Key: "manage_channel_workflows", Allowed: membersUp},
		{Key: "edit_posting_permissions", Allowed: membersUp},
		{Key: "use_at_channel", Allowed: atChannel},
		{Key: "use_at_everyone", Allowed: who(set.Everyone), Rule: "everyone", Kinds: member},
		{Key: "list_templates", Allowed: membersUp},
		{Key: "canvas_templates", Allowed: membersUp},
		{Key: "team_templates", Allowed: membersUp},
		{Key: "update_display_name", Allowed: allKinds},
		{Key: "edit_profile_photo", Allowed: allKinds},
	}
}

func (w *web) accountTypesList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	set, err := rulesOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	settled, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"kinds": accountKinds, "permissions": accountRows(set, settled)}, nil
}

package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// settings are a workspace's Settings tab in Slack's settings and
// permissions (the rules beside them, rules.go, are its Permissions tab):
// whether an author and a mention show a person's full name or their display
// name; who sees a member's email address on their profile; whether pronouns
// show; what a display name should be; the do-not-disturb hours of one who
// set none (store.fillWorkspaceDnd); and whether joining and leaving a big
// public channel is said in it (store.JoinLineSaid). One never set is as
// Slack's begins.
type settings struct {
	RealNames           bool `json:"display_real_names"`
	RealNamesInMentions bool `json:"display_real_names_in_mentions"`
	// Emails is who sees a member's email address on their profile: "none",
	// "members" (the workspace's members and guests) or "everyone" (theirs
	// and the people of organizations it is connected with). Apps and the
	// API read them as before, as Slack's.
	Emails   string `json:"display_email_addresses"`
	Pronouns bool   `json:"allow_display_pronouns"`
	// NameGuidelines are the workspace's own words for a display name; ""
	// keeps Slack's.
	NameGuidelines string `json:"custom_username_policy"`
	Dnd            bool   `json:"dnd_enabled"`
	DndStart       string `json:"dnd_start_hour"`
	DndEnd         string `json:"dnd_end_hour"`
	JoinLeave      bool   `json:"show_join_leave"`
	// WorkflowExport lets a workflow's managers save it as a file (Slack's
	// "Workflow export").
	WorkflowExport bool `json:"workflow_export_enabled"`
	// Canvases: whether their editors see and restore earlier versions, who
	// may see one prints it, only its owner shares it, and their tabs say
	// their updates (canvas_said.go). Lists: whether members make them, and
	// only an owner shares one.
	CanvasVersions    bool `json:"canvas_history_enabled"`
	CanvasPrinting    bool `json:"canvas_printing_enabled"`
	CanvasOwnerShares bool `json:"canvas_restricted_sharing"`
	CanvasUpdatesOff  bool `json:"canvas_update_messages_disabled"`
	ListsMade         bool `json:"lists_enabled"`
	ListOwnerShares   bool `json:"list_restricted_sharing"`
	// DomainsJoin lets a person of the organization whose email address is at
	// one of Domains come into the workspace by themselves, invited or not
	// (Slack's "Join with an approved email domain").
	DomainsJoin bool     `json:"signup_by_domain"`
	Domains     []string `json:"signup_domains"`
	// StartChannel is the channel a new member's screens open at first, ""
	// for the general channel (Slack's default channels line).
	StartChannel string `json:"start_channel"`
	// Retention is for how long messages are kept, by the kind of
	// conversation ("public", "private", "dms" — Slack's data retention):
	// for good, keeping what they said before they were changed or deleted
	// or not, or for so many days. A kind with none follows the rules'
	// keep_messages (retention_sweep.go).
	Retention map[string]keeping `json:"retention"`
	// FilesKeepDeleted keeps deleted files for the files' period (Slack's
	// file history "including deleted files"); CanvasDays is for how many
	// days canvases and lists are kept since they last changed, 0 for good,
	// and CanvasKeepDeleted keeps deleted ones for that period.
	FilesKeepDeleted  bool `json:"files_keep_deleted"`
	CanvasDays        int  `json:"canvas_retention_days"`
	CanvasKeepDeleted bool `json:"canvas_keep_deleted"`
	// RetentionOverride is who may set a conversation's own message
	// history: "none", "member" (private channels and direct messages;
	// owners public channels) or "admin" (administrators, public and private
	// channels).
	RetentionOverride string `json:"retention_override"`
	// AltReminder is whether everyone is asked for a picture's words as they
	// upload one ("always"), or as each chose ("user", Slack's default).
	AltReminder string `json:"alt_text_reminder"`
	// Locale is the workspace's language (Slack's "Workspace language"): what
	// its invitations are written in; "" for its primary owner's.
	Locale string `json:"locale"`
	// Theme is the theme its people see who chose none of their own
	// (themes.go), "" while no administrator chose one.
	Theme string `json:"theme"`
	// BlockedPreviews are the websites whose links show no preview here
	// (Slack's Attachments tab), each a host and those under it.
	BlockedPreviews []string `json:"blocked_previews"`
	// AdminsGroup and OwnersGroup keep @admins and @owners (role_groups.go).
	AdminsGroup bool `json:"subteams_auto_create_admin"`
	OwnersGroup bool `json:"subteams_auto_create_owner"`

	// The Permissions tab's lines beside the rules: whether automated
	// messages answer at all; who sees the analytics (all but guests, or the
	// administrators) and whether its administrators see each member's; who
	// adds profile fields ("admins" or "owners"); who publishes workflows
	// ("all" but guests, "admins", or "chosen" people and user groups, the
	// administrators with them); whether workflows start from webhooks and
	// their forms' answers are downloaded; who edits and deletes what a
	// workflow posted ("managers" of the workflow, or "nobody").
	AutoAnswers     bool     `json:"slackbot_responses_enabled"`
	StatsAdminsOnly bool     `json:"stats_only_admins"`
	MemberAnalytics bool     `json:"member_analytics"`
	ProfileFields   string   `json:"change_team_profile"`
	Publish         string   `json:"workflow_publish"`
	Publishers      []string `json:"workflow_publishers"`
	Webhooks        bool     `json:"workflows_webhook_trigger_enabled"`
	Answers         bool     `json:"workflows_export_csv_enabled"`
	WorkflowEdits   string   `json:"workflow_messages_edit"`
	WorkflowDeletes string   `json:"workflow_messages_delete"`
	// InviteChannel is the channel members' requests to invite someone are
	// told in, "" for each administrator's direct messages
	// (invite_request_cards.go).
	InviteChannel string `json:"invite_requests_channel"`
	// ConnectApproval has an administrator approve each channel shared with
	// another organization before it is (Slack Connect's approvals).
	ConnectApproval bool `json:"slack_connect_approval_required"`
	// ConnectRequests has members' invitations to other organizations wait
	// for an administrator before they are sent (Slack's invite requests).
	ConnectRequests bool `json:"slack_connect_invite_requests"`
	// Slack Connect's canvases, lists, file uploads, direct messages with
	// organizations not yet connected (and who may send and take their
	// invitations: "" every member but guests, "admins", "admins_and" — them
	// and the people and user groups of ConnectDMsChosen —, "owners"), and
	// whether people elsewhere find members by email: off, that much stays
	// inside the workspace (connect_settings.go).
	ConnectCanvases  bool     `json:"slack_connect_canvases"`
	ConnectLists     bool     `json:"slack_connect_lists"`
	ConnectFiles     bool     `json:"slack_connect_file_upload"`
	ConnectDMs       bool     `json:"slack_connect_dms"`
	ConnectDMsWho    string   `json:"slack_connect_dms_who"`
	ConnectDMsChosen []string `json:"slack_connect_dms_chosen"`
	ConnectFindable  bool     `json:"slack_connect_discoverable"`
	// ConnectProfile is what other organizations see of members: "" their
	// name and photo, "standard" the work details too (connect_profiles.go).
	ConnectProfile string `json:"slack_connect_profile"`
	// ConnectAutoAccept takes a new channel's invitation from an organization
	// already connected as it comes, where no approval is asked; the channel
	// is made private when ConnectAutoPrivate, public otherwise.
	ConnectAutoAccept  bool `json:"slack_connect_auto_accept"`
	ConnectAutoPrivate bool `json:"slack_connect_auto_accept_private"`
	// ConnectGroupPrivate says whether a group direct message with people of
	// other organizations may be made a private channel: "on", "off", or ""
	// where no administrator approves channels shared with them.
	ConnectGroupPrivate string `json:"slack_connect_mpim_to_private"`
	// ConnectOn lets the workspace share channels and direct messages with
	// other servers at all; off, none starts or is taken.
	ConnectOn bool `json:"slack_connect_enabled"`
	// Slack Connect's workflow usage (connect_workflows.go): people of other
	// organizations run the workspace's workflows — those with steps of apps
	// made elsewhere too, when OutsideConnectors —, and its members run those
	// of other organizations — those with such steps too, when
	// TheirsConnectors.
	OutsideRuns       bool `json:"slack_connect_workflows_external"`
	OutsideConnectors bool `json:"slack_connect_workflows_external_connectors"`
	TheirsRun         bool `json:"slack_connect_workflows_members"`
	TheirsConnectors  bool `json:"slack_connect_workflows_members_connectors"`
	// Starters are the channels its sign-up made besides the general one —
	// "first", the one its maker started in, and "social" — whose
	// beginnings say what they are for, as Slack's.
	Starters map[string]string `json:"starter_channels,omitempty"`
	// ProfileHidden are the parts of its profiles turned off in Slack's
	// profile configuration: sections (people, org, about, other) and
	// standard fields its people fill in (name_recording,
	// name_pronunciation, email, start_date). Pronouns go by Pronouns.
	ProfileHidden []string `json:"profile_hidden"`
	// GuestPrivate lets its guests of many channels make private channels,
	// as Slack's account types do as they begin ("Create private channels");
	// its owners turn it off (guests.go).
	GuestPrivate bool `json:"guests_create_private_channels"`
}

const settingsKey = "settings"

func firstSettings() settings {
	return settings{
		Emails: "everyone", Dnd: true, DndStart: "17:00", DndEnd: "09:00",
		WorkflowExport: true, CanvasVersions: true, CanvasPrinting: true, ListsMade: true,
		AutoAnswers: true, MemberAnalytics: true, ProfileFields: "admins", Publish: "all", Publishers: []string{},
		Domains: []string{}, BlockedPreviews: []string{}, AltReminder: "user", RetentionOverride: "none", ProfileHidden: []string{},
		Webhooks: true, Answers: true, WorkflowEdits: "managers", WorkflowDeletes: "managers",
		ConnectCanvases: true, ConnectLists: true, ConnectFiles: true, ConnectDMs: true, ConnectFindable: true, ConnectOn: true, GuestPrivate: true,
		OutsideRuns: true, TheirsRun: true,
		ConnectDMsChosen: []string{},
	}
}

// keeping is how long a kind of conversation keeps its messages: Days, 0
// for good; Edits keeps, while they are kept for good, what they said before
// they were changed or deleted.
type keeping struct {
	Days  int  `json:"days"`
	Edits bool `json:"edits"`
}

// retentionKind is a conversation's kind as retention names it.
func retentionKind(kind string) string {
	if kind == "im" || kind == "mpim" {
		return "dms"
	}
	return kind
}

// settingsOf are a workspace's settings now.
func settingsOf(ctx context.Context, data *store.Store, workspace string) (settings, error) {
	set := firstSettings()
	kept, err := data.WorkspaceSetting(ctx, workspace, settingsKey)
	if err != nil || kept == "" {
		return set, err
	}
	return set, json.Unmarshal([]byte(kept), &set)
}

// joinLinesShown says whether a workspace shows every join and leave line.
func joinLinesShown(ctx context.Context, data *store.Store, workspace string) (bool, error) {
	set, err := settingsOf(ctx, data, workspace)
	return set.JoinLeave, err
}

// shownToMembers are the settings every member's screens follow, as
// team.prefs.get says them: how names, emails and pronouns show, what the
// screens offer — the analytics, a workflow's export and its answers — and
// the theme drawn for those who chose none.
func (set settings) shownToMembers() map[string]any {
	return map[string]any{"display_real_names": set.RealNames, "display_real_names_in_mentions": set.RealNamesInMentions,
		"display_email_addresses": set.Emails, "allow_display_pronouns": set.Pronouns, "custom_username_policy": set.NameGuidelines,
		"stats_only_admins": set.StatsAdminsOnly, "workflow_export_enabled": set.WorkflowExport, "workflows_export_csv_enabled": set.Answers,
		"canvas_history_enabled": set.CanvasVersions, "canvas_printing_enabled": set.CanvasPrinting, "canvas_restricted_sharing": set.CanvasOwnerShares,
		"lists_enabled": set.ListsMade, "list_restricted_sharing": set.ListOwnerShares, "start_channel": set.StartChannel,
		"alt_text_reminder": set.AltReminder, "theme": set.Theme, "guests_create_private_channels": set.GuestPrivate, "profile_hidden": set.ProfileHidden,
		"starter_channels": set.Starters,
		// Whether a group with people of other organizations may be made a
		// private channel (mayMakeGroupPrivate), for its screen to offer it.
		"external_group_to_private": set.ConnectGroupPrivate == "on" || set.ConnectGroupPrivate == "" && !set.ConnectApproval,
		// Whether a workflow's builder may let other organizations run it.
		"workflows_outside": set.ConnectOn && set.OutsideRuns}
}

func (w *web) registerSettings(api *slackapi.API) {
	api.Handle("admin.settings.get", reading(w.settingsGet))
	api.Handle("admin.settings.set", changing(w.settingsSet))
	api.Handle("admin.settings.setDomain", changing(w.domainSet))
}

func (w *web) settingsGet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	return w.settingsSaid(ctx, me, set), nil
}

// settingsSaid is the settings as both methods answer them: the workspace's
// language as it is in effect, its primary owner's where none was chosen.
func (w *web) settingsSaid(ctx context.Context, me caller, set settings) slackapi.Result {
	if set.Locale == "" {
		set.Locale = w.service.workspaceLocale(ctx, me.data, me.workspace)
	}
	return slackapi.Result{"settings": set}
}

// settle refuses values a setting may not have, of those changed: one kept
// from before by other rules holds no other change back. It puts those that
// are kept in one way in that way.
func (set *settings) settle(was settings) error {
	// The channels the sign-up made stay as it made them.
	set.Starters = was.Starters
	one := func(now, before string, of ...string) bool { return now == before || slices.Contains(of, now) }
	days := func(now, before int) bool { return now == before || now >= 0 && now <= 36_500 }
	if !one(set.Emails, was.Emails, "none", "members", "everyone") || !one(set.ProfileFields, was.ProfileFields, "admins", "owners") ||
		!one(set.Publish, was.Publish, "all", "admins", "chosen") || !one(set.WorkflowEdits, was.WorkflowEdits, "managers", "nobody") ||
		!one(set.WorkflowDeletes, was.WorkflowDeletes, "managers", "nobody") || !one(set.RetentionOverride, was.RetentionOverride, "none", "member", "admin") ||
		!one(set.ConnectDMsWho, was.ConnectDMsWho, "", "admins", "admins_and", "owners") ||
		len(set.ConnectDMsChosen) > 100 && len(set.ConnectDMsChosen) > len(was.ConnectDMsChosen) || !one(set.ConnectProfile, was.ConnectProfile, "", "standard") ||
		!one(set.ConnectGroupPrivate, was.ConnectGroupPrivate, "", "on", "off") ||
		!one(set.AltReminder, was.AltReminder, "always", "user") || !days(set.CanvasDays, was.CanvasDays) ||
		set.NameGuidelines != was.NameGuidelines && len([]rune(set.NameGuidelines)) > 500 ||
		set.DndStart != was.DndStart && !halfHour(set.DndStart) || set.DndEnd != was.DndEnd && !halfHour(set.DndEnd) ||
		len(set.Publishers) > 100 && len(set.Publishers) > len(was.Publishers) ||
		set.Locale != was.Locale && set.Locale != "" && !localeTag.MatchString(set.Locale) ||
		set.Theme != was.Theme && !themeName(set.Theme) || !slices.Equal(set.ProfileHidden, was.ProfileHidden) && !profileHideable(set.ProfileHidden) {
		return slackapi.Refuse("invalid_arguments")
	}
	if set.ProfileHidden == nil {
		set.ProfileHidden = []string{}
	}
	if set.Publish != "chosen" || set.Publishers == nil {
		set.Publishers = []string{}
	}
	if set.ConnectDMsWho != "admins_and" || set.ConnectDMsChosen == nil {
		set.ConnectDMsChosen = []string{}
	}
	var err error
	if !slices.Equal(set.Domains, was.Domains) {
		if set.Domains, err = emailDomains(set.Domains); err != nil {
			return err
		}
	}
	if !slices.Equal(set.BlockedPreviews, was.BlockedPreviews) {
		if set.BlockedPreviews, err = websites(set.BlockedPreviews, was.BlockedPreviews); err != nil {
			return err
		}
	}
	for kind, rule := range set.Retention {
		if before, kept := was.Retention[kind]; kept && before == rule {
			continue
		}
		if !slices.Contains([]string{"public", "private", "dms"}, kind) || rule.Days < 0 || rule.Days > 36_500 {
			return slackapi.Refuse("invalid_arguments")
		}
		if rule.Days > 0 {
			rule.Edits = false
			set.Retention[kind] = rule
		}
	}
	return nil
}

// settingsSet changes the settings a call names; the rest stay.
func (w *web) settingsSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	w.settingMu.Lock()
	defer w.settingMu.Unlock()
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	// Read apart: what is given is put over the other, lists and all.
	was, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	if given, err := structured(call, "settings", &set); err != nil || !given {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	set.NameGuidelines = strings.TrimSpace(set.NameGuidelines)
	if err := set.settle(was); err != nil {
		return nil, err
	}
	// What an account type may do is its owners' to change, as Slack's are.
	if set.GuestPrivate != was.GuestPrivate {
		if self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID); err != nil {
			return nil, err
		} else if self.Role != "owner" && self.Role != "primary_owner" {
			return nil, slackapi.Refuse("restricted_action")
		}
	}
	if set.InviteChannel != "" && set.InviteChannel != was.InviteChannel {
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, set.InviteChannel)
		if err != nil {
			return nil, found(err, "channel_not_found")
		}
		if told, err := w.tellsRequests(ctx, me, channel); err != nil {
			return nil, err
		} else if !told {
			return nil, slackapi.Refuse("channel_not_found")
		}
	}
	if set.StartChannel != "" && set.StartChannel != was.StartChannel {
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, set.StartChannel)
		if err != nil || channel.Kind != "public" || channel.Archived {
			return nil, errors.Join(found(err, "channel_not_found"), slackapi.Refuse("channel_not_found"))
		}
	}
	kept, err := json.Marshal(set)
	if err != nil {
		return nil, err
	}
	before, _ := json.Marshal(was)
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetWorkspaceSetting(me.workspace.ID, settingsKey, string(kept)); err != nil {
			return err
		}
		edits := []string{}
		for kind, one := range set.Retention {
			if one.Days == 0 && one.Edits {
				edits = append(edits, "edits:"+kind)
			}
		}
		if set.FilesKeepDeleted {
			edits = append(edits, "deleted_files")
		}
		if set.CanvasKeepDeleted {
			edits = append(edits, "deleted_canvases")
		}
		if err := writer.SetRetentionKept(me.workspace.ID, me.workspace.Org, edits); err != nil {
			return err
		}
		return w.audit(writer, me, "pref.settings", map[string]any{"type": "workspace", "workspace": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}},
			map[string]any{"previous_value": json.RawMessage(before), "new_value": json.RawMessage(kept)})
	}); err != nil {
		return nil, err
	}
	// What it keeps no more goes with the next clean-up.
	w.holdsSettled.Store(false)
	shown, wasShown := set.shownToMembers(), was.shownToMembers()
	for name, value := range shown {
		// Some are lists (who hides profile fields, the starter channels):
		// compared by what they hold, never as values.
		if !reflect.DeepEqual(value, wasShown[name]) {
			w.sendToWorkspace(ctx, me, realtime.Event{"type": "team_pref_change", "name": name, "value": value})
		}
	}
	if set.Dnd != was.Dnd || set.DndStart != was.DndStart || set.DndEnd != was.DndEnd {
		w.people.forgetAll()
	}
	if set.AdminsGroup != was.AdminsGroup || set.OwnersGroup != was.OwnersGroup {
		if err := w.syncRoleGroups(ctx, me); err != nil {
			return nil, err
		}
	}
	if domain := set.emailDomain(); domain != was.emailDomain() {
		w.sendToWorkspace(ctx, me, realtime.Event{"type": "email_domain_changed", "email_domain": domain, "event_ts": store.TS(w.now().UnixMicro()), placesKey: []string{me.workspace.ID}})
	}
	return w.settingsSaid(ctx, me, set), nil
}

// halfHour says whether a clock is "HH:MM" on the hour or the half hour, as
// Slack's default do-not-disturb hours are chosen.
func halfHour(clock string) bool {
	minutes, ok := clockMinutes(clock)
	return ok && minutes%30 == 0
}

// clearRetention lets every kind of conversation follow the rules'
// keep_messages again, as it is set anew.
func clearRetention(ctx context.Context, writer *store.Writer, me caller) error {
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil || len(set.Retention) == 0 {
		return err
	}
	set.Retention = nil
	kept, err := json.Marshal(set)
	if err != nil {
		return err
	}
	if err := writer.SetWorkspaceSetting(me.workspace.ID, settingsKey, string(kept)); err != nil {
		return err
	}
	return writer.SetRetentionKept(me.workspace.ID, me.workspace.Org, nil)
}

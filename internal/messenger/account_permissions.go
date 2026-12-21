package messenger

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What each kind of account may do, as an administrator edits it on Slack's
// 역할 및 권한 › 계정 유형 table (⋯ › 권한 편집): a permission's kinds are
// those it begins with (account_types.go) until the workspace keeps its own
// (account_permissions, a workspace setting), and a kind it no longer has
// is refused what it does (accountMay) — in front of the methods that alone
// do it, as the guests' rule is (guests.go), and where the doing is when
// more ways come to it: @channel and @here in what is said, whatever says
// it (maySay, a change of a message), and a public channel made, whatever
// makes it (conversationsCreate). A permission is narrowed or given back;
// the workspace's primary owner keeps every one.

// accountPermissionsKey is the workspace setting that keeps the kinds each
// permission was edited to.
const accountPermissionsKey = "account_permissions"

// accountDoing is what a permission refuses: its methods, each where it
// applies to the call, and the error Slack's answers. One with no methods
// is refused where it is done.
type accountDoing struct {
	methods map[string]func(w *web, ctx context.Context, me caller, call *slackapi.Call) bool
	refusal string
}

func always(*web, context.Context, caller, *slackapi.Call) bool { return true }

// ofChannelKind applies to a call about a channel of a kind.
func ofChannelKind(kind string) func(*web, context.Context, caller, *slackapi.Call) bool {
	return func(w *web, ctx context.Context, me caller, call *slackapi.Call) bool {
		channel, err := w.conversation(ctx, me, call)
		return err == nil && channel.Kind == kind
	}
}

// accountDoings are the permissions the table's ⋯ edits and what each does.
var accountDoings = map[string]accountDoing{
	"create_public_channel":       {nil, "restricted_action"},
	"remove_from_public_channel":  {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{"conversations.kick": ofChannelKind("public")}, "restricted_action"},
	"remove_from_private_channel": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{"conversations.kick": ofChannelKind("private")}, "restricted_action"},
	"public_to_private":           {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{"admin.conversations.convertToPrivate": always}, "restricted_action"},
	"private_to_public":           {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{"admin.conversations.convertToPublic": always}, "restricted_action"},
	"group_dm_to_private":         {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{"conversations.mpimToPrivate": always}, "restricted_action"},
	"disable_usergroups": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"usergroups.disable": always, "usergroups.enable": always}, "permission_denied"},
	"edit_usergroups": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"usergroups.update": always, "usergroups.users.update": always}, "permission_denied"},
	"delete_emoji": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{"emoji.remove": always, "admin.emoji.remove": always}, "restricted_action"},
	"archive_channel": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"conversations.archive": always, "admin.conversations.archive": always}, "restricted_action"},
	"unarchive_channel": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"conversations.unarchive": always, "admin.conversations.unarchive": always}, "restricted_action"},
	"manage_channel_workflows": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"workflows.featured.add": always, "workflows.featured.remove": always, "workflows.featured.set": always,
		"workflows.bookmarks.add": always, "workflows.bookmarks.remove": always, "workflows.bookmarks.set": always}, "restricted_action"},
	"edit_posting_permissions": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{"admin.conversations.setConversationPrefs": always}, "restricted_action"},
	"delete_app_messages":      {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{"chat.delete": appsMessage}, "cant_delete_message"},
	"use_at_channel":           {nil, "restricted_action"},
	"canvas_templates": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"canvases.setTemplate": func(_ *web, _ context.Context, _ caller, call *slackapi.Call) bool { return flag(call, "template") }}, "restricted_action"},
	"update_full_name": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"users.profile.set": profileNames("real_name", "first_name", "last_name")}, "restricted_action"},
	"update_display_name": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"users.profile.set": profileNames("display_name")}, "restricted_action"},
	"edit_profile_photo": {map[string]func(*web, context.Context, caller, *slackapi.Call) bool{
		"users.setPhoto": always, "users.deletePhoto": always}, "restricted_action"},
}

// appsMessage applies to a deletion of an app's or a bot's message.
func appsMessage(w *web, ctx context.Context, me caller, call *slackapi.Call) bool {
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return false
	}
	ts, ok := store.ParseTS(arg(call, "ts"))
	if !ok {
		return false
	}
	message, err := me.data.Message(ctx, channel.PK, ts)
	return err == nil && message.Bot != ""
}

// callsHere finds @channel or @here in what a message says, its words as
// they are kept — written, or said by its blocks (Slack's row of its own;
// @everyone is its own too).
var callsHere = regexp.MustCompile(`<!(?:here|channel)(?:\|[^>]*)?>`)

// mayCallHere refuses @channel and @here in what is said to whose kind may
// not call them.
func (w *web) mayCallHere(ctx context.Context, me caller, text string) error {
	if !callsHere.MatchString(text) {
		return nil
	}
	return w.accountMay(ctx, me, "use_at_channel")
}

// profileNames applies to a change of one's own profile that sets one of
// some fields (by name, or in the profile given whole).
func profileNames(fields ...string) func(*web, context.Context, caller, *slackapi.Call) bool {
	return func(_ *web, _ context.Context, me caller, call *slackapi.Call) bool {
		if user := arg(call, "user"); user != "" && user != me.user.ID {
			return false
		}
		if slices.Contains(fields, arg(call, "name")) {
			return true
		}
		given := map[string]any{}
		if _, err := structured(call, "profile", &given); err != nil {
			return false
		}
		return slices.ContainsFunc(fields, func(field string) bool { _, ok := given[field]; return ok })
	}
}

// accountPermissionsOf are the kinds each permission a workspace edited has.
func accountPermissionsOf(ctx context.Context, data *store.Store, workspace string) (map[string][]string, error) {
	set := map[string][]string{}
	kept, err := data.WorkspaceSetting(ctx, workspace, accountPermissionsKey)
	if err != nil || kept == "" {
		return set, err
	}
	return set, json.Unmarshal([]byte(kept), &set)
}

// permitting puts each edited permission in front of the methods it does:
// a person whose kind it no longer has is refused them.
func (w *web) permitting(api *slackapi.API) {
	byMethod := map[string][]string{}
	for key, doing := range accountDoings {
		for name := range doing.methods {
			byMethod[name] = append(byMethod[name], key)
		}
	}
	for _, name := range api.Names() {
		keys := byMethod[name]
		if len(keys) == 0 || !api.Personal(name) {
			continue
		}
		slices.Sort(keys)
		api.Around(name, func(ctx context.Context, call *slackapi.Call) (slackapi.Result, bool, error) {
			err := w.permitted(ctx, name, keys, call)
			return nil, err != nil, err
		})
	}
}

func (w *web) permitted(ctx context.Context, name string, keys []string, call *slackapi.Call) error {
	me, role, err := w.roleCalling(ctx, call)
	if err != nil || role == "" || role == "primary_owner" {
		return err
	}
	set, err := accountPermissionsOf(ctx, me.data, me.workspace.ID)
	if err != nil || len(set) == 0 {
		return err
	}
	for _, key := range keys {
		doing := accountDoings[key]
		if kindKept(set, role, key) && doing.methods[name](w, ctx, me, call) {
			return slackapi.Refuse(doing.refusal)
		}
	}
	return nil
}

// accountMay refuses what a permission does to a person whose kind of
// account the workspace no longer gives it, where it is done: an app's bot,
// another server's person and the messenger's own steps are no kind of
// account, and are never refused here.
func (w *web) accountMay(ctx context.Context, me caller, key string) error {
	if me.bot != "" || me.remote != "" || me.itself || me.user.PK == 0 {
		return nil
	}
	set, err := accountPermissionsOf(ctx, me.data, me.workspace.ID)
	if err != nil || len(set) == 0 {
		return err
	}
	role, err := me.data.RoleIn(ctx, me.workspace.ID, me.user.PK)
	if err != nil || role == "" || role == "primary_owner" || !kindKept(set, role, key) {
		return err
	}
	return slackapi.Refuse(accountDoings[key].refusal)
}

// kindKept is whether a workspace's edited permissions keep one from a kind
// of account.
func kindKept(set map[string][]string, role, key string) bool {
	kinds, edited := set[key]
	return edited && !slices.Contains(kinds, role)
}

// accountTypesSet is the messenger's own admin.accountTypes.set: the kinds a
// permission of the table has (kinds), among those it may be edited for —
// the primary owner's always.
func (w *web) accountTypesSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	key := arg(call, "permission")
	set, err := rulesOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	settled, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	var row accountRow
	for _, one := range accountRows(set, settled, nil) {
		if one.Key == key {
			row = one
		}
	}
	if row.Key == "" || row.Rule != "" || row.Setting != "" || len(row.Kinds) == 0 {
		return nil, slackapi.Refuse("invalid_permission")
	}
	kinds := []string{"primary_owner"}
	for _, kind := range strings.Split(arg(call, "kinds"), ",") {
		kind = strings.TrimSpace(kind)
		if kind == "" || kind == "primary_owner" {
			continue
		}
		if !slices.Contains(row.Kinds, kind) {
			return nil, slackapi.Refuse("invalid_kinds")
		}
		kinds = append(kinds, kind)
	}
	w.settingMu.Lock()
	defer w.settingMu.Unlock()
	edited, err := accountPermissionsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	before, _ := json.Marshal(edited[key])
	edited[key] = kinds
	kept, err := json.Marshal(edited)
	if err != nil {
		return nil, err
	}
	now, _ := json.Marshal(kinds)
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetWorkspaceSetting(me.workspace.ID, accountPermissionsKey, string(kept)); err != nil {
			return err
		}
		return w.audit(writer, me, "pref.account_permission", map[string]any{"type": "workspace", "workspace": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}},
			map[string]any{"permission": key, "previous_value": json.RawMessage(before), "new_value": json.RawMessage(now)})
	}); err != nil {
		return nil, err
	}
	w.sendToWorkspace(ctx, me, realtime.Event{"type": "team_pref_change", "name": accountPermissionsKey})
	return slackapi.Result{"permission": key, "kinds": kinds}, nil
}

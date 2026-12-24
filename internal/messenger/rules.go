package messenger

import (
	"context"
	"encoding/json"
	"strings"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A workspace's rules, as its administrators set them in the settings and
// permissions: who may invite, add emoji, make apps and groups, call everyone;
// how long one's own message may be changed; and how long messages and files
// are kept. One never set is as a new workspace's begins.
type rules struct {
	// Invites, Emoji, Apps, Groups, Deletes and Everyone are who may: "all"
	// (every full member) or "admins". Deletes is one's own messages,
	// Everyone @channel, @here and @everyone.
	Invites  string `json:"invites"`
	Emoji    string `json:"emoji"`
	Apps     string `json:"apps"`
	Groups   string `json:"groups"`
	Deletes  string `json:"deletes"`
	Everyone string `json:"everyone"`
	// Edits is for how many minutes one's message may be changed: -1 for
	// good, 0 never.
	Edits int `json:"edits"`
	// KeepMessages and KeepFiles are for how many days they are kept, 0 for
	// good.
	KeepMessages int `json:"keep_messages"`
	KeepFiles    int `json:"keep_files"`
	// AutoReplies is who may change the automated messages and channel
	// prefixes: "all" or "admins".
	AutoReplies string `json:"auto_replies"`
	// SecondFactor asks every person of the workspace to sign in with a
	// second factor — a rule stricter than the server's, which each service may
	// keep.
	SecondFactor bool `json:"second_factor"`
	// PublicFiles lets members make a file's link for anyone; turned off, every
	// link of the organization's files is taken away (files_public.go).
	PublicFiles bool `json:"public_file_sharing"`
}

const rulesKey = "rules"

func firstRules() rules {
	return rules{Invites: "all", Emoji: "all", Apps: "all", Groups: "all", Deletes: "all", Everyone: "all", Edits: -1, AutoReplies: "all", PublicFiles: true}
}

// rulesOf are a workspace's rules now.
func rulesOf(ctx context.Context, data *store.Store, workspace string) (rules, error) {
	set := firstRules()
	kept, err := data.WorkspaceSetting(ctx, workspace, rulesKey)
	if err != nil || kept == "" {
		return set, err
	}
	return set, json.Unmarshal([]byte(kept), &set)
}

// allowed refuses what a rule keeps to the administrators.
func (w *web) allowed(ctx context.Context, me caller, admin bool, rule func(rules) string) error {
	if admin {
		return nil
	}
	set, err := rulesOf(ctx, me.data, me.workspace.ID)
	if err == nil && rule(set) == "admins" {
		err = slackapi.Refuse("restricted_action")
	}
	return err
}

func (w *web) registerAdmin(api *slackapi.API) {
	api.Handle("admin.rules.get", reading(w.rulesGet))
	api.Handle("admin.accountTypes.list", reading(w.accountTypesList))
	api.Handle("admin.accountTypes.set", changing(w.accountTypesSet))
	api.Handle("admin.rules.set", changing(w.rulesSet))
	w.registerSettings(api)
	w.registerConversationRetention(api)
	w.registerGroupToChannel(api)
	api.Handle("admin.teams.settings.info", reading(w.teamSettings))
	api.Handle("admin.teams.settings.setName", changing(w.teamNamed))
	api.Handle("admin.teams.settings.setDescription", changing(w.teamNamed))
	api.Handle(adminTeamsSettingsSetIconMethod, slackapi.Method{Authed: true, Effect: slackapi.Changing, MaxBody: photoMost + 1<<20, Run: w.teamIconSet})
	api.Handle("admin.users.list", reading(w.adminUsers))
	api.Handle("admin.users.setAdmin", changing(w.roleSet("admin")))
	api.Handle("admin.users.setOwner", changing(w.roleSet("owner")))
	api.Handle("admin.users.setRegular", changing(w.roleSet("member")))
	api.Handle("admin.users.setGuest", changing(w.guestSet))
	api.Handle("admin.users.setExpiration", changing(w.guestUntil))
	api.Handle("admin.users.remove", changing(w.memberEnds(false)))
	api.Handle("admin.users.restore", changing(w.memberEnds(true)))
	w.registerAdminLists(api)
	w.registerAdminPlaces(api)
	w.registerFrontline(api)
	w.registerAdminGroups(api)
	api.Handle("admin.users.deactivate", changing(w.memberEnds(false)))
	api.Handle("admin.logs.list", reading(w.logsList))
}

func (w *web) rulesGet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	// Another workspace's (team_id) are read by those who look after it, as
	// they are set (rulesSet).
	if team := arg(call, "team_id"); err == nil && team != "" && team != me.workspace.ID {
		me, err = w.adminOf(ctx, call)
	}
	if err != nil {
		return nil, err
	}
	set, err := rulesOf(ctx, me.data, me.workspace.ID)
	return slackapi.Result{"rules": set}, err
}

// rulesSet changes the rules a call names; the rest stay.
func (w *web) rulesSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	w.settingMu.Lock()
	defer w.settingMu.Unlock()
	set, err := rulesOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	was := set
	if given, err := structured(call, "rules", &set); err != nil || !given {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	for _, who := range []string{set.Invites, set.Emoji, set.Apps, set.Groups, set.Deletes, set.Everyone, set.AutoReplies} {
		if who != "all" && who != "admins" {
			return nil, slackapi.Refuse("invalid_arguments")
		}
	}
	if set.Edits < -1 || set.Edits > 60*24*365 || set.KeepMessages < 0 || set.KeepMessages > 36_500 || set.KeepFiles < 0 || set.KeepFiles > 36_500 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	// How long messages and files are kept, and asking everyone for a second
	// factor, are the owners' to change (owners.go).
	if set.KeepMessages != was.KeepMessages || set.KeepFiles != was.KeepFiles || set.SecondFactor != was.SecondFactor {
		if err := w.ownerOnly(ctx, me); err != nil {
			return nil, err
		}
	}
	// Whoever asks everyone for a second factor has one already, so the rule
	// never shuts out the one who set it.
	if set.SecondFactor && !was.SecondFactor {
		if has, err := w.people.hasSecondFactor(ctx, me.account.UserID); err != nil {
			return nil, err
		} else if !has {
			return nil, slackapi.Refuse("two_factor_setup_required")
		}
	}
	kept, err := json.Marshal(set)
	if err != nil {
		return nil, err
	}
	before, _ := json.Marshal(was)
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetWorkspaceSetting(me.workspace.ID, rulesKey, string(kept)); err != nil {
			return err
		}
		if was.PublicFiles && !set.PublicFiles {
			if err := revokeOrgPublic(writer, me.workspace.Org); err != nil {
				return err
			}
		}
		// keep_messages set anew is every kind's again (settings.Retention).
		if was.KeepMessages != set.KeepMessages {
			if err := clearRetention(ctx, writer, me); err != nil {
				return err
			}
		}
		return w.audit(writer, me, "pref.rules", map[string]any{"type": "workspace", "workspace": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}},
			map[string]any{"previous_value": json.RawMessage(before), "new_value": json.RawMessage(kept)})
	}); err != nil {
		return nil, err
	}
	w.sendToWorkspace(ctx, me, teamPrefChanged(rulesKey, set))
	if set.SecondFactor && !was.SecondFactor {
		w.dropWithoutSecondFactor(ctx, me)
	}
	if was.PublicFiles != set.PublicFiles {
		w.sendToWorkspace(ctx, me, teamPrefChanged("disallow_public_file_urls", !set.PublicFiles))
	}
	return slackapi.Result{"rules": set}, nil
}

// audit records what an administrator, or anyone at something that counts,
// did, as the Audit Logs API words it.
func (w *web) audit(writer *store.Writer, me caller, action string, entity, details map[string]any) error {
	id, err := ids.Named("", 16)
	if err != nil {
		return err
	}
	actor, err := json.Marshal(map[string]any{"type": "user", "user": map[string]any{"id": me.user.ID, "name": me.account.Name, "email": me.account.Email}})
	if err != nil {
		return err
	}
	what, err := json.Marshal(entity)
	if err != nil {
		return err
	}
	if details == nil {
		details = map[string]any{}
	}
	more, err := json.Marshal(details)
	if err != nil {
		return err
	}
	return writer.Audit(me.workspace.Org, store.Audited{ID: strings.ToLower(id), Action: action, Actor: string(actor), Entity: string(what), Details: string(more), At: w.now().Unix()})
}

func userEntity(person store.Person) map[string]any {
	return map[string]any{"type": "user", "user": map[string]any{"id": person.ID, "name": person.Name(), "email": person.Profile.Email}}
}

func (w *web) logsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.ownerOf(ctx, call)
	if err != nil {
		return nil, err
	}
	before, err := number(call, "cursor", 0)
	if err != nil {
		return nil, slackapi.Refuse("invalid_cursor")
	}
	// Narrowed, where asked, to what was done to things of some kinds
	// (auditActions), by someone, between two times.
	ask := store.AuditAsk{Actor: arg(call, "actor"), Before: int64(before)}
	if action := arg(call, "action"); action != "" {
		ask.Actions = []string{action}
	}
	for _, kind := range listed(call, "kinds") {
		names, known := auditActions[kind]
		if !known {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		ask.Actions = append(ask.Actions, strings.Fields(names)...)
	}
	for name, kept := range map[string]*int64{"oldest": &ask.Oldest, "latest": &ask.Latest} {
		at, err := number(call, name, 0)
		if err != nil {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		*kept = int64(at)
	}
	if ask.Limit, err = number(call, "limit", 50); err != nil || ask.Limit < 1 || ask.Limit > 1000 {
		return nil, slackapi.Refuse("invalid_limit")
	}
	list, next, err := me.data.AuditedLike(ctx, me.workspace.Org, ask)
	entries := []map[string]any{}
	for _, one := range list {
		entries = append(entries, map[string]any{"id": one.ID, "date_create": one.At, "action": one.Action, "actor": json.RawMessage(one.Actor), "entity": json.RawMessage(one.Entity), "details": json.RawMessage(one.Details)})
	}
	return slackapi.Result{"entries": entries, "has_more": next != 0, "response_metadata": map[string]any{"next_cursor": cursorWords(next)}}, err
}

// The admin.teams.settings methods are about the workspace a call names
// (team_id): looked after by its administrators or its organization's
// (adminIn), one of no such ID team_not_found.

func (w *web) teamSettings(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	description, err := me.data.WorkspaceAbout(ctx, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	defaults, err := me.data.DefaultChannels(ctx, me.workspace.ID)
	return slackapi.Result{"team": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name, "domain": me.workspace.Domain, "icon": teamIcon(me.workspace), "description": description,
		"enterprise_id": me.workspace.Org, "default_channels": defaults, "url": w.workspaceURL(me.workspace.Domain)}}, err
}

// teamIcon is a workspace's picture as the Web API says one: one size here.
func teamIcon(workspace store.Workspace) teamIconWire {
	address := photoURL(store.Profile{PhotoKey: workspace.Icon})
	if address == "" {
		return teamIconWire{ImageDefault: true}
	}
	return teamIconWire{Image34: address, Image44: address, Image68: address, Image88: address, Image102: address, Image132: address,
		Image230: address, ImageOriginal: address}
}

// teamIconSet gives the workspace the picture a call uploads, or with none
// takes it away.
func (w *web) teamIconSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	key := ""
	if !flag(call, "clear") {
		// The Web API's is given by its address (image_url); here it is
		// uploaded, and a call with neither lacks it as that one would.
		if uploaded := call.Request != nil && call.Request.MultipartForm != nil && len(call.Request.MultipartForm.File["image"]) > 0; !uploaded && arg(call, "image_url") == "" {
			return nil, &slackapi.Error{Code: "invalid_arguments", Messages: []string{slackapi.MissingField("image_url")}}
		}
		if key, err = w.keepPhoto(ctx, call); err != nil {
			return nil, err
		}
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetWorkspaceIcon(me.workspace.ID, key); err != nil {
			return err
		}
		return w.audit(writer, me, "workspace_icon_changed", map[string]any{"type": "workspace", "workspace": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}}, nil)
	})
	if err != nil {
		w.dropPhoto(ctx, me.data, key)
		return nil, err
	}
	w.dropPhoto(ctx, me.data, me.workspace.Icon)
	w.people.forgetAll()
	me.workspace.Icon = key
	w.sendToWorkspace(ctx, me, realtime.Event(slackapi.Fields(teamIconChangeEventWire{Type: teamIconChangeEvent, Icon: teamIcon(me.workspace)})))
	return slackapi.Answer(teamIconAnswer{Icon: teamIcon(me.workspace)}), nil
}

// teamNamed changes a workspace's name, or what it says of itself.
func (w *web) teamNamed(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	name, about := me.workspace.Name, arg(call, "description")
	if call.Method == "admin.teams.settings.setName" {
		if name = arg(call, "name"); name == "" || len([]rune(name)) > 80 {
			return nil, slackapi.Refuse("invalid_name")
		}
		if about, err = me.data.WorkspaceAbout(ctx, me.workspace.ID); err != nil {
			return nil, err
		}
	} else if len([]rune(about)) > 250 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	// Only a new name is a renaming: what the workspace says of itself changes
	// quietly, and apps hear no team_rename for it.
	renamed := name != me.workspace.Name
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.NameWorkspace(me.workspace.ID, name, about); err != nil {
			return err
		}
		if !renamed {
			return w.audit(writer, me, "pref.settings", map[string]any{"type": "workspace", "workspace": map[string]any{"id": me.workspace.ID, "name": name}},
				map[string]any{"setting": "description"})
		}
		return w.audit(writer, me, "workspace_renamed", map[string]any{"type": "workspace", "workspace": map[string]any{"id": me.workspace.ID, "name": name}}, nil)
	}); err != nil {
		return nil, err
	}
	w.people.forgetAll()
	if !renamed {
		w.sendToWorkspace(ctx, me, workspaceChanged(workspaceChangedEventWire{}, me.workspace.ID))
		return slackapi.Result{}, nil
	}
	w.sendToWorkspace(ctx, me, realtime.Event{"type": "team_rename", "name": name, placesKey: []string{me.workspace.ID}})
	return slackapi.Result{}, nil
}

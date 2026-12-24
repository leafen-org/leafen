package messenger

import (
	"context"
	"errors"
	"slices"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Who an organization's administrators let use an app and in which
// channels, as Slack's admin.apps.permissions.*: everyone, the people and
// user groups named, everyone but those, or no one; in all channels, only
// those named, or all but those. A person it keeps out finds the app not
// there (w.used); a channel it keeps the app out of takes none of its
// commands.

var aclKinds = []string{"everyone", "named_entities", "named_entities_exclude", "no_one"}
var aclChannelModes = []string{"all_channels", "specific_channels", "all_channels_except"}

func (w *web) registerAdminAppACL(api *slackapi.API) {
	api.Handle("admin.apps.permissions.set", changing(w.appPermissionsSet))
	api.Handle("admin.apps.permissions.add", changing(w.appPermissionsChange(true)))
	api.Handle("admin.apps.permissions.remove", changing(w.appPermissionsChange(false)))
	api.Handle("admin.apps.permissions.list", reading(w.appPermissionsList))
}

// aclApp is the organization's app a call names, by an administrator who may say
// for all of it who uses the app and how it connects (maySayForAll).
func (w *web) aclApp(ctx context.Context, call *slackapi.Call) (caller, store.App, error) {
	me, app, err := w.adminApp(ctx, call)
	if err == nil {
		err = maySayForAll(ctx, me, app)
	}
	return me, app, err
}

// adminApp is the organization's app a call names, by any administrator.
func (w *web) adminApp(ctx context.Context, call *slackapi.Call) (caller, store.App, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return me, store.App{}, err
	}
	app, err := me.data.AppByID(ctx, arg(call, "app_id"))
	if err != nil || app.Deleted || app.Org != me.workspace.Org {
		return me, app, slackapi.Refuse("app_not_found")
	}
	return me, app, nil
}

// seesSaid refuses an administrator what is said for all of an app's
// organization, unless the app is in their workspace, where it goes for their
// members too, or it is theirs to say.
func seesSaid(ctx context.Context, me caller, app store.App) error {
	if there, err := administers(ctx, me, app.ID); err != nil || there {
		return err
	}
	return maySayForAll(ctx, me, app)
}

// aclEntities checks the people, groups and channels a call names.
func (w *web) aclEntities(ctx context.Context, me caller, call *slackapi.Call) (users, groups, channels []string, err error) {
	users, groups, channels = listed(call, "user_ids"), listed(call, "usergroup_ids"), listed(call, "channel_ids")
	if len(users) > 200 || len(groups) > 200 || len(channels) > 200 {
		return nil, nil, nil, slackapi.Refuse("too_many_named_entities")
	}
	for _, id := range users {
		if person, err := me.data.PersonByID(ctx, me.workspace, id); err != nil || person.Role == "" {
			return nil, nil, nil, slackapi.Refuse("user_not_found")
		}
	}
	for _, id := range groups {
		if _, err := w.administeredGroup(ctx, me, id); err != nil {
			return nil, nil, nil, slackapi.Refuse("usergroup_not_found")
		}
	}
	for _, id := range channels {
		if _, err := w.anyChannel(ctx, me, id); err != nil {
			return nil, nil, nil, slackapi.Refuse("channel_not_found")
		}
	}
	return users, groups, channels, nil
}

func aclAnswer(acl store.AdminAppACL) slackapi.Result {
	answer := slackapi.Result{"permission_type": acl.Kind, "channel_restriction_mode": acl.ChannelMode, "channel_ids": acl.Channels}
	if acl.Kind == "no_one" {
		answer["channel_restriction_mode"] = "no_one"
	}
	if acl.Kind == "named_entities" || acl.Kind == "named_entities_exclude" {
		answer["user_ids"], answer["usergroup_ids"] = acl.Users, acl.Usergroups
	}
	return answer
}

func (w *web) appPermissionsSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, err := w.aclApp(ctx, call)
	if err != nil {
		return nil, err
	}
	acl := store.AdminAppACL{Kind: arg(call, "permission_type"), ChannelMode: arg(call, "channel_restriction_mode")}
	if !slices.Contains(aclKinds, acl.Kind) {
		return nil, slackapi.Refuse("invalid_permission_type")
	}
	if acl.ChannelMode == "" {
		acl.ChannelMode = "all_channels"
	}
	if !slices.Contains(aclChannelModes, acl.ChannelMode) {
		return nil, slackapi.Refuse("invalid_channel_restriction_mode")
	}
	if acl.Users, acl.Usergroups, acl.Channels, err = w.aclEntities(ctx, me, call); err != nil {
		return nil, err
	}
	named := len(acl.Users) + len(acl.Usergroups)
	switch {
	case (acl.Kind == "named_entities" || acl.Kind == "named_entities_exclude") && named == 0:
		return nil, slackapi.Refuse("named_entities_cannot_be_empty")
	case acl.Kind == "no_one" && acl.ChannelMode != "all_channels":
		return nil, slackapi.Refuse("channel_restriction_requires_app_access")
	case acl.ChannelMode != "all_channels" && len(acl.Channels) == 0:
		return nil, slackapi.Refuse("channel_ids_required")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetAdminAppACL(app.ID, app.Org, acl) }); err != nil {
		return nil, err
	}
	w.apps.forget()
	return aclAnswer(acl), nil
}

// appPermissionsChange adds the people, groups and channels named to an
// app's access, or takes them away.
func (w *web) appPermissionsChange(add bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, app, err := w.aclApp(ctx, call)
		if err != nil {
			return nil, err
		}
		acl, err := me.data.AdminAppACLOf(ctx, app.ID, app.Org)
		if err != nil {
			return nil, err
		}
		if acl.Kind == "" {
			return nil, slackapi.Refuse("app_acl_not_found")
		}
		users, groups, channels, err := w.aclEntities(ctx, me, call)
		if err != nil {
			return nil, err
		}
		if len(users)+len(groups)+len(channels) == 0 {
			return nil, slackapi.Refuse("no_valid_named_entities")
		}
		if len(users)+len(groups) > 0 && acl.Kind != "named_entities" {
			return nil, slackapi.Refuse("invalid_permission_type")
		}
		if len(channels) > 0 && acl.ChannelMode == "all_channels" {
			return nil, slackapi.Refuse("invalid_channel_restriction_mode")
		}
		change := func(list, named []string) []string {
			out := slices.Clone(list)
			for _, id := range named {
				at := slices.Index(out, id)
				if add && at < 0 {
					out = append(out, id)
				} else if !add && at >= 0 {
					out = slices.Delete(out, at, at+1)
				}
			}
			return out
		}
		acl.Users, acl.Usergroups, acl.Channels = change(acl.Users, users), change(acl.Usergroups, groups), change(acl.Channels, channels)
		if acl.Kind == "named_entities" && len(acl.Users)+len(acl.Usergroups) == 0 {
			return nil, slackapi.Refuse("named_entities_cannot_be_empty")
		}
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetAdminAppACL(app.ID, app.Org, acl) }); err != nil {
			return nil, err
		}
		w.apps.forget()
		return aclAnswer(acl), nil
	}
}

func (w *web) appPermissionsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, err := w.adminApp(ctx, call)
	if err == nil {
		err = seesSaid(ctx, me, app)
	}
	if err != nil {
		return nil, err
	}
	acl, err := me.data.AdminAppACLOf(ctx, app.ID, app.Org)
	if err != nil {
		return nil, err
	}
	if acl.Kind == "" {
		acl = store.AdminAppACL{Kind: "everyone", ChannelMode: "all_channels", Channels: []string{}}
	}
	return aclAnswer(acl), nil
}

// adminLetsUse says whether the administrators' access lets a person use an
// app.
func (w *web) adminLetsUse(ctx context.Context, me caller, app string) bool {
	acl, err := me.data.AdminAppACLOf(ctx, app, me.workspace.Org)
	if err != nil {
		return false
	}
	named := slices.Contains(acl.Users, me.user.ID)
	for _, id := range acl.Usergroups {
		if group, err := me.data.Usergroup(ctx, me.workspace.Org, id); err == nil && slices.Contains(group.Users, me.user.ID) {
			named = true
		}
	}
	switch acl.Kind {
	case "no_one":
		return false
	case "named_entities":
		return named
	case "named_entities_exclude":
		return !named
	}
	return true
}

// adminLetsIn says whether the administrators let an app be used in a channel.
func (w *web) adminLetsIn(ctx context.Context, me caller, app, channel string) bool {
	acl, err := me.data.AdminAppACLOf(ctx, app, me.workspace.Org)
	if err != nil {
		return false
	}
	switch acl.ChannelMode {
	case "specific_channels":
		return slices.Contains(acl.Channels, channel)
	case "all_channels_except":
		return !slices.Contains(acl.Channels, channel)
	}
	return true
}

// An app's connector setup, as Slack's admin.apps.config.*: whether a
// workflow's builder may lend their sign-in to its steps (builder_choice)
// or each person signs in (end_user_only), how its links preview (all,
// limited, none, or the workspace's setting), and the domains of the
// addresses and email accounts people may connect it to.
var previewTypes = []string{"all_details", "limited_details", "no_preview", "default_to_global_setting"}

func (w *web) registerAdminAppConfig(api *slackapi.API) {
	api.Handle("admin.apps.config.lookup", reading(w.appConfigLookup))
	api.Handle("admin.apps.config.set", changing(w.appConfigSet))
}

func configAnswer(app string, config store.AdminAppConfig) map[string]any {
	answer := map[string]any{"app_id": app, "workflow_auth_strategy": config.WorkflowAuth, "rich_link_preview_type": nil,
		"domain_restrictions": map[string]any{"urls": config.URLs, "emails": config.Emails}}
	if config.WorkflowAuth == "" {
		answer["workflow_auth_strategy"] = "builder_choice"
	}
	if config.Preview != "" {
		answer["rich_link_preview_type"] = config.Preview
	}
	return answer
}

func (w *web) appConfigLookup(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	ids, kinds := listed(call, "app_ids"), listed(call, "rich_link_preview_types")
	if len(ids)+len(kinds) == 0 {
		return nil, slackapi.Refuse("missing_args")
	}
	if len(ids) > 100 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if len(ids) == 0 {
		apps, err := me.data.Apps(ctx, me.workspace.Org)
		if err != nil {
			return nil, err
		}
		for _, app := range apps {
			ids = append(ids, app.ID)
		}
	}
	configs := []map[string]any{}
	for _, id := range ids {
		if err := seesSaid(ctx, me, store.App{ID: id, Org: me.workspace.Org}); err != nil {
			if refusal := (*slackapi.Error)(nil); errors.As(err, &refusal) {
				continue
			}
			return nil, err
		}
		config, err := me.data.AdminAppConfigOf(ctx, id, me.workspace.Org)
		if err != nil {
			return nil, err
		}
		if len(kinds) > 0 && !slices.Contains(kinds, config.Preview) {
			continue
		}
		configs = append(configs, configAnswer(id, config))
	}
	return slackapi.Result{"configs": configs}, nil
}

func (w *web) appConfigSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, err := w.aclApp(ctx, call)
	if err != nil {
		return nil, err
	}
	config, err := me.data.AdminAppConfigOf(ctx, app.ID, app.Org)
	if err != nil {
		return nil, err
	}
	if strategy := arg(call, "workflow_auth_strategy"); strategy != "" {
		if strategy != "builder_choice" && strategy != "end_user_only" {
			return nil, slackapi.Refuse("invalid_workflow_auth_strategy")
		}
		config.WorkflowAuth = strategy
	}
	if preview := arg(call, "rich_link_preview_type"); preview != "" {
		if !slices.Contains(previewTypes, preview) {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		config.Preview = preview
	}
	var domains struct {
		URLs   []string `json:"urls"`
		Emails []string `json:"emails"`
	}
	if given, err := structured(call, "domain_restrictions", &domains); err != nil {
		return nil, slackapi.Refuse("invalid_domains")
	} else if given {
		if len(domains.URLs)+len(domains.Emails) == 0 {
			return nil, slackapi.Refuse("no_domains_provided")
		}
		if len(domains.URLs) > 50 || len(domains.Emails) > 50 {
			return nil, slackapi.Refuse("too_many_domains_provided")
		}
		config.URLs, config.Emails = domains.URLs, domains.Emails
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetAdminAppConfig(app.ID, app.Org, config) }); err != nil {
		return nil, err
	}
	return slackapi.Result{}, nil
}

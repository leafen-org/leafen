package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/store"
)

// The organization's other apps hear one installed or deleted, as Slack's
// org-wide apps do (app_installed needs no scope, app_deleted
// admin.apps:read): each app once, however many workspaces it is in.

// tellAppInstalled tells the organization's other apps one was installed.
func (w *web) tellAppInstalled(ctx context.Context, me caller, app store.App) {
	w.tellOrgApps(ctx, me, app, realtime.Event{"type": "app_installed", "user_id": me.user.ID}, "")
}

// tellAppDeleted tells the organization's other apps one was deleted.
func (w *web) tellAppDeleted(ctx context.Context, me caller, app store.App) {
	w.tellOrgApps(ctx, me, app, realtime.Event{"type": "app_deleted"}, "admin.apps:read")
}

func (w *web) tellOrgApps(ctx context.Context, me caller, app store.App, event realtime.Event, scope string) {
	installed, err := w.apps.installed(ctx)
	if err != nil {
		return
	}
	owner := ""
	if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{app.CreatedBy}); err == nil {
		owner = people[app.CreatedBy].ID
	}
	kind, _ := event["type"].(string)
	event["app_id"], event["app_name"], event["app_owner_id"] = app.ID, app.Name, owner
	event["team_id"], event["team_domain"] = me.workspace.ID, me.workspace.Domain
	told := map[string]bool{app.ID: true}
	for _, one := range installed {
		if one.installation.Org != app.Org || told[one.app.ID] {
			continue
		}
		asBot, asUser := one.manifest.Hears(kind)
		if asBot && one.installation.BotUser != 0 && (scope == "" || slices.Contains(one.installation.BotScopes, scope)) {
			told[one.app.ID] = true
			w.apps.tell(ctx, one, worded(kind, event, one.bot.ID), one.bot.ID, true)
			continue
		}
		if !asUser || scope != "" && !slices.Contains(one.installation.UserScopes, scope) {
			continue
		}
		if people, err := me.data.TokenPeople(ctx, one.installation.ID); err == nil && len(people) > 0 {
			told[one.app.ID] = true
			w.apps.tell(ctx, one, worded(kind, event, people[0].ID), people[0].ID, false)
		}
	}
}

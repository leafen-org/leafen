package app

import (
	"context"
	"strings"
)

// An app's own workspace names the app that keeps it (app_install_id): a page
// plugin's install, whose page opens in the pages at /apps/<slug>, or an app
// of the platform's place, "platform:" and the app's id (platform_app_tables.go),
// whose screen opens at the platform's /a/<slug>/. The person's list of
// workspaces and the card of a page they can't open say where "Open app"
// goes by its slug: a page plugin's read with its install, a platform app's
// as the platform names it (Service.AppSlugs) — none where the platform
// doesn't have the app or doesn't answer.

// workspaceAppSlug is the slug "Open app" goes to on the pages of the
// workspace an install keeps, given its page plugin's slug where it is one.
func workspaceAppSlug(ctx context.Context, installID, pluginSlug string) string {
	appID, platform := strings.CutPrefix(installID, platformAppInstallPrefix)
	if !platform {
		return pluginSlug
	}
	for _, service := range servicesOn() {
		if service.AppSlugs == nil || !serviceAnswers(ctx, service) {
			continue
		}
		if slug := service.AppSlugs(ctx)[appID]; slug != "" {
			return slug
		}
	}
	return ""
}

// platformAppWorkspace says an install is an app of the platform's place.
func platformAppWorkspace(installID string) bool {
	return strings.HasPrefix(installID, platformAppInstallPrefix)
}

// fillWorkspaceAppSlugs gives the platform's apps' workspaces among a
// person's their apps' slugs.
func fillWorkspaceAppSlugs(rows []storedBootstrapWorkspace) {
	for index, row := range rows {
		if platformAppWorkspace(row.AppInstallID) {
			rows[index].AppSlug = workspaceAppSlug(context.Background(), row.AppInstallID, row.AppSlug)
		}
	}
}

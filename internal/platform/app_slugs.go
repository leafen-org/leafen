package platform

import "context"

// AppSlugs are the installed apps' slugs by their manifest id: each app's
// screen opens at Prefix + slug + "/". The pages name an app's own
// workspace there by the app's id, and their "Open app" on its pages goes to
// its screen by this (the server's app.Service.AppSlugs).
func (service *Service) AppSlugs(context.Context) map[string]string {
	slugs := map[string]string{}
	for _, app := range service.installedApps() {
		slugs[app.manifest.ID] = app.manifest.Slug
	}
	return slugs
}

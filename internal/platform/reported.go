package platform

import (
	"context"
	"maps"
	"slices"

	"leafen.org/leafen/internal/bugreport"
)

// AppsReported are the installed apps a report of a problem may be of: those
// a person may use, stopped ones too, or with all every one, each with where
// its source is, which its reports go to — as the catalog or the release it
// was installed from had it, and for one from a catalog that didn't say it
// then, as the catalog lists it now. An app of a file names none: who made
// it says so in its own words alone, which is no place to send anyone.
func (service *Service) AppsReported(ctx context.Context, userID string, all bool) []bugreport.InstalledApp {
	if !service.Answers(ctx) {
		return nil
	}
	usable, apps := service.usable(ctx, userID), []bugreport.InstalledApp{}
	for _, app := range service.installedApps() {
		if !all && !usable(app) {
			continue
		}
		each := bugreport.InstalledApp{ID: app.manifest.ID, Slug: app.manifest.Slug, Name: app.manifest.NameIn("en"),
			Names: slices.Sorted(maps.Values(app.manifest.Name)), Version: app.manifest.Version, Repository: app.source.Repo,
			Reviewed: app.source.Kind == sourceCatalog && app.source.Reviewed}
		if maker := app.manifest.Developer; maker != nil {
			each.Maker, each.MakerURL = maker.Name, maker.URL
		}
		if each.Repository == "" && app.source.Kind == sourceCatalog && service.checks.CatalogListed != nil {
			// dropped read: a catalog gone or that lists it no more says no repository, as one that never named it
			if listed, err := service.checks.CatalogListed(ctx, app.source.Catalog, app.manifest.ID); err == nil {
				each.Repository = listed.Repo
			}
		}
		apps = append(apps, each)
	}
	return apps
}

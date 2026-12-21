package platform

import (
	"cmp"
	"context"
	"slices"
)

// StartApp is an installed app as a person's start screen has it: "app:" and
// its slug, as the administration names it, its name in their language, and
// how many of its notices wait for them (notices.go).
type StartApp struct {
	ID, Name string
	Unread   int
}

// openable are the apps a person may open (audience.go), the first installed
// here first: a new app comes after those there already, and a new version
// keeps its app's place.
func (service *Service) openable(ctx context.Context, userID string) []*installed {
	usable := service.usable(ctx, userID)
	apps := slices.DeleteFunc(service.installedApps(), func(app *installed) bool { return !usable(app) })
	slices.SortStableFunc(apps, func(one, other *installed) int { return cmp.Compare(one.added, other.added) })
	return apps
}

// StartApps are the apps a person may open, for their start screen's order
// (the server's app.Service.StartApps).
func (service *Service) StartApps(ctx context.Context, userID string) []StartApp {
	if !service.Answers(ctx) {
		return nil
	}
	language, apps := service.language(ctx, userID), []StartApp{}
	for _, app := range service.openable(ctx, userID) {
		apps = append(apps, StartApp{ID: "app:" + app.manifest.Slug, Name: app.manifest.NameIn(language), Unread: service.unseen(ctx, app, userID)})
	}
	return apps
}

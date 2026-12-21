package servicemount

import (
	"context"

	"leafen.org/leafen/internal/app"
	"leafen.org/leafen/internal/platformmount"
)

// mountPlatform mounts the platform layer under /a/ (internal/platformmount);
// a build without apps (leafen_noapps) has none, mounts nothing and keeps no
// platform.db.
func mountPlatform() {
	service, on := platformmount.Make()
	if !on {
		return
	}
	// The drive offers the apps that open or make its files (drive.go).
	platformDriveApps = service.DriveApps
	// Each of its apps is installed and removed by itself: the platform isn't turned off as a whole (app.Service's Always).
	app.RegisterService(app.Service{Name: service.Name, Title: service.Title, Always: true, Prefix: service.Prefix, Routes: service.Routes,
		Answers: service.Answers, Changes: service.Changes, Delivery: service.Delivery, Departure: service.Departure,
		AgentAsks: service.AgentAsks, AppQuestion: service.AppQuestion, ToolGroups: service.ToolGroups, AppsInstalled: service.AppsInstalled,
		Shutdown: service.Shutdown, AppNames: service.AppNames, AppSlugs: service.AppSlugs, Methods: service.Methods, OpenToAnyone: service.OpenToAnyone,
		FrameRoutes: service.FrameRoutes, BuildFiles: service.BuildFiles, Guest: service.Guest,
		AppPasswordPaths: func() []app.AppPasswordPath {
			paths := []app.AppPasswordPath{}
			for _, path := range service.AppPasswordPaths {
				paths = append(paths, app.AppPasswordPath{Path: path.Path, Name: path.Name})
			}
			return paths
		}(),
		PagesApps: func(ctx context.Context, userID string, all bool) []app.ServicePagesApp {
			apps := []app.ServicePagesApp{}
			for _, each := range service.PagesApps(ctx, userID, all) {
				apps = append(apps, app.ServicePagesApp(each))
			}
			return apps
		},
		StartApps: func(ctx context.Context, userID string) []app.ServiceStartApp {
			apps := []app.ServiceStartApp{}
			for _, each := range service.StartApps(ctx, userID) {
				apps = append(apps, app.ServiceStartApp(each))
			}
			return apps
		},
		Lines: func(ctx context.Context, userID string) []app.ServiceLine {
			lines := []app.ServiceLine{}
			for _, line := range service.Lines(ctx, userID) {
				lines = append(lines, app.ServiceLine(line))
			}
			return lines
		}})
}

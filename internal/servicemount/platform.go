package servicemount

import (
	"context"

	"leafen.org/leafen/internal/account"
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
	// It keeps the apps' own files, and asks who may see them (app_files.go).
	platformUsesApp, platformManagesApp, platformHandedApps, platformAboutApp, platformTakesFiles = service.UsesApp, service.ManagesApp, service.HandedApps, service.AboutApp, service.TakesFiles
	if driveForApps != nil {
		service.UseDrive(appDrive(driveForApps))
	}
	// Whom an app may be told of is whom the drive lets people find (drive.go).
	service.UseDirectory(familyDirectory(), driveOn)
	// Each of its apps is installed and removed by itself: the platform isn't turned off as a whole (app.Service's Always).
	app.RegisterService(app.Service{Name: service.Name, Title: service.Title, Always: true, Prefix: service.Prefix, Routes: service.Routes,
		Answers: service.Answers, Changes: service.Changes, Delivery: service.Delivery, Departure: service.Departure,
		AgentAsks: service.AgentAsks, AgentNames: service.AgentNames, AgentSends: service.AgentSends, AppQuestion: service.AppQuestion,
		ToolGroups: service.ToolGroups, AppsInstalled: service.AppsInstalled, UpdateApp: service.UpdateApp,
		Standings:   account.Standings{Opens: service.OpenToCompany},
		UpdateWaits: service.UpdateWaits, ServerSet: service.ServerSet,
		AddressAtOutside: service.AddressAtOutside, CalledFromOutside: service.CalledFromOutside,
		Shutdown: service.Shutdown, StoreTaken: service.StoreTaken, AppNames: service.AppNames, AppsReported: service.AppsReported,
		AppOutgrown: service.AppOutgrown, AppPictures: service.AppPictures, AppSlugs: service.AppSlugs, Methods: service.Methods,
		OpenToAnyone: service.OpenToAnyone, ShortAddress: service.ShortAddress, BringIn: service.BringIn,
		FrameRoutes: service.FrameRoutes, BuildFiles: service.BuildFiles, Guest: service.Guest,
		BodyLimits: func() []app.BodyLimit {
			limits := []app.BodyLimit{}
			for route, most := range service.BodyLimits {
				limits = append(limits, app.BodyLimit{Route: route, Bytes: most})
			}
			return limits
		}(),
		AppPasswordPaths: func() []app.AppPasswordPath {
			paths := []app.AppPasswordPath{}
			for _, path := range service.AppPasswordPaths {
				paths = append(paths, app.AppPasswordPath{Path: path.Path, Name: path.Name, Wanted: path.Wanted})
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
		LargestApps: func(ctx context.Context, userID string, most int) []app.ServiceAppUse {
			uses := []app.ServiceAppUse{}
			for _, each := range service.LargestApps(ctx, userID, most) {
				uses = append(uses, app.ServiceAppUse(each))
			}
			return uses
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
				lines = append(lines, app.ServiceLine{ID: line.ID, Name: line.Name, Path: line.Path, Icon: line.Icon,
					People: line.People, StorageBytes: line.StorageBytes})
			}
			return lines
		}})
}

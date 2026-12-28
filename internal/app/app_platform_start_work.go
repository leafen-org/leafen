//go:build !leafen_noapps

package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// startAppPlatformWorkers starts the app platform's own work as the server
// starts: the apps' workers, the events the platform's apps hear of in their
// places (platform_app_table_delivery.go), the saving of their usage, the
// upkeep of the record of their runs and their long runs. Leafen installs no
// app by itself: the office's editors, which a person's Word, Excel,
// PowerPoint and Hangul files open in, are the office's own, not apps
// (leafen-drive/drive engine_packages.go).
func startAppPlatformWorkers(app core.App, background *appPlatformBackground) {
	startAppWorkerExecutor(app, background)
	startPlatformAppEventDelivery(app, background)
	followAppPeople(app)
	startAppUsageSaving(app, background)
	startAppRunLogUpkeep(app, background)
	startAppLongRunner(app, background)
	startAppFilesBack(app, background)
}

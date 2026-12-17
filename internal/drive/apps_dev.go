//go:build leafen_devdrive

package drive

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"leafen.org/leafen/internal/drive/v3"
)

// For development only. A drive built with the tag leafen_devdrive lists the
// apps the file LEAFEN_DEV_DRIVE_APPS names — a JSON list of v3.InstalledApp
// — as installed for everyone where the server lists none (the platform off,
// or no app installed yet), so Open with, New › More, Manage apps and the API
// controls can be tried before an app is installed. Release builds carry no
// such tag.
func init() {
	file := os.Getenv("LEAFEN_DEV_DRIVE_APPS")
	if file == "" {
		return
	}
	text, err := os.ReadFile(file)
	var apps []v3.InstalledApp
	if err == nil {
		err = json.Unmarshal(text, &apps)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "leafen: development drive apps: LEAFEN_DEV_DRIVE_APPS=%s: %v\n", file, err)
		return
	}
	devInstalledApps = func(context.Context, string, bool) ([]v3.InstalledApp, error) {
		return append([]v3.InstalledApp(nil), apps...), nil
	}
}

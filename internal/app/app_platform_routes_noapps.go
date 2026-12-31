//go:build leafen_noapps

package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"leafen.org/leafen/internal/bugreport"
)

// A certified build leaves the app platform out: no app routes, no workers,
// and the settings window draws no app section.

const appPlatformAvailable = false

// A note about outside sign-ins opens the sign-in settings: there are no
// apps' settings in this build (auth_provider_redirects.go).
const appNoticeAdministratorTarget = "/server/providers"

func registerAppPlatformRoutes(*core.ServeEvent) {}

// There are no app frames in this build (frame_routes.go).
func appFrameRoutes() []string { return nil }

func startAppPlatformUpkeep(core.App) func(context.Context) error {
	return func(context.Context) error { return nil }
}

func registerMCPAppTools(*mcp.Server, core.App) {}

// There are no page plugins for a report to be of.
func bugReportPlugins(core.App, bugReportBy, bool) ([]bugreport.InstalledApp, error) { return nil, nil }

// This build reads no catalogs, whose lists revoke a version.
func appPackageRevoked(core.App, string) (bool, error) { return false, nil }

// No app has tools whose descriptions could run long (mcp_tool_description_limit.go).
func appAgentToolDescriptionsRoom() error { return nil }

// No app has tools for an agent's instructions to name.
func appAgentInstructions(core.App, mcpAuthority) (string, string) { return "", "" }

// No app is here for its maker's name to be read.
func appDeveloperClaimed(core.App, appManifest, string) bool { return false }

package app

import (
	"context"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// serviceCatalogPackage is an app on the app platform a trusted catalog
// lists, its package downloaded and checked (account.Checks.CatalogPackage),
// or, without download, as its entry has it (CatalogListed); a build without
// apps has no catalogs (app_platform_catalog_service_apps.go).
var serviceCatalogPackage = func(context.Context, core.App, string, string, bool) (account.CatalogPackage, error) {
	return account.CatalogPackage{}, errors.New("this server keeps no catalogs of apps")
}

// serviceVersionChange is what installing a version does to the one installed
// (account.Checks.VersionChange); a build without apps tells none apart
// (app_platform_store.go appVersionChange).
var serviceVersionChange = func(string, string) string { return "update" }

// VersionChange is it for the app platform's commands (internal/platformmount).
func VersionChange(installed, next string) string { return serviceVersionChange(installed, next) }

// serviceGitHubPackage is an app on the app platform a GitHub release holds,
// downloaded (account.Checks.GitHubPackage); a build without apps installs
// none from GitHub (app_platform_github.go).
var serviceGitHubPackage = func(context.Context, core.App, string, string) (account.GitHubPackage, error) {
	return account.GitHubPackage{}, errors.New("this server installs no apps from GitHub")
}

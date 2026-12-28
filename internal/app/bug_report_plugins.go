//go:build !leafen_noapps

package app

import (
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/applisting"
	"leafen.org/leafen/internal/bugreport"
)

// bugReportPlugins are the page plugins a report may be of: those the
// connection's person may use, stopped ones too, within what the connection
// reaches of them, or with all every one installed here.
func bugReportPlugins(app core.App, by bugReportBy, all bool) ([]bugreport.InstalledApp, error) {
	plugins, err := grantedApps(app, by.userID, "[[removed_at]] = 0")
	if err != nil {
		return nil, err
	}
	if by.authority != nil {
		if plugins, err = appAgentInWorkspaces(app, plugins, by.authority.owner(), by.authority.WorkspaceIDs); err != nil {
			return nil, err
		}
	}
	if all {
		installs, err := loadAppInstalls(app, "[[removed_at]] = 0", dbx.Params{})
		if err != nil {
			return nil, err
		}
		for _, install := range installs {
			_, manifest, err := loadAppPackage(app, install.PackageHash)
			if err != nil {
				return nil, err
			}
			plugins = append(plugins, usableApp{Install: install, Manifest: manifest})
		}
	}
	if by.authority != nil {
		if plugins, err = appAgentChosen(app, *by.authority, plugins); err != nil {
			return nil, err
		}
	}
	reported := []bugreport.InstalledApp{}
	for _, plugin := range plugins {
		// One the person has in more than one organization is one plugin.
		if slices.ContainsFunc(reported, func(each bugreport.InstalledApp) bool { return each.ID == plugin.Install.AppID }) {
			continue
		}
		repository, reviewed, err := appPluginRepository(app, plugin.Install)
		if err != nil {
			return nil, err
		}
		reported = append(reported, bugreport.InstalledApp{ID: plugin.Install.AppID, Slug: plugin.Install.Slug, Name: appDisplayName(plugin.Manifest),
			Names: slices.Sorted(maps.Values(plugin.Manifest.Name)), Version: plugin.Manifest.Version,
			Maker: plugin.Manifest.Developer.Name, MakerURL: plugin.Manifest.Developer.URL, Repository: repository, Reviewed: reviewed})
	}
	return reported, nil
}

// appPluginRepository is where the source of the version installed is:
// Leafen's own repository for a plugin it carries, else what was kept as its
// package came, and for one from a catalog kept before that was, what the
// catalog's entry of the plugin says now; "" where none does. reviewed says
// it came from Leafen's own list, or with Leafen.
func appPluginRepository(app core.App, install storedAppInstall) (repository string, reviewed bool, err error) {
	kept := struct {
		Trust      string `db:"trust"`
		CatalogID  string `db:"catalog_id"`
		Repository string `db:"repository"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[trust]], [[catalog_id]], [[repository]] FROM {{leafen_app_packages}} WHERE [[hash]] = {:hash}`).
		Bind(dbx.Params{"hash": install.PackageHash}).One(&kept); err != nil {
		return "", false, err
	}
	reviewed = kept.Trust == appTrustBuiltin || kept.CatalogID == appOfficialCatalogID
	switch {
	case kept.Trust == appTrustBuiltin:
		return bugReportForm.Repository, reviewed, nil
	case kept.Repository != "" || kept.CatalogID == "":
		return kept.Repository, reviewed, nil
	}
	catalogs := []storedAppCatalog{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[index_json]] FROM {{leafen_app_catalogs}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": kept.CatalogID}).All(&catalogs); err != nil {
		return "", reviewed, err
	}
	for _, catalog := range catalogs {
		index, read := readAppCatalogIndex(catalog)
		if !read {
			continue
		}
		for _, entry := range index.Apps {
			if entry.ID == install.AppID {
				return applisting.RepoName(entry.Repo), reviewed, nil
			}
		}
	}
	return "", reviewed, nil
}

// keepAppPackageRepository keeps where a package's source is, as the release
// it was downloaded from has it. A catalog's word on it stands
// (fetchAppCatalogPackage), and a plugin Leafen carries is Leafen's.
func keepAppPackageRepository(app core.App, hash, repository string) error {
	_, err := app.DB().NewQuery(`UPDATE {{leafen_app_packages}} SET [[repository]] = {:repository}
		WHERE [[hash]] = {:hash} AND [[trust]] != 'builtin' AND ([[repository]] = '' OR [[catalog_id]] = '')`).
		Bind(dbx.Params{"repository": applisting.RepoName(repository), "hash": hash}).Execute()
	return err
}

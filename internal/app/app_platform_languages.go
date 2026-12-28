package app

import (
	"iter"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/appwords"
)

// appLanguages are the languages a page plugin speaks, as the app platform
// says them of its apps (internal/platform/spoken.go); none for one that says
// none of itself.
func appLanguages(app core.App, packageHash string, names map[string]string) ([]string, error) {
	paths := []string{}
	err := app.DB().NewQuery(`SELECT [[path]] FROM {{leafen_app_package_files}}
		WHERE [[package_hash]] = {:hash} AND [[path]] >= 'ui/locales/' AND [[path]] < 'ui/locales/~'`).Bind(dbx.Params{"hash": packageHash}).Column(&paths)
	if err != nil {
		return nil, err
	}
	languages, sure := appwords.SpokenBy(slices.Values(paths), names)
	if !sure {
		return nil, nil
	}
	return languages, nil
}

// packagePaths are the paths of a package's files.
func packagePaths(files []appPackageFile) iter.Seq[string] {
	return func(yield func(string) bool) {
		for _, file := range files {
			if !yield(file.Path) {
				return
			}
		}
	}
}

package platform

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/appwords"
)

// spoken are the languages each installed app speaks, by its slug: those its
// screen has words in and those it is named in. An app that says none of
// itself isn't among them, as no one can say what its screen is in.
func (service *Service) spoken(ctx context.Context) (map[string][]string, error) {
	rows, err := service.db.QueryContext(ctx, `SELECT slug, path FROM apps JOIN app_files USING (slug) WHERE path >= ? AND path < ?`,
		localesFolder, localesFolder+"~")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	paths := map[string][]string{}
	for rows.Next() {
		slug, path := "", ""
		if err := rows.Scan(&slug, &path); err != nil {
			return nil, err
		}
		paths[slug] = append(paths[slug], path)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	spoken := map[string][]string{}
	for _, app := range service.installedApps() {
		if languages, sure := appwords.SpokenBy(slices.Values(paths[app.manifest.Slug]), app.manifest.Name); sure {
			spoken[app.manifest.Slug] = languages
		}
	}
	return spoken, nil
}

package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"leafen.org/leafen/internal/datafiles"
)

// appKept reads whose data an app's file is of platform.db beside it: the app
// installed under the slug, or the one removed from it.
func appKept(slug string) func(ctx context.Context, dataDir string) (datafiles.App, error) {
	return func(ctx context.Context, dataDir string) (app datafiles.App, err error) {
		err = datafiles.OpenAt(dataDir, datafiles.File{Name: FileName}, func(db *sql.DB) error {
			names, manifest := "", ""
			err := db.QueryRowContext(ctx, `SELECT app_id, version, manifest FROM apps WHERE slug = ?`, slug).Scan(&app.ID, &app.Version, &manifest)
			if err == nil {
				said := struct {
					Name map[string]string `json:"name"`
				}{}
				err = json.Unmarshal([]byte(manifest), &said)
				app.Names = said.Name
				return err
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if err := db.QueryRowContext(ctx, `SELECT app_id, name FROM removed_apps WHERE slug = ?`, slug).Scan(&app.ID, &names); err != nil {
				return err
			}
			return json.Unmarshal([]byte(names), &app.Names)
		})
		return app, err
	}
}

// appFileNames are the files of the apps platform.db says are installed, or
// removed with their data kept.
func appFileNames(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT slug FROM apps UNION SELECT slug FROM removed_apps ORDER BY slug`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		slug := ""
		if err := rows.Scan(&slug); err != nil {
			return nil, err
		}
		names = append(names, appFilePrefix+slug+".db")
	}
	return names, rows.Err()
}

package app

import (
	"bytes"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1069: a view made before each view kept an order of its rows of its own is
// given the one its rows show in now, so that a row dragged in one view of a
// database moves in no other. The rule is a new view's
// (database_view_own_order.go): a view of more rows than one places, or whose
// settings would grow past what they may hold, goes on sharing its
// database's order.

const nativeViewsOwnOrderChecksum = "acc90773b3bd8336dbc391185022631a67a2ba3600a6be7438a564be7f9aab78"

func giveViewsTheirOwnOrder(app core.App) error {
	views := []struct {
		ID           string `db:"id"`
		DataSourceID string `db:"data_source_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[data_source_id]] FROM {{leafen_database_views}}
		WHERE json_valid([[config]]) AND json_type([[config]]) = 'object'
			AND COALESCE(json_type([[config]], '$.rowOrder'), 'null') = 'null'
		ORDER BY [[data_source_id]], [[id]]
	`).All(&views); err != nil {
		return err
	}
	given, source, order := 0, "", databaseNaturalOrder{}
	for index, view := range views {
		if index == 0 || view.DataSourceID != source {
			var err error
			if order, err = databaseRowsAsPlaced(app, view.DataSourceID, nil); err != nil {
				return err
			}
			source = view.DataSourceID
		}
		config := ""
		named := dbx.Params{"id": view.ID}
		if err := app.DB().NewQuery(`SELECT [[config]] FROM {{leafen_database_views}} WHERE [[id]] = {:id}`).
			Bind(named).Row(&config); err != nil {
			return err
		}
		ordered, err := withPlacedRowOrder([]byte(config), order)
		if err != nil {
			return err
		}
		if bytes.Equal(ordered, []byte(config)) {
			continue
		}
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_database_views}} SET [[config]] = {:config} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": view.ID, "config": string(ordered)}).Execute(); err != nil {
			return err
		}
		given++
	}
	if given > 0 {
		app.Logger().Info("views given an order of their rows of their own", "views", given)
	}
	return nil
}

func validateViewsOwnOrder(app core.App) error {
	for _, table := range []string{"leafen_database_views", "leafen_database_rows", "leafen_data_sources"} {
		if !app.HasTable(table) {
			return errors.New("views' own order: the table " + table + " is missing")
		}
	}
	return nil
}

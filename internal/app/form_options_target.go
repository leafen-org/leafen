package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// nameFormOptionTarget says where a relation's list searches, "〈데이터베이스〉
// 내 검색", with the source's own icon before its name ("🍎 사과 DB 내 검색");
// none where it has none, the cylinder then.
func nameFormOptionTarget(app core.App, principalID, source string, response *formOptionsResponse) error {
	row := struct {
		Title    string `db:"title"`
		Icon     string `db:"icon"`
		IconType string `db:"icon_type"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[title]], [[icon]], [[icon_type]] FROM {{leafen_data_sources}} WHERE [[id]] = {:source}`).
		Bind(dbx.Params{"source": source}).One(&row); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	sourceNamesAsReadBy(app, formAnswererCloser(app, principalID), map[string]*string{source: &row.Title})
	response.TargetTitle = row.Title
	if row.Icon != "" && row.IconType != "" && row.IconType != graphDataSourceIconNone {
		response.TargetIcon, response.TargetIconType = row.Icon, row.IconType
	}
	return nil
}

// formAnswererCloser is the closer of whoever answers a form: without an
// account, every page a name mentions is closed.
func formAnswererCloser(app core.App, principalID string) func() searchMentionCloser {
	if principalID == "" {
		return func() searchMentionCloser { return everyMentionClosed() }
	}
	return readerCloser(app, principalID)
}

// nameFormOptionRows names the pages a relation's list offers as whoever
// answers the form reads them.
func nameFormOptionRows(app core.App, principalID string, rows []storedFormRelationOption) []storedFormRelationOption {
	titles := make(map[string]*string, len(rows))
	for index := range rows {
		titles[rows[index].ID] = &rows[index].Name
	}
	pageTitlesAsReadBy(app, formAnswererCloser(app, principalID), titles, true)
	return rows
}

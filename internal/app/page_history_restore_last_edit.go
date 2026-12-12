package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A version restore puts back what the page held, and is no edit of it: the
// page keeps who edited it last and when: its ⋯ menu's "최종 편집 일시" and
// its public API last_edited_time stay at the edit before the restore. The
// sidebar's sections in last-edited order keep
// the page where it was, and its edit time reads as before wherever it shows.
// The time is read once the page's last typing is kept with its latest
// version, which is an edit of it, and put back once the restore wrote the
// page's record, its blocks and its sub-pages.
type pageLastEdit struct {
	EditedAt string `db:"updated"`
	EditedBy string `db:"last_edited_by"`
}

func readPageLastEdit(app core.App, pageID string) (pageLastEdit, error) {
	edit := pageLastEdit{}
	err := app.DB().NewQuery(`
		SELECT [[updated]], [[last_edited_by]] FROM {{leafen_pages}} WHERE [[id]] = {:pageId}
	`).Bind(dbx.Params{"pageId": pageID}).One(&edit)
	return edit, err
}

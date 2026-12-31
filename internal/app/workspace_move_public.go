package app

import (
	"cmp"
	"encoding/json"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a workspace has open to the web doesn't open by itself on the server it
// moves to: its pages with a web link and its sites arrive off, and its forms
// open to its members alone (broughtFormViewConfig). So the move says how many
// there are before it starts, its report says how many the old server still
// has, and the new server names each to open again (readWorkspaceMovedSummary).
// Until then the pages and sites still open on the old server, where a form
// takes no answers from the move's start on (workspace_move_follow.go,
// form_moved.go).

// workspaceMovePublic is how much of a workspace is open to the web here:
// pages with a web link, sites, and forms anyone with their link may answer.
type workspaceMovePublic struct {
	Links int `json:"links"`
	Sites int `json:"sites"`
	Forms int `json:"forms"`
}

// workspaceMovePublicOf counts it, or is nil where nothing is. Of one that
// moved, its forms open to the web again on its new server are left out; its
// pages and sites are taken down here once they are.
func workspaceMovePublicOf(app core.App, workspaceID string) (*workspaceMovePublic, error) {
	public := workspaceMovePublic{}
	openThere, err := json.Marshal(append([]string{}, movedFormsOpenThere(workspaceID)...))
	if err != nil {
		return nil, err
	}
	if _, err := queryRow(app.DB().NewQuery(`SELECT
		(SELECT COUNT(*) FROM {{leafen_public_share_links}} [[link]]
			JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[link]].[[root_page_id]] AND `+pageOutOfTrashPathSQL("[[page]].[[id]]")+`
			WHERE [[link]].[[workspace_id]] = {:workspace} AND [[link]].[[web_enabled]] = 1
				AND ([[link]].[[expires_at]] = '' OR julianday([[link]].[[expires_at]]) > julianday({:now}))),
		(SELECT COUNT(*) FROM {{leafen_public_sites}} [[site]]
			JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[site]].[[root_page_id]] AND `+pageOutOfTrashPathSQL("[[page]].[[id]]")+`
			WHERE [[site]].[[workspace_id]] = {:workspace} AND [[site]].[[published]] = 1),
		(SELECT COUNT(*) FROM {{leafen_form_links}} [[form]]
			JOIN {{leafen_database_views}} [[view]] ON [[view]].[[id]] = [[form]].[[view_id]] AND [[view]].[[type]] = '`+graphViewTypeForm+`'
			JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[form]].[[page_id]] AND `+pageOutOfTrashPathSQL("[[page]].[[id]]")+`
			WHERE [[form]].[[workspace_id]] = {:workspace} AND [[form]].[[enabled]] = 1 AND [[form]].[[audience]] = '`+formAudienceWeb+`'
				AND [[form]].[[view_id]] NOT IN (SELECT [[value]] FROM json_each({:openThere})))`).
		Bind(dbx.Params{"workspace": workspaceID, "openThere": string(openThere), "now": time.Now().UTC().Format(time.RFC3339Nano)}), &public.Links, &public.Sites, &public.Forms); err != nil {
		return nil, err
	}
	if public == (workspaceMovePublic{}) {
		return nil, nil
	}
	return &public, nil
}

// workspaceMoveForm is a form open to the web on the old server: its
// database's page and its view, which keep their IDs.
type workspaceMoveForm struct {
	PageID string `db:"page_id" json:"pageId"`
	ViewID string `db:"view_id" json:"viewId"`
}

// workspaceMovedForm is one to open to the web again here: its title, and its
// place, the database that shows it at its view.
type workspaceMovedForm struct {
	PageID string `json:"pageId"`
	ViewID string `json:"viewId"`
	Title  string `json:"title"`
}

// workspaceMovedForms are those of the forms the old server had open to the
// web that came in here and aren't open to it.
func workspaceMovedForms(app core.App, workspaceID string, forms []workspaceMoveForm) []workspaceMovedForm {
	closed := []workspaceMovedForm{}
	if len(forms) == 0 {
		return closed
	}
	views := make([]string, len(forms))
	for index, form := range forms {
		views[index] = form.ViewID
	}
	asked, err := json.Marshal(views)
	if err != nil {
		return closed
	}
	rows := []struct {
		PageID string `db:"page_id"`
		ViewID string `db:"view_id"`
		Place  string `db:"place"`
		Name   string `db:"name"`
		Config string `db:"config"`
	}{}
	// dropped read: what a moved workspace's screen shows only, as its pages
	// are; unread, no form is named to open again.
	if err := app.DB().NewQuery(`
		SELECT [[view]].[[page_id]], [[view]].[[id]] AS [[view_id]], [[view]].[[name]], [[view]].[[config]],
			COALESCE((SELECT [[container]].[[block_id]] FROM {{leafen_database_container_views}} [[membership]]
				JOIN {{leafen_database_containers}} [[container]] ON [[container]].[[id]] = [[membership]].[[container_id]]
				WHERE [[membership]].[[page_id]] = [[view]].[[page_id]] AND [[membership]].[[view_id]] = [[view]].[[id]]
				ORDER BY [[container]].[[position]], [[container]].[[id]] LIMIT 1), '') AS [[place]]
		FROM {{leafen_database_views}} [[view]]
		JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[view]].[[page_id]] AND [[page]].[[workspace]] = {:workspace}
			AND ` + pageOutOfTrashPathSQL("[[page]].[[id]]") + `
		WHERE [[view]].[[id]] IN (SELECT [[value]] FROM json_each({:views})) AND [[view]].[[type]] = '` + graphViewTypeForm + `'
			AND NOT EXISTS (SELECT 1 FROM {{leafen_form_links}} [[form]] WHERE [[form]].[[view_id]] = [[view]].[[id]]
				AND [[form]].[[enabled]] = 1 AND [[form]].[[audience]] = '` + formAudienceWeb + `')
		ORDER BY [[view]].[[page_id]], [[view]].[[position]], [[view]].[[id]]`).
		Bind(dbx.Params{"workspace": workspaceID, "views": string(asked)}).All(&rows); err != nil {
		return closed
	}
	for _, row := range rows {
		// dropped read: its name only; settings that don't read leave it the view's.
		form, _ := storedFormOf(formViewSettings(row.Config))
		closed = append(closed, workspaceMovedForm{PageID: cmp.Or(row.Place, row.PageID), ViewID: row.ViewID,
			Title: cmp.Or(strings.TrimSpace(form.Title), row.Name)})
	}
	return closed
}

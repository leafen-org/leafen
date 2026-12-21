package v3

import (
	"context"
	"net/http"
	"time"
)

// Whether a person is told when a file's content changes, as the original
// editors' notification settings ask under "Edits": when content is added or
// removed, or never (the default) — and a spreadsheet's notification rules,
// by email right away or once a day. Each person chooses for a file; whoever
// asked is told when someone else changes it — right away meaning once an
// hour at most, which is what a run of saves while someone edits comes to,
// daily once a day at most — by mail and push, as the original tells them,
// while the file is still theirs to open.

// editToldEvery is how often at most a person is told of a file's changes,
// by the level they chose.
var editToldEvery = map[string]time.Duration{"changes": time.Hour, "daily": 24 * time.Hour}

func (api *API) editRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle(editNotificationsGetHTTPMethod+" "+editNotificationsGetPath, api.editLevelOf)
	handle(editNotificationsUpdateHTTPMethod+" "+editNotificationsUpdatePath, api.editLevelOf)
	// A file made new and left as it was made, as its editor's page goes (editor_untouched.go).
	handle(editorUntouchedHTTPMethod+" "+editorUntouchedPath, api.leftUntouched)
}

// editLevelOf answers a person's choice for a file, changed first where they
// change it (contracts/drive-edit-notifications-wire.json).
func (api *API) editLevelOf(response http.ResponseWriter, request *http.Request, person member) {
	item, ok := api.commentable(response, request, person, "reader")
	if !ok {
		return
	}
	ctx := request.Context()
	if request.Method == http.MethodPatch {
		var wanted editNotificationsChangeWire
		if err := readJSON(request.Body, &wanted); err != nil {
			writeUnreadJSON(response, err)
			return
		}
		if _, known := editToldEvery[wanted.Level]; !known && wanted.Level != "none" {
			writeInvalid(response, "The level must be changes, daily or none.")
			return
		}
		if _, err := api.store.DB().ExecContext(ctx, `INSERT INTO edit_levels (file_id, user_id, level) VALUES (?, ?, ?)
			ON CONFLICT (file_id, user_id) DO UPDATE SET level = excluded.level`, item.ID, person.UserID, wanted.Level); err != nil {
			writeBackendError(response)
			return
		}
	}
	level := "none"
	_ = api.store.DB().QueryRowContext(ctx, `SELECT level FROM edit_levels WHERE file_id = ? AND user_id = ?`, item.ID, person.UserID).Scan(&level)
	writeJSON(response, http.StatusOK, written(editNotificationsWire{Kind: "drive#editNotifications", Level: level}))
}

// tellEdits tells those who asked that a file's content was changed by
// person, each once an hour at most and while they may still open it.
func (api *API) tellEdits(ctx context.Context, q querier, person member, item *file) error {
	rows, err := q.QueryContext(ctx, `SELECT user_id, level, last_told FROM edit_levels WHERE file_id = ? AND level IN ('changes', 'daily') AND user_id <> ?`,
		item.ID, person.UserID)
	if err != nil {
		return err
	}
	type asker struct{ user, level, told string }
	var askers []asker
	for rows.Next() {
		var one asker
		if err := rows.Scan(&one.user, &one.level, &one.told); err != nil {
			rows.Close()
			return err
		}
		askers = append(askers, one)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, one := range askers {
		if told, err := time.Parse(timeLayout, one.told); err == nil && now.Sub(told) < editToldEvery[one.level] {
			continue
		}
		if !api.opens(ctx, q, item, one.user) {
			continue
		}
		if err := tell(ctx, q, notice{user: one.user, kind: "edit", file: item.ID, actor: person.UserID}); err != nil {
			return err
		}
		if _, err := q.ExecContext(ctx, `UPDATE edit_levels SET last_told = ? WHERE file_id = ? AND user_id = ?`,
			now.Format(timeLayout), item.ID, one.user); err != nil {
			return err
		}
	}
	return nil
}

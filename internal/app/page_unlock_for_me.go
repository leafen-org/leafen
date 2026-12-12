package app

import (
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person's own unlock of a locked page, a database page's too, carries
// when it was made, and an unlock made while one stands — in another tab,
// another session or by an agent — takes a later time. Locking the page
// again for them may name the unlock it ends (unlockedAt): one made since
// stands. A tab's "다시 잠금" first asks its person's other tabs whether one
// holds the page open, which takes a moment, and another session's unlock
// arriving meanwhile was ended by it, the server unable to tell the two
// apart. A tab tells an unlock a closed tab left, which it ends, from one
// made elsewhere since it showed the page, which it leaves, by that time too
// (web lib/pageUnlockSession.ts). An unlock reaching a page unlocked for
// everyone meanwhile stands too, for when it is locked again: the person
// pressed it on the page shown locked as another session unlocked it, and
// the tab keeps its own through that, its unlock never leaving the tab.

// pageLockForMeChange is a change of a page's lock for one person: unlocked,
// or locked again — then, with EndsMadeBy (Unix ms), only for an unlock made
// by then.
type pageLockForMeChange struct {
	Unlocked   bool
	EndsMadeBy int64
}

// writePageLockForMe unlocks the page for the person, or locks it for them
// again; the unlock of a page unlocked for everyone stands for its lock.
func writePageLockForMe(app core.App, pageID, principalID, workspaceID string, change pageLockForMeChange) error {
	params := dbx.Params{"pageId": pageID, "principalId": principalID}
	if change.Unlocked {
		params["workspaceId"], params["now"] = workspaceID, time.Now().UnixMilli()
		_, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_page_lock_unlocks}} ([[page_id]], [[principal_id]], [[workspace_id]], [[created_at]])
			VALUES ({:pageId}, {:principalId}, {:workspaceId}, {:now})
			ON CONFLICT ([[page_id]], [[principal_id]]) DO UPDATE SET [[created_at]] = MAX(excluded.[[created_at]], [[created_at]] + 1)
		`).Bind(params).Execute()
		return err
	}
	query := `DELETE FROM {{leafen_page_lock_unlocks}} WHERE [[page_id]] = {:pageId} AND [[principal_id]] = {:principalId}`
	if change.EndsMadeBy > 0 {
		query += ` AND [[created_at]] <= {:madeBy}`
		params["madeBy"] = change.EndsMadeBy
	}
	_, err := app.DB().NewQuery(query).Bind(params).Execute()
	return err
}

// pageUnlockForMe says whether the person unlocked the page for themselves,
// and when that unlock was made (Unix ms).
func pageUnlockForMe(app core.App, pageID, principalID string) (bool, int64, error) {
	var at int64
	err := app.DB().NewQuery(`
		SELECT [[created_at]] FROM {{leafen_page_lock_unlocks}}
		WHERE [[page_id]] = {:pageId} AND [[principal_id]] = {:principalId}
	`).Bind(dbx.Params{"pageId": pageID, "principalId": principalID}).Row(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return false, 0, nil
	}
	return err == nil, at, err
}

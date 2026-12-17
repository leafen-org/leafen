package app

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// A page's lock, its archive, its place — the page, teamspace, private pages
// or database it is in — and its going to the trash are each one thing a
// change sets whole: unlike its words, two changes of one don't merge. A
// device keeps such a change while the server is out of reach, or as its tab
// closes, and sends it when it can: made on the page as it is then, one
// pressed two days ago stood over what someone else had done to the same
// thing since — a page unlocked, moved or brought back meanwhile was locked,
// moved or in the trash again, and no one was told.
//
// So of two changes of one part of a page's state the one made last stands,
// for a page and for a database item's page alike. A kept change says how
// long ago it was made (madeMsAgo), not at what time: neither device's clock
// is asked. Each change of a part is noted with when it was made
// (leafen_page_state_changes), whichever way it came — the app, the public
// API, an agent, an automation —, and a kept one made before the last is
// refused as overtaken (pageStateChangedError), which its device tells its
// person. Changes of different parts don't meet: one locked here and moved
// there is both. A page no change is noted of takes the change as it comes.
//
// The order of a page among the pages beside it is not its place: a page
// dragged up or down its section overtakes nothing and is noted nowhere, so
// no drop is refused for another's. One made before the page went somewhere
// else is of the pages it left, and goes with it (pageMetadataStateOf).

// pageStatePart is a part of a page's state.
type pageStatePart string

const (
	pageStateLock    pageStatePart = "lock"
	pageStateArchive pageStatePart = "archive"
	pageStatePlace   pageStatePart = "place"
	pageStateTrash   pageStatePart = "trash"
)

// maxPageStateAfter is the most of a device's earlier changes one change names.
const maxPageStateAfter = 64

// pageStateChange is a change of a part of a page's state: its ID and when
// it was made; for one a device kept (Kept), the device's earlier changes
// of the page too, which went just before it and don't overtake it however
// long each was on its way (After).
type pageStateChange struct {
	ID     string
	MadeAt int64
	After  []string
	Kept   bool
}

// pageStateChangeNow is a change made as it comes, under its request's ID or, with none, one of its own.
func pageStateChangeNow(id string) pageStateChange {
	if id = strings.TrimSpace(id); id == "" {
		id = security.RandomString(20)
	}
	return pageStateChange{ID: id, MadeAt: time.Now().UTC().UnixMilli()}
}

// pageStateChangeAsked is the change a request asks: one that says how long
// ago it was made goes under an ID; false for one sent wrong.
func pageStateChangeAsked(id string, madeMsAgo *int64, after []string) (pageStateChange, bool) {
	change := pageStateChangeNow(id)
	if madeMsAgo == nil {
		return change, len(after) == 0
	}
	if *madeMsAgo < 0 || strings.TrimSpace(id) == "" || len(after) > maxPageStateAfter {
		return change, false
	}
	change.MadeAt, change.After, change.Kept = max(change.MadeAt-*madeMsAgo, 0), after, true
	return change, true
}

// pageStateOvertaken reports whether the part was changed after the change
// was made: by anyone, on another device of the same person too. A change
// noted later than now was noted by a clock since put back, and says nothing.
func pageStateOvertaken(app core.App, pageID string, part pageStatePart, change pageStateChange) (bool, error) {
	if !change.Kept {
		return false, nil
	}
	var id string
	var madeAt int64
	noted, err := queryRow(app.DB().NewQuery(`
		SELECT [[change_id]], [[made_at]] FROM {{leafen_page_state_changes}} WHERE [[page_id]] = {:pageId} AND [[part]] = {:part}
	`).Bind(dbx.Params{"pageId": pageID, "part": string(part)}), &id, &madeAt)
	if err != nil || !noted {
		return false, err
	}
	return madeAt > change.MadeAt && madeAt <= time.Now().UTC().UnixMilli() && id != change.ID && !slices.Contains(change.After, id), nil
}

// admitPageStateChange says whether a change of a part goes: not one
// overtaken, refused as such; nor one of a page already as it asks, which is
// left as it is, the change noted for those made before it that come later.
func admitPageStateChange(app core.App, pageID string, part pageStatePart, change pageStateChange, already bool) (bool, error) {
	overtaken, err := pageStateOvertaken(app, pageID, part, change)
	switch {
	case err != nil:
		return false, err
	case overtaken && !already:
		return false, pageStateChangedError(part)
	case already && !overtaken && change.Kept:
		return false, notePageStateChange(app, pageID, part, change)
	}
	return !already, nil
}

// admitPageMove refuses a page's move made before the last one of it.
func admitPageMove(app core.App, pageID string, made pageStateChange) error {
	_, err := admitPageStateChange(app, pageID, pageStatePlace, made, false)
	return err
}

// notePageStateChange notes a change of a part as the last of it, in the
// write that makes it; one with no ID is made as it comes.
func notePageStateChange(app core.App, pageID string, part pageStatePart, change pageStateChange) error {
	if change.ID == "" {
		change = pageStateChangeNow("")
	}
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_page_state_changes}} ([[page_id]], [[part]], [[change_id]], [[made_at]])
		VALUES ({:pageId}, {:part}, {:changeId}, {:madeAt})
		ON CONFLICT ([[page_id]], [[part]]) DO UPDATE SET [[change_id]] = excluded.[[change_id]], [[made_at]] = excluded.[[made_at]]
	`).Bind(dbx.Params{"pageId": pageID, "part": string(part), "changeId": change.ID, "madeAt": change.MadeAt}).Execute()
	return err
}

// pageStateChangedError refuses a change of a part overtaken by a later one.
func pageStateChangedError(part pageStatePart) error {
	refused := func(code, message string) error {
		return &graphRequestError{status: http.StatusConflict, code: code, message: message}
	}
	switch part {
	case pageStateLock:
		return refused(errorCodePageLockChanged, "The page was locked or unlocked after this change was made, so it stays as it is.")
	case pageStateArchive:
		return refused(errorCodePageArchiveChanged, "The page was archived or brought back after this change was made, so it stays as it is.")
	case pageStatePlace:
		return refused(errorCodePagePlaceChanged, "The page was moved after this change was made, so it stays where it is.")
	default:
		return refused(errorCodePageTrashChanged, "The page was moved to Trash or restored after this change was made, so it stays as it is.")
	}
}

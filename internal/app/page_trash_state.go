package app

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// applyPageTrashState is the single writer for reversible page-trash state.
// It preserves the first timestamp while a page remains trashed, clears it on
// restore, and never derives deletion time from unrelated page recency.
func applyPageTrashState(page *core.Record, inTrash bool, transitionAt string) {
	if !inTrash {
		page.Set("in_trash", false)
		page.Set("trashed_at", "")
		return
	}
	if page.GetBool("in_trash") {
		if existing := strings.TrimSpace(page.GetString("trashed_at")); existing != "" {
			page.Set("in_trash", true)
			return
		}
	}
	transitionAt = strings.TrimSpace(transitionAt)
	if transitionAt == "" {
		transitionAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	page.Set("in_trash", inTrash)
	page.Set("trashed_at", transitionAt)
}

// returnPageToTrash puts a page brought back from its 30 days after a
// deletion for good in the trash for 30 days from transitionAt, as a row, a
// template and a database brought back are: the time it went in starts
// again. Kept, a page held at the end of its 30 days there was due again at
// once and the trash's next cleanup held it again.
func returnPageToTrash(page *core.Record, transitionAt string) {
	applyPageTrashState(page, false, "")
	applyPageTrashState(page, true, transitionAt)
}

func pageTrashTimestamp(page *core.Record) *string {
	return optionalPageTrashTimestamp(page.GetString("trashed_at"))
}

func optionalPageTrashTimestamp(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

// pageInTrashPath reports whether a page is in the trash or sits under a page
// that is: a sub-page goes to the trash with the page that holds it.
func pageInTrashPath(app core.App, pageID string) (bool, error) {
	_, trashed, err := loadPageTrashEffect(app, pageID)
	return trashed, err
}

const errorCodePageInTrash = "LEAFEN_PAGE_IN_TRASH"

// pageTrashEffect names the page whose trash holds a page: the page itself or
// its nearest ancestor in the trash. A sub-page goes to the trash with the
// page that holds it and comes back when that page is restored, while a
// sub-page trashed on its own stays in the trash.
type pageTrashEffect struct {
	PageID    string `db:"page_id"`
	RootID    string `db:"root_id"`
	TrashedAt string `db:"trashed_at"`
}

// pageTrashWalkSQL walks from the pages the seed condition picks
// ([[walk_page]]) up through the pages above each (pageAncestryParentSQL) to
// the first one in the trash itself (pageInTrashSQL), as [[trash_walk]]
// (page_id, id, parent_id, in_trash, trashed_at): the one rule of what the
// trash holds — a page in it, and every page and database item under it —
// for pageOutOfTrashPathSQL to ask inside a list's own query; a page's own
// read of it is its life's (page_life.go), by the same steps.
func pageTrashWalkSQL(seed string) string {
	return `WITH RECURSIVE [[trash_walk]] ([[page_id]], [[id]], [[parent_id]], [[in_trash]], [[trashed_at]]) AS (
			SELECT [[walk_page]].[[id]], [[walk_page]].[[id]], ` + pageAncestryParentSQL("[[walk_page]]") + `,
				` + pageInTrashSQL("[[walk_page]]") + `, ` + pageTrashedAtSQL("[[walk_page]]") + `
			FROM {{leafen_pages}} [[walk_page]] WHERE ` + seed + `
			UNION
			SELECT [[trash_walk]].[[page_id]], [[walk_page]].[[id]], ` + pageAncestryParentSQL("[[walk_page]]") + `,
				` + pageInTrashSQL("[[walk_page]]") + `, ` + pageTrashedAtSQL("[[walk_page]]") + `
			FROM [[trash_walk]] JOIN {{leafen_pages}} [[walk_page]] ON [[walk_page]].[[id]] = [[trash_walk]].[[parent_id]]
			WHERE [[trash_walk]].[[parent_id]] != '' AND NOT [[trash_walk]].[[in_trash]]
		)`
}

// pageOutOfTrashPathSQL holds for the page the expression names while it is
// out of the trash with every page above it (pageTrashWalkSQL), for a list
// that counts in its own query what it lists. The expression is a bound
// value or a column of the outer query qualified by its own alias.
func pageOutOfTrashPathSQL(pageIDExpression string) string {
	return `NOT EXISTS (` + pageTrashWalkSQL(`[[walk_page]].[[id]] = `+pageIDExpression) + `
		SELECT 1 FROM [[trash_walk]] WHERE [[trash_walk]].[[in_trash]])`
}

// loadPageTrashEffects reads the trash of each page, as one read of its life
// sees it (page_life.go). Pages outside the trash are absent from the result.
func loadPageTrashEffects(app core.App, pageIDs []string) (map[string]pageTrashEffect, error) {
	effects := map[string]pageTrashEffect{}
	lives, err := readPageLives(app, pageIDs, true)
	if err != nil {
		return nil, err
	}
	for pageID, life := range lives {
		if effect, trashed := life.trashEffect(pageID); trashed {
			effects[pageID] = effect
		}
	}
	return effects, nil
}

// loadPageTrashEffect is a page's trash, read once a read scope with the
// rest of its life (readPageTrashLife).
func loadPageTrashEffect(app core.App, pageID string) (pageTrashEffect, bool, error) {
	life, err := readPageTrashLife(app, pageID)
	if err != nil {
		return pageTrashEffect{}, false, err
	}
	effect, trashed := life.trashEffect(pageID)
	return effect, trashed, nil
}

// pageInTrashError refuses a change to a page in the trash: a trashed page
// is read-only until it is restored.
func pageInTrashError() error {
	return &graphRequestError{
		status: http.StatusConflict, code: errorCodePageInTrash, message: pageInTrashMessage,
	}
}

const pageInTrashMessage = "A page in Trash can be edited after it's restored."

// newParentInTrashError refuses a page moved under one in the trash, or under
// one whose page above is: it is that page to restore, not the one moved.
func newParentInTrashError() error {
	return &graphRequestError{
		status: http.StatusConflict, code: errorCodePageInTrash,
		message: "The new parent is in Trash, or under a page that is. Restore that page first, or choose another place.",
	}
}

// placePageMetadataInputAgainstTrash keeps a page in the trash read-only and
// places a restored page where it can be seen. A page trashed on its own may
// only be restored, but for its maker's changes in its place while it is a
// draft (pageTrashHoldsOff); a restore whose parent is gone or still in the
// trash lands at the top of its section, as the page it lived under cannot
// show it. A sub-page of a trashed page leaves the trash only by moving out
// of it. Nothing moves into a page in the trash.
func placePageMetadataInputAgainstTrash(
	app core.App,
	actorID string,
	page *core.Record,
	input pageMetadataInput,
) (pageMetadataInput, error) {
	effect, trashed, err := loadPageTrashEffect(app, page.Id)
	if err != nil {
		return input, err
	}
	parentID := page.GetString("parent_id")
	switch {
	case trashed && effect.RootID == page.Id && input.InTrash:
		if input.ParentID != parentID {
			return input, pageInTrashError()
		}
		heldOff, err := pageTrashHoldsOff(app, page.Id, actorID)
		if err != nil {
			return input, err
		}
		if heldOff {
			return input, pageInTrashError()
		}
	case trashed && effect.RootID == page.Id:
		if input.ParentID == parentID && parentID != "" {
			hidden, err := pageParentHidesRestore(app, page, parentID)
			if err != nil {
				return input, err
			}
			if hidden {
				input.ParentID = ""
			}
		}
	case trashed && !input.InTrash && input.ParentID == parentID:
		return input, pageInTrashError()
	}
	if input.ParentID != "" && input.ParentID != parentID {
		destinationTrashed, err := pageInTrashPath(app, input.ParentID)
		if err != nil {
			return input, err
		}
		if destinationTrashed {
			return input, newParentInTrashError()
		}
	}
	return input, nil
}

func pageParentHidesRestore(app core.App, page *core.Record, parentID string) (bool, error) {
	parent, err := app.FindRecordById(pagesCollection, parentID)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if parent.GetString("workspace") != page.GetString("workspace") {
		return true, nil
	}
	return pageInTrashPath(app, parentID)
}

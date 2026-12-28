package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// What a page's settings change does to the parts of the page's state
// (page_state_changes.go): its lock, its archive, its place and its trash.
// One a device kept says how long ago each was changed (madeMsAgo). Such a
// part goes unless it was changed since, which refuses the change; a part
// the page is already as asked stays as it is. A change of these parts
// alone isn't held to the page's cursor: what else changed of the page
// meanwhile — its title, its icon, another part — keeps it from nothing,
// and nothing is read before it is sent.

// keptPageMetadataState is the change without what the page already is, for
// the parts it says were made a while ago; refused as a pageStateChangedError
// where one was changed since. None was on a page that is as its device last
// knew it (holds), whatever the device's clock did since the press.
func keptPageMetadataState(app core.App, actorID string, page *core.Record, input pageMetadataInput, holds bool) (pageMetadataInput, error) {
	made := input.MadeMsAgo
	if made == nil {
		return input, nil
	}
	pressed := func(ago *int64) pageStateChange {
		change := pageMetadataStateChange(input, ago)
		change.Kept = change.Kept && !holds
		return change
	}
	admit := func(part pageStatePart, ago *int64, already bool) (bool, error) {
		return admitPageStateChange(app, page.Id, part, pressed(ago), already)
	}
	if input.IsLocked != nil && made.IsLocked != nil {
		if goes, err := admit(pageStateLock, made.IsLocked, *input.IsLocked == page.GetBool("is_locked")); err != nil {
			return input, err
		} else if !goes {
			input.IsLocked = nil
		}
	}
	if input.IsArchived != nil && made.IsArchived != nil {
		if goes, err := admit(pageStateArchive, made.IsArchived, *input.IsArchived == pageArchived(page)); err != nil {
			return input, err
		} else if !goes {
			input.IsArchived = nil
		}
	}
	if made.InTrash != nil {
		if _, err := admit(pageStateTrash, made.InTrash, input.InTrash == page.GetBool("in_trash")); err != nil {
			return input, err
		}
	}
	switch {
	case made.ParentID == nil:
		return input, nil
	case pageMetadataMoves(page, actorID, input):
		_, err := admit(pageStatePlace, made.ParentID, false)
		return input, err
	}
	// Its order alone, or a move to where it is: an order among the pages it
	// was with goes when it was moved from there since.
	overtaken, err := pageStateOvertaken(app, page.Id, pageStatePlace, pressed(made.ParentID))
	if overtaken {
		input.Position = nil
	}
	return input, err
}

// pageMetadataStateChange is one part's change of a settings change: made as
// long ago as it says (pageMetadataMadeProblem holds it to a time there can
// be), or as it comes.
func pageMetadataStateChange(input pageMetadataInput, madeMsAgo *int64) pageStateChange {
	if madeMsAgo == nil {
		return pageStateChangeNow(input.MutationID)
	}
	change, _ := pageStateChangeAsked(input.MutationID, madeMsAgo, pageMetadataNamedAfter(input))
	return change
}

// pageMetadataMoves reports whether a change puts the page elsewhere than
// it is: under another page, or at the top of another place.
func pageMetadataMoves(page *core.Record, actorID string, input pageMetadataInput) bool {
	if input.ParentID != page.GetString("parent_id") {
		return true
	}
	if input.ParentID != "" || input.TeamspaceID == nil {
		return false
	}
	place := pagePlace{TeamspaceID: *input.TeamspaceID}
	if place.TeamspaceID == "" {
		place.PrivateOwnerID = actorID
	}
	return place != pagePlaceOf(page)
}

// pageMetadataBesideHeldDatabase opens a change refused (err) because a
// database of its page alone is stuck being moved back
// (undo_hold_database_lock.go): its title, icon and look go on beside that
// database, its place, trash and archive don't, nor the name of a page that
// is a database.
func pageMetadataBesideHeldDatabase(app core.App, err error, pageID string, input pageMetadataInput) bool {
	if pageAccessHeld(err) != pageBusyDatabaseMovingBack {
		return false
	}
	page, err := findRecordRemembered(app, pagesCollection, pageID)
	// dropped read: unread, the change stays refused as held
	if err != nil || isFullPageDatabase(page) || input.ParentID != page.GetString("parent_id") || input.TeamspaceID != nil ||
		input.Position != nil || input.InTrash != page.GetBool("in_trash") || input.IsArchived != nil {
		return false
	}
	openBesideHeldDatabase(app)
	return true
}

// pageMetadataStateAlone reports whether a change is of the parts of the
// page's state alone, each said how long ago it was made.
func pageMetadataStateAlone(page *core.Record, input pageMetadataInput) bool {
	made := input.MadeMsAgo
	return made != nil && input.Title == page.GetString("title") && input.TitleSpans == nil && !input.TitleEdited &&
		input.Icon == nil && input.IconType == nil && input.Cover == nil && input.CoverPosition == nil &&
		input.Font == nil && input.SmallText == nil && input.FullWidth == nil && input.BacklinksDisplay == nil &&
		input.PageCommentsDisplay == nil && input.TableOfContentsDisplay == nil && input.InlineCommentsDisplay == nil &&
		(input.IsLocked == nil || made.IsLocked != nil) && (input.IsArchived == nil || made.IsArchived != nil) &&
		(input.InTrash == page.GetBool("in_trash") || made.InTrash != nil) &&
		(input.ParentID == page.GetString("parent_id") && input.TeamspaceID == nil && input.Position == nil || made.ParentID != nil)
}

// pageMetadataAsksNothing reports whether a change of a page's state alone
// leaves the page as it is.
func pageMetadataAsksNothing(page *core.Record, actorID string, input pageMetadataInput) bool {
	return pageMetadataStateAlone(page, input) && input.IsLocked == nil && input.IsArchived == nil && input.Position == nil &&
		input.InTrash == page.GetBool("in_trash") && !pageMetadataMoves(page, actorID, input)
}

// pageMetadataStateBefore is the state of a page before a change of it.
type pageMetadataStateBefore struct {
	locked, archived, trashed bool
}

func pageMetadataStateOf(page *core.Record) pageMetadataStateBefore {
	return pageMetadataStateBefore{locked: page.GetBool("is_locked"), archived: pageArchived(page), trashed: page.GetBool("in_trash")}
}

// notePageMetadataState notes what a change did to the parts of the page's
// state; moved, whether it was asked to put the page elsewhere and did.
func notePageMetadataState(app core.App, page *core.Record, before pageMetadataStateBefore, moved bool, input pageMetadataInput) error {
	after := pageMetadataStateOf(page)
	made := pageStateMadeMsAgo{}
	if input.MadeMsAgo != nil {
		made = *input.MadeMsAgo
	}
	for _, part := range []struct {
		name    pageStatePart
		changed bool
		ago     *int64
	}{
		{pageStateLock, after.locked != before.locked, made.IsLocked},
		{pageStateArchive, after.archived != before.archived, made.IsArchived},
		{pageStateTrash, after.trashed != before.trashed, made.InTrash},
		{pageStatePlace, moved, made.ParentID},
	} {
		if !part.changed {
			continue
		}
		if err := notePageStateChange(app, page.Id, part.name, pageMetadataStateChange(input, part.ago)); err != nil {
			return err
		}
	}
	return nil
}

// pageMetadataMadeProblem is why the ages a change gives its parts don't
// fit, or "".
func pageMetadataMadeProblem(made *pageStateMadeMsAgo) string {
	if made == nil {
		return ""
	}
	for _, ago := range []*int64{made.IsLocked, made.IsArchived, made.ParentID, made.InTrash} {
		if ago != nil && *ago < 0 {
			return "madeMsAgo says how long ago each part was changed, in milliseconds, 0 or more"
		}
	}
	return ""
}

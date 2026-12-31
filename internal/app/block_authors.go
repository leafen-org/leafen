package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// Who made a page or a block and who last changed it, for a list that names
// both apart, as an organization's content search does: a block's as its menu
// and its page's version history name them (pageBlockLastEdits), typing among
// its changes, which moves nothing of the block's own record. A person a move
// kept by name stands for the account that brought it in.

// ItemAuthors are a page's or a block's maker and last editor, by their IDs;
// EditedAt (ms) is when it was last changed, and EditedThrough names the
// connection that was through, an agent's or an integration's.
type ItemAuthors struct {
	MadeBy, EditedBy, EditedThrough string
	EditedAt                        int64
}

// BlocksAuthors are the authors of a page's blocks, whose own records say they
// were made by madeBy.
func BlocksAuthors(app core.App, pageID string, madeBy map[string]string) (map[string]ItemAuthors, error) {
	ids := make([]string, 0, len(madeBy))
	for id := range madeBy {
		ids = append(ids, id)
	}
	edits, err := pageBlockLastEdits(app, pageID, ids)
	if err != nil {
		return nil, err
	}
	kept, err := importedBlockAuthorsOf(app, ids)
	if err != nil {
		return nil, err
	}
	authors := make(map[string]ItemAuthors, len(ids))
	for _, id := range ids {
		edit := kept[id].edit(edits[id])
		one := ItemAuthors{MadeBy: madeBy[id], EditedBy: edit.ActorID, EditedThrough: edit.Connection.Name, EditedAt: edit.At}
		if kept[id].Created != "" {
			one.MadeBy = kept[id].Created
		}
		authors[id] = one
	}
	return authors, nil
}

// PageAuthors are a page's maker and last editor, whose own record says it was
// made by madeBy and last changed by editedBy at updated.
func PageAuthors(app core.App, pageID, madeBy, editedBy, updated string) (ItemAuthors, error) {
	made, edited, err := readNotionImportedAuthors(app, pageID, updated)
	if made == "" {
		made = madeBy
	}
	if edited == "" {
		edited = editedBy
	}
	return ItemAuthors{MadeBy: made, EditedBy: edited}, err
}

// PeopleNames are people's names by their IDs, a kept person's as well.
func PeopleNames(app core.App, ids []string) (map[string]string, error) {
	profiles, err := pageHistoryActorProfiles(app, ids)
	names := make(map[string]string, len(profiles))
	for _, profile := range profiles {
		names[profile.UserID] = profile.DisplayName
	}
	return names, err
}

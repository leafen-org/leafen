package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A scan's window lists each imported person once, however many blocks and
// values in it name them: one line with what they count together
// (2026-12-02: two blocks naming one person listed them twice). A person a
// later window names again is listed there again with that window's counts;
// whoever reads the windows adds them up by ID, as the setting does.
//
// The line's name and email are the person's own where the workspace keeps
// them — what the Notion migration or the workspace move that brought them
// kept (keptImportedPeople), as everywhere their name shows — so every
// window names them alike, whatever each mention carries. Else they are
// the first a value, a mention or a mention's text gives.

// appendImportedPeopleSources adds sources from offset on to the window:
// one it lists already adds its count there, a new one takes a line while
// there is room. It answers how many sources it took.
func appendImportedPeopleSources(result *notionImportedPeopleScanResult, sources []importedPeopleSource, offset int, property bool) int {
	taken := 0
	for _, source := range sources[min(offset, len(sources)):] {
		index := -1
		for listed := range result.People {
			if result.People[listed].SourceID == source.SourceID {
				index = listed
				break
			}
		}
		if index < 0 {
			if len(result.People) == notionImportedPeopleItems {
				break
			}
			result.People = append(result.People, notionImportedPerson{SourceID: source.SourceID, PlacePageID: source.PageID})
			index = len(result.People) - 1
		}
		person := &result.People[index]
		if person.DisplayName == nil {
			person.DisplayName = source.DisplayName
		}
		if person.Email == nil {
			person.Email = source.Email
		}
		if property {
			person.PropertyValueCount += source.Count
		} else {
			person.MentionCount += source.Count
		}
		taken++
	}
	return taken
}

// nameImportedPeople gives the window's people the names and emails the
// workspace keeps for them.
func nameImportedPeople(app core.App, workspaceID string, people []notionImportedPerson) error {
	ids := make([]string, len(people))
	for index, person := range people {
		ids[index] = person.SourceID
	}
	kept, err := keptImportedPeople(app, workspaceID, ids)
	if err != nil {
		return err
	}
	byID := make(map[string]keptImportedPerson, len(kept))
	for _, person := range kept {
		byID[person.ID] = person
	}
	for index := range people {
		person, found := byID[people[index].SourceID]
		if !found {
			continue
		}
		if name := importedPeopleOptionalString(person.Name); name != nil {
			people[index].DisplayName = name
		}
		if email := importedPeopleOptionalString(person.Email); email != nil {
			people[index].Email = email
		}
	}
	return nil
}

// placeNamelessImportedPeople says, for each of the window's people no name or
// email is kept for, one page or row that names them, by its title: a code
// alone ("Notion 0AIU7YZ user") doesn't tell the person mapping them who they
// are. One the asker can't open, or in the trash, isn't said.
func placeNamelessImportedPeople(app core.App, principalID string, people []notionImportedPerson) error {
	for index := range people {
		person := &people[index]
		place := person.PlacePageID
		person.PlacePageID = ""
		if place == "" || person.DisplayName != nil || person.Email != nil {
			continue
		}
		if _, err := authorizePage(app, principalID, place, permissionWorkspaceRead); isPermissionDenied(err) || errors.Is(err, sql.ErrNoRows) {
			continue
		} else if err != nil {
			return err
		}
		page := struct {
			Title string `db:"title"`
		}{}
		err := app.DB().NewQuery(`SELECT [[page]].[[title]] FROM {{leafen_pages}} [[page]] WHERE [[page]].[[id]]={:id} AND NOT ` + pageInTrashSQL("[[page]]")).
			Bind(dbx.Params{"id": place}).One(&page)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		person.PlacePageID, person.PlaceTitle = place, page.Title
	}
	return nil
}

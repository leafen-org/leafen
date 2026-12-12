package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// People stays where Leafen keeps it: its page at the top of its workspace,
// holding its database, and its data source that database's own, out of the
// trash — the list of the workspace's people that every People view, a
// person's profile and the people sync read (people_database.go). People
// offers no way to move or remove either: its "⋯" holds no move and no
// trash (PeopleDatabaseMenu.tsx), its data source settings are "속성 편집"
// alone, with no "데이터 소스 관리" (databaseSourceRules.tsx), and no move's
// list offers People as where to go. So a person's write that
// would move People's page or data source away, send either to the trash or
// delete it, or move another data source into People — by whatever way it
// comes: the app's data source management or a change of People's block,
// the Public API, MCP or a key — is refused with one answer, as People's new
// rows are (people_database_rules.go). Its owner still renames it, adds
// properties and views to it and links it into other databases' views.
// Leafen's own upkeep of People is no person's write, and People's data
// source a person moved away or sent to the trash before still goes back.

// peopleKeptRefusal is what a person's move, trash or deletion of People's
// page or data source, or a move into People, is answered.
const peopleKeptRefusal = "People stays where Leafen keeps it: its page and its data source can't be moved, " +
	"put in the trash or deleted, and no other data source can be moved into it."

// peopleDatabasesNamed are the People databases whose data source is one of
// sources or whose page is one of pages.
func peopleDatabasesNamed(app core.App, sources, pages []string) ([]peopleDatabase, error) {
	encodedSources, err := json.Marshal(append([]string{}, sources...))
	if err != nil {
		return nil, err
	}
	encodedPages, err := json.Marshal(append([]string{}, pages...))
	if err != nil {
		return nil, err
	}
	found := []peopleDatabase{}
	err = app.DB().NewQuery(`SELECT [[workspace_id]], [[page_id]], [[data_source_id]], [[name_property_id]], [[email_property_id]],
			[[about_property_id]], [[membership_property_id]], [[person_property_id]]
		FROM {{leafen_workspace_people_databases}}
		WHERE [[data_source_id]] IN (SELECT [[value]] FROM json_each({:sources}))
			OR [[page_id]] IN (SELECT [[value]] FROM json_each({:pages}))`).
		Bind(dbx.Params{"sources": string(encodedSources), "pages": string(encodedPages)}).All(&found)
	return found, err
}

// refusePeopleSourceGone refuses sending a data source to the trash, or
// deleting it, when it is People's.
func refusePeopleSourceGone(app core.App, sourceID string) error {
	people, err := peopleDatabasesNamed(app, []string{sourceID}, nil)
	if err != nil || len(people) == 0 {
		return err
	}
	return graphInputError(errorCodeGraphInvalid, peopleKeptRefusal)
}

// refusePeopleSourceMove refuses moving a data source to a database on
// targetPageID where People's rule keeps it from going: People's own away
// from People's page, or any other onto it. People's own taken back home
// goes.
func refusePeopleSourceMove(app core.App, sourceID, targetPageID string) error {
	people, err := peopleDatabasesNamed(app, []string{sourceID}, []string{targetPageID})
	if err != nil {
		return err
	}
	for _, database := range people {
		if database.DataSourceID != sourceID || database.PageID != targetPageID {
			return graphInputError(errorCodeGraphInvalid, peopleKeptRefusal)
		}
	}
	return nil
}

// refusePeoplePageLeaving refuses a person's change that sends People's page
// to the trash or gives it another place (leaving); a system job's, its
// title, its look and its coming back out of the trash go.
func refusePeoplePageLeaving(app core.App, subject pageAccessSubject, pageID string, leaving bool) error {
	if _, person := subject.(personAccessSubject); !person || !leaving {
		return nil
	}
	people, err := peopleDatabasesNamed(app, nil, []string{pageID})
	if err != nil || len(people) == 0 {
		return err
	}
	return graphInputError(errorCodeGraphInvalid, peopleKeptRefusal)
}

// refusePeopleBlockChanges refuses a person's write of People's database
// block that takes People's data source from its own members, sends it to
// the trash there or makes another data source its own; the block's other
// changes — the view it opens, the databases it links — go.
func refusePeopleBlockChanges(app core.App, operations []graphOperation) error {
	blocks := []string{}
	for _, operation := range operations {
		if operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil {
			blocks = append(blocks, operation.Block.ID)
		}
	}
	if len(blocks) == 0 {
		return nil
	}
	encoded, err := json.Marshal(blocks)
	if err != nil {
		return err
	}
	stored := []struct {
		ID       string `db:"id"`
		Content  string `db:"content"`
		SourceID string `db:"data_source_id"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[block]].[[id]], [[block]].[[content]], [[people]].[[data_source_id]]
		FROM {{leafen_blocks}} [[block]]
		JOIN {{leafen_workspace_people_databases}} [[people]] ON [[people]].[[page_id]] = [[block]].[[page_id]]
		WHERE [[block]].[[id]] IN (SELECT [[value]] FROM json_each({:blocks}))`).
		Bind(dbx.Params{"blocks": string(encoded)}).All(&stored); err != nil || len(stored) == 0 {
		return err
	}
	for _, block := range stored {
		before, err := parseDatabaseContainerBlockContent(json.RawMessage(block.Content))
		if err != nil || !slices.Contains(before.ownDataSourceIDs(), block.SourceID) {
			// Not People's database, or one already without it, which this write doesn't take further.
			continue
		}
		for _, operation := range operations {
			if operation.Kind != graphOperationKindUpsertBlock || operation.Block == nil || operation.Block.ID != block.ID {
				continue
			}
			after := databaseContainerBlockContent{}
			if operation.Block.Type == graphBlockTypeInlineDatabase {
				after, _ = parseDatabaseContainerBlockContent(operation.Block.Content)
			}
			own := after.ownDataSourceIDs()
			if !slices.Contains(own, block.SourceID) || after.trashedInPlace(block.SourceID) && !before.trashedInPlace(block.SourceID) ||
				slices.ContainsFunc(own, func(id string) bool { return !slices.Contains(before.ownDataSourceIDs(), id) }) {
				return graphInputError(errorCodeGraphInvalid, peopleKeptRefusal)
			}
		}
	}
	return nil
}

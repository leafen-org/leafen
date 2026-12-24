package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database deleted from its page — its block gone, the trash keeping it
// with its block's content (deleted_databases.go) — has no container left.
// Its preview, its address and its verification read it from the trash, in
// the trash and sent there alone, as one whose block went to the trash of
// blocks reads, so that it opens alone under the trash's banner wherever it
// is opened: from the trash's list, a mention of it, a linked view's
// "데이터베이스 보기" when it is that view's source, and its address read
// again (loadDatabaseAddress), as a source database whose block is in the
// trash opens. Before,
// none was found: each of those opened its page without it, and once it
// opened, its header said its verification couldn't be read. Its mentions
// stand by the page it left, by the same record (mcpDatabaseHolderPageIDRead),
// so a reader who may open that page reads them by its name and in the trash,
// as its preview says; they read "찾을 수 없음" before, and a search or an
// agent read them so, where one whose block is in the trash reads closed.

// deletedDatabaseAddressRecord is a deleted database its block's ID names
// and its page, for its address to open it alone there; empty for none.
func deletedDatabaseAddressRecord(app core.App, blockID string) (databaseAddressFound, error) {
	found := databaseAddressFound{}
	err := app.DB().NewQuery(`
		SELECT [[block_id]] AS [[id]], [[page_id]] FROM {{leafen_deleted_databases}}
		WHERE [[block_id]] = {:blockId} AND NOT ` + deletionHeldSQL("[[block_id]]") + ` LIMIT 1
	`).Bind(dbx.Params{"blockId": blockID}).One(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return databaseAddressFound{}, nil
	}
	return found, err
}

// databaseMentionPlace is where a database a preview reads stands.
type databaseMentionPlace struct {
	PageID      string `db:"page_id"`
	PageInTrash bool   `db:"page_in_trash"`
	Gone        bool   `db:"gone"`
}

// deletedDatabaseMentionPlace is where a deleted database stands: in the
// trash, on its page.
func deletedDatabaseMentionPlace(app core.App, blockID string) (databaseMentionPlace, error) {
	place := databaseMentionPlace{}
	err := app.DB().NewQuery(`
		SELECT [[deleted]].[[page_id]], NOT ` + pageOutOfTrashPathSQL("[[page]].[[id]]") + ` AS [[page_in_trash]],
			1 AS [[gone]]
		FROM {{leafen_deleted_databases}} [[deleted]]
		JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[deleted]].[[page_id]]
		WHERE [[deleted]].[[block_id]] = {:blockId} AND NOT ` + deletionHeldSQL("[[deleted]].[[block_id]]") + `
			AND +[[page]].[[workspace]] = [[deleted]].[[workspace_id]]
			AND +[[page]].[[notion_import_staging]] = 0
		LIMIT 1
	`).Bind(dbx.Params{"blockId": blockID}).One(&place)
	return place, err
}

// deletedDatabaseMentionNames are a deleted database's name and its sources'
// as its reader reads them, as the trash names it (deleted_database_name.go).
func deletedDatabaseMentionNames(
	app core.App, readerID, blockID string,
) (string, []databaseSourceTitle, error) {
	closer := readerCloser(app, readerID)
	names, err := deletedDatabaseNamesFor(app, closer, []string{blockID})
	if err != nil {
		return "", nil, err
	}
	name := names[blockID]
	sources := []databaseSourceTitle{}
	for _, source := range name.Sources {
		sources = append(sources, databaseSourceTitle{Title: databaseNameAsRead(closer, source.Title, source.Spans), Linked: source.Linked})
	}
	return databaseNameAsRead(closer, name.Title, name.Spans), sources, nil
}

// deletedDatabaseVerificationSource is the source a deleted database on this
// page is verified by, its first own one, as a database's is
// (requestVerificationTarget).
func deletedDatabaseVerificationSource(app core.App, pageID, blockID string) (string, string, error) {
	source := struct {
		ID     string `db:"id"`
		PageID string `db:"page_id"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[source]].[[id]], [[source]].[[page_id]]
		FROM {{leafen_deleted_databases}} [[deleted]]
		JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]] = json_extract([[deleted]].[[data_source_ids]], '$[0]')
		WHERE [[deleted]].[[block_id]] = {:blockId} AND [[deleted]].[[page_id]] = {:pageId}
		LIMIT 1
	`).Bind(dbx.Params{"pageId": pageID, "blockId": blockID}).One(&source)
	return source.ID, source.PageID, err
}

package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
)

// Whether a database's sub-items are on its source says by a table alone: the
// one they were turned on in says which of them its filter goes by, and says
// nothing of them once they are off. Turned on in a list, nothing says it: the
// list's settings and those of a table beside it read as they did before, and
// as they do with sub-items turned off and their relation kept (seen
// 2026-12-30). A database shown as lists alone came with its rows side by side,
// and the report didn't say so.
//
// A reading of the person's own source says it outright
// (notion_migration_formats_subitems.go). Without one, a data source with no
// table that could have said it takes its sub-items as on where the relation is
// surely theirs: the only one of its kind, with the names or the ID turning
// sub-items on gives it and the side held to one page it makes, and rows that
// nest by it — not by its name alone. Where it isn't as sure, or a table stands
// there that says nothing, the rows stay side by side, their relation whole, and
// the first view says that nothing told whether they are on.

func (linker *notionImportLinker) settleUnsaidSubitems(
	converter *notionImportViewConverter, said *notionImportSubitemsSaid, dataSourceKey, dataSourceID string, names map[string]string,
) error {
	if converter.subitems == nil || said.nested {
		return nil
	}
	if _, bundle, err := linker.bundleSubitemsOf(); err != nil || bundle {
		return err
	}
	if converter.subitemsRead {
		converter.subitemsShown, said.nested, said.sure = true, true, true
		return nil
	}
	if said.any {
		return nil
	}
	// Turned on or off here, or by a run before, they are as they were left.
	if _, settled, err := notionImportSubitemsOn(linker.app, dataSourceID); err != nil || settled {
		return err
	}
	pairs := notionImportSelfPairs(dataSourceID, converter.stored, names)
	theirs, others, named := 0, 0, false
	for _, pair := range pairs {
		switch use, _ := notionImportSelfPairUse(pair, said.arrows); use {
		case notionImportSelfPairSubitems:
			theirs++
			if pair[0].ID == converter.subitems.Parent || pair[1].ID == converter.subitems.Parent {
				pair[0].Limited, pair[1].Limited = false, false
				use, _ = notionImportSelfPairUse(pair, said.arrows)
				named = use == notionImportSelfPairSubitems
			}
		case notionImportSelfPairUntold:
			others++
		}
	}
	most, err := linker.mostRelated(pairs)
	if err != nil || most[converter.subitems.Parent]+most[converter.subitems.Children] == 0 {
		return err
	}
	first, tables, err := linker.viewsOfRows(dataSourceKey)
	if err != nil {
		return err
	}
	if named && tables == 0 && theirs == 1 && others == 0 && slices.Contains(converter.subitemsMade, *converter.subitems) {
		converter.subitemsShown, converter.subitemsByPair, said.nested, said.sure = true, true, true, true
		return nil
	}
	// A relation of another name held to one page, beside a table, is likelier
	// the rows' own: a person's manager, a category's parent.
	if named || tables == 0 {
		converter.subitemsNotSaid = first
	}
	return nil
}

// viewsOfRows are the first view of a data source's rows, by its source's ID,
// and how many of them are tables.
func (linker *notionImportLinker) viewsOfRows(dataSourceKey string) (string, int, error) {
	views := []struct {
		ID   string `db:"id"`
		Type string `db:"type"`
	}{}
	if err := linker.app.DB().NewQuery(`
		SELECT COALESCE(json_extract([[text]], '$.id'), '') AS [[id]], COALESCE(json_extract([[text]], '$.type'), '') AS [[type]]
		FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[kind]]='view' AND json_valid([[text]])
			AND COALESCE(NULLIF(json_extract([[text]], '$.dataSourceKey'), ''), [[parent_source_id]])={:key}
		ORDER BY [[sequence]]
	`).Bind(dbx.Params{"jobId": linker.job.ID, "key": dataSourceKey}).All(&views); err != nil {
		return "", 0, err
	}
	first, tables := "", 0
	for _, view := range views {
		switch view.Type {
		case graphViewTypeDashboard, graphViewTypeForm, graphViewTypeChart:
			continue
		case graphViewTypeTable:
			tables++
		}
		if first == "" {
			first = view.ID
		}
	}
	return first, tables, nil
}

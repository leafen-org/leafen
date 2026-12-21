package app

import (
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The page reference table (leafen_block_page_references) is kept by SQL
// where the links stand in columns rather than in a page's document: the
// view leafen_block_page_reference_source reads a block's words and caption,
// and triggers read a database's text cells and titles and an ordinary
// page's title. Each finds the page a link names by one expression,
// pageLinkTargetSQL, which reads an address in either form, /p/<ID> and
// /pages/<ID>, and its ID in each form an address writes one, as a page's
// document is read (linkedPageID). They read /p/ and a page's own ID alone
// until 985, so a link pasted at the address a page's link is copied at now,
// or at the one the public API and the agent tools give, was no backlink of
// the page.

const (
	nativePageLinkTargetsVersion = 985
	nativePageLinkTargetsName    = "native_page_link_targets"
	pageReferenceSourceView      = "leafen_block_page_reference_source"
)

// pageLinkTargetTriggers are the triggers that read links, remade with the
// view; the relation property's was remade since, reading no link
// (relation_backlinks_two_way_schema.go).
var pageLinkTargetTriggers = []string{
	"leafen_page_backlinks_cell_insert", "leafen_page_backlinks_cell_update", relationPropertyBacklinksTrigger,
	"leafen_page_backlinks_title_insert", "leafen_page_backlinks_title_update",
}

// pageLinkTargetSQL is the ID of the page a link, a SQL expression, names.
func pageLinkTargetSQL(link string) string {
	return pageLinkPartTargetSQL(pageLinkPartSQL(link))
}

// pageLinkPartTargetSQL is the ID the last part of a page's address, a SQL
// expression, names, as a page's document reads it (pageLinkPartKnown). One
// that ends in a UUID's 32 hexadecimal digits, alone or after a title and a
// dash, as the public API and the agent tools write a page's address, names
// the page or database here that has it whole, else the one its digits name;
// with neither here, one of this server's own IDs' shape ("starter-<32 hex>",
// leafenMadeID) stays whole. A page from before pages had UUIDs is not found
// by the UUID the API gives it: SQL has no hash to read its codec with
// (resolveNotionCompatiblePageID).
func pageLinkPartTargetSQL(part string) string {
	here := func(id string) string {
		return `(EXISTS (SELECT 1 FROM {{leafen_pages}} [[here]] WHERE [[here]].[[id]] = [[named]].[[` + id + `]])
					OR EXISTS (SELECT 1 FROM {{leafen_database_containers}} [[here]] WHERE [[here]].[[id]] = [[named]].[[` + id + `]]))`
	}
	return `(SELECT CASE
				WHEN [[named]].[[uuid]] = '' OR ` + here("part") + ` THEN [[named]].[[part]]
				WHEN [[named]].[[part]] GLOB '[a-z]*-*' AND [[named]].[[part]] NOT GLOB '*[^a-z0-9-]*' AND instr([[named]].[[part]], '--') = 0
					AND NOT ` + here("uuid") + ` THEN [[named]].[[part]]
				ELSE [[named]].[[uuid]] END
			FROM (SELECT [[part]], CASE
					WHEN length([[part]]) BETWEEN 32 AND 133 AND substr([[part]], -32) NOT GLOB '*[^0-9a-f]*'
						AND (length([[part]]) = 32 OR length([[part]]) > 33 AND substr([[part]], -33, 1) = '-' AND [[part]] NOT GLOB '*[^A-Za-z0-9_-]*')
					THEN substr([[part]], -32, 8) || '-' || substr([[part]], -24, 4) || '-' || substr([[part]], -20, 4) || '-' ||
						substr([[part]], -16, 4) || '-' || substr([[part]], -12)
					ELSE '' END AS [[uuid]]
				FROM (SELECT ` + part + ` AS [[part]])) [[named]])`
}

// pageLinkPartSQL is the last part of a page's address in a link, a SQL
// expression: what follows leafen://page/, or the first /p/ or /pages/ in
// it, up to the next part, query or anchor; an empty string for a link naming no page. One
// of the pages' words right after /pages/ (pagesWord) is taken as any part:
// no page answers to it, and the words' list stays the code's, not the
// schema's.
func pageLinkPartSQL(link string) string {
	return `(SELECT trim(substr([[rest]], 1, min(instr([[rest]] || '/', '/'), instr([[rest]] || '?', '?'), instr([[rest]] || '#', '#')) - 1))
				FROM (SELECT CASE
					WHEN lower([[link]]) LIKE 'leafen://page/%' THEN substr([[link]], 15)
					WHEN [[root]] > 0 AND ([[under]] = 0 OR [[root]] < [[under]]) THEN substr([[link]], [[root]] + 3)
					WHEN [[under]] > 0 THEN substr([[link]], [[under]] + 7)
					ELSE '' END AS [[rest]]
				FROM (SELECT [[link]], instr(lower([[link]]), '/p/') AS [[root]], instr([[link]], '/pages/') AS [[under]]
				FROM (SELECT trim(` + link + `) AS [[link]]))))`
}

// spanTargetsSQL selects, as target_page_id, the pages a list of spans
// mentions or links to, with the given columns before it.
func spanTargetsSQL(columns, from, spans, where string) string {
	each := `json_each(` + jsonArraySQL(spans) + `) [[span]]`
	return `
			SELECT ` + columns + `, trim(json_extract(` + spanObjectSQL + `, '$.pageId')) AS [[target_page_id]]
			FROM ` + from + each + `
			WHERE ` + where + ` AND json_extract(` + spanObjectSQL + `, '$.mention') = 'page'
				AND json_type(` + spanObjectSQL + `, '$.pageId') = 'text'
			UNION ALL
			SELECT ` + columns + `, ` + pageLinkTargetSQL(`json_extract(`+spanObjectSQL+`, '$.link')`) + `
			FROM ` + from + each + `
			WHERE ` + where + ` AND json_type(` + spanObjectSQL + `, '$.link') = 'text'
				AND IFNULL(json_extract(` + spanObjectSQL + `, '$.mention'), '') = ''`
}

// relationPairSQL is the property a relation property names as its pair:
// empty for none.
func relationPairSQL(property string) string {
	return `(CASE WHEN json_valid(` + property + `.[[config]])
			THEN IFNULL(json_extract(` + property + `.[[config]], '$.relatedPropertyId'), '') ELSE '' END)`
}

// relationTwoWaySQL is true for a relation property shown on both its
// sides — one naming another property as its pair, or one to its own
// database that pairs with itself (databaseRelationSymmetricKey), whose rows
// each hold the other —, which makes no backlink.
func relationTwoWaySQL(property string) string {
	config := property + `.[[config]]`
	return `(CASE WHEN json_valid(` + config + `) THEN ` + relationPairSQL(property) + ` NOT IN ('', ` + property + `.[[id]])
			OR IFNULL(json_extract(` + config + `, '$.` + databaseRelationSymmetricKey + `'), 0) = 1
				AND IFNULL(json_extract(` + config + `, '$.relationDatabaseId'), '') = ` + property + `.[[data_source_id]]
			ELSE 0 END)`
}

// pageFieldCellReferencesSQL selects the reference rows of cells: those of
// NEW in a trigger (from ""), or of the cells a FROM and WHERE name.
func pageFieldCellReferencesSQL(cell, from, where string) string {
	return pageFieldReferencesSQL(spanTargetsSQL(pageFieldCellColumnsSQL(cell), from, cell+`.[[spans]]`, where+` AND `+cell+`.[[type]] IN ('title', 'rich_text')`) + `
			UNION ALL` + relationCellTargetsSQL(cell, from, where))
}

// pageFieldCellColumnsSQL are a cell's reference row's columns but its target.
func pageFieldCellColumnsSQL(cell string) string {
	return cell + `.[[workspace_id]] AS [[workspace_id]], ` + cell + `.[[row_id]] AS [[source_page_id]], ` +
		pageFieldCellKeySQL(cell) + ` AS [[block_id]], '0' AS [[source_position]]`
}

// relationCellTargetsSQL selects, as target_page_id, the pages the relation
// cells a FROM and WHERE name hold while their property relates one way.
func relationCellTargetsSQL(cell, from, where string) string {
	return `
			SELECT ` + pageFieldCellColumnsSQL(cell) + `, trim(CAST([[item]].[[value]] AS TEXT)) AS [[target_page_id]]
			FROM ` + from + `json_each(` + jsonArraySQL(cell+`.[[value]]`) + `) [[item]]
			WHERE ` + where + ` AND ` + cell + `.[[type]] = 'relation' AND [[item]].[[type]] = 'text'
				AND NOT EXISTS (SELECT 1 FROM {{leafen_database_properties}} [[pair_property]]
			WHERE [[pair_property]].[[id]] = ` + cell + `.[[property_id]]
				AND ` + relationTwoWaySQL("[[pair_property]]") + `)`
}

// pageFieldReferencesSQL adds the targets a select gives to the reference
// table, each of a field's once.
func pageFieldReferencesSQL(targets string) string {
	return `
			INSERT INTO {{leafen_block_page_references}} ([[workspace_id]], [[source_page_id]], [[block_id]], [[source_position]], [[target_page_id]])
		SELECT [[workspace_id]], [[source_page_id]], [[block_id]], [[source_position]], [[target_page_id]]
		FROM (` + targets + `
		)
		WHERE [[target_page_id]] != ''
		GROUP BY [[block_id]], [[target_page_id]];`
}

// pageLinkTargetStatements remake the view and the triggers that read links.
func pageLinkTargetStatements() []string {
	statements := []string{`DROP VIEW IF EXISTS [[` + pageReferenceSourceView + `]]`}
	for _, trigger := range pageLinkTargetTriggers {
		statements = append(statements, `DROP TRIGGER IF EXISTS [[`+trigger+`]]`)
	}
	drop := func(key string) string {
		return `
			DELETE FROM {{leafen_block_page_references}} WHERE [[block_id]] = ` + key + `;`
	}
	cell := pageFieldCellReferencesSQL("NEW", "", "1")
	title := pageFieldReferencesSQL(spanTargetsSQL(`NEW.[[workspace]] AS [[workspace_id]], NEW.[[id]] AS [[source_page_id]], `+
		pageFieldTitleKeySQL("NEW")+` AS [[block_id]], '0' AS [[source_position]]`, "", `NEW.[[title_spans]]`, pageTitleSpellsSQL("NEW")))
	propertyCells := `[[cell]].[[owner]] = NEW.[[owner]] AND [[cell]].[[page_id]] = NEW.[[page_id]] AND [[cell]].[[property_id]] = NEW.[[id]]`
	return append(statements, `CREATE VIEW [[`+pageReferenceSourceView+`]] AS
		WITH [[spans]] AS (
			SELECT [[block]].[[workspace_id]], [[block]].[[page_id]] AS [[source_page_id]],
				[[block]].[[id]] AS [[block_id]], [[block]].[[position]] AS [[source_position]], [[each]].[[value]] AS [[span]]
			FROM {{leafen_blocks}} [[block]],
				json_each(CASE WHEN json_valid([[block]].[[content]]) THEN [[block]].[[content]] ELSE '{}' END, '$.rich') [[each]]
			UNION ALL
			SELECT [[block]].[[workspace_id]], [[block]].[[page_id]], [[block]].[[id]], [[block]].[[position]], [[each]].[[value]]
			FROM {{leafen_blocks}} [[block]],
				json_each(CASE WHEN json_valid([[block]].[[content]]) THEN [[block]].[[content]] ELSE '{}' END, '$.caption') [[each]]
		), [[targets]] AS (
			SELECT [[workspace_id]], [[source_page_id]], [[block_id]], [[source_position]],
				trim(json_extract([[span]], '$.pageId')) AS [[target_page_id]]
			FROM [[spans]]
			WHERE json_extract([[span]], '$.mention') = 'page' AND json_type([[span]], '$.pageId') = 'text'
			UNION ALL
			SELECT [[workspace_id]], [[source_page_id]], [[block_id]], [[source_position]], `+pageLinkTargetSQL(`json_extract([[span]], '$.link')`)+`
			FROM [[spans]] WHERE json_type([[span]], '$.link') = 'text'
			UNION ALL
			SELECT [[workspace_id]], [[page_id]], [[id]], [[position]], trim(json_extract([[content]], '$.childPageId'))
			FROM {{leafen_blocks}}
			WHERE [[type]] = 'link_to_page' AND json_valid([[content]]) AND json_type([[content]], '$.childPageId') = 'text'
			UNION ALL
			SELECT [[block]].[[workspace_id]], [[block]].[[page_id]], [[block]].[[id]], [[block]].[[position]],
				trim(json_extract([[block]].[[content]], '$.childPageId'))
			FROM {{leafen_blocks}} [[block]]
			JOIN {{leafen_pages}} [[target]] ON [[target]].[[id]] = trim(json_extract([[block]].[[content]], '$.childPageId'))
			WHERE [[block]].[[type]] = 'child_page' AND json_valid([[block]].[[content]])
				AND json_type([[block]].[[content]], '$.childPageId') = 'text' AND [[target]].[[parent_id]] != [[block]].[[page_id]]
		)
		SELECT DISTINCT [[workspace_id]], [[source_page_id]], [[block_id]], [[source_position]], [[target_page_id]]
		FROM [[targets]] WHERE [[target_page_id]] != ''`,
		`CREATE TRIGGER [[leafen_page_backlinks_cell_insert]]
		AFTER INSERT ON {{leafen_database_row_values}}
		WHEN NEW.[[type]] IN ('title', 'rich_text', 'relation') BEGIN`+drop(pageFieldCellKeySQL("NEW"))+cell+`
		END`,
		`CREATE TRIGGER [[leafen_page_backlinks_cell_update]]
		AFTER UPDATE OF [[type]], [[value]], [[spans]], [[workspace_id]], [[row_id]], [[property_id]]
		ON {{leafen_database_row_values}}
		WHEN OLD.[[type]] IN ('title', 'rich_text', 'relation') OR NEW.[[type]] IN ('title', 'rich_text', 'relation') BEGIN`+
			drop(pageFieldCellKeySQL("OLD"))+drop(pageFieldCellKeySQL("NEW"))+cell+`
		END`,
		`CREATE TRIGGER [[leafen_page_backlinks_relation_property]]
		AFTER UPDATE OF [[type]], [[config]] ON {{leafen_database_properties}}
		WHEN (OLD.[[type]] = 'relation' OR NEW.[[type]] = 'relation')
			AND (OLD.[[type]] IS NOT NEW.[[type]] OR `+relationPairSQL("OLD")+` IS NOT `+relationPairSQL("NEW")+`
				OR `+relationTwoWaySQL("OLD")+` IS NOT `+relationTwoWaySQL("NEW")+`) BEGIN
			DELETE FROM {{leafen_block_page_references}} WHERE [[block_id]] IN (
				SELECT `+pageFieldCellKeySQL("[[cell]]")+` FROM {{leafen_database_row_values}} [[cell]] WHERE `+propertyCells+`);`+
			pageFieldCellReferencesSQL("[[cell]]", "{{leafen_database_row_values}} [[cell]], ", propertyCells)+`
		END`,
		`CREATE TRIGGER [[leafen_page_backlinks_title_insert]]
		AFTER INSERT ON {{leafen_pages}}
		WHEN NEW.[[title_spans]] != '' BEGIN`+drop(pageFieldTitleKeySQL("NEW"))+title+`
		END`,
		`CREATE TRIGGER [[leafen_page_backlinks_title_update]]
		AFTER UPDATE OF [[title]], [[title_spans]], [[workspace]], [[kind]], [[data_source_id]] ON {{leafen_pages}}
		WHEN OLD.[[title_spans]] != '' OR NEW.[[title_spans]] != '' BEGIN`+drop(pageFieldTitleKeySQL("NEW"))+title+`
		END`)
}

// ensureNativePageLinkTargetsSchema remakes the view and the triggers that
// read links. A link read before as the digits its address ends in takes the
// page they name, in the reference table itself. Those written under /pages/
// left nothing there: finding them would read every cell and title on the
// server, and one is read again when its cell, title or block is next
// written.
func ensureNativePageLinkTargetsSchema(app core.App) error {
	for _, statement := range append(pageLinkTargetStatements(), `
		UPDATE OR REPLACE {{leafen_block_page_references}}
		SET [[target_page_id]] = `+pageLinkPartTargetSQL("{{leafen_block_page_references}}.[[target_page_id]]")+`
		WHERE length([[target_page_id]]) BETWEEN 32 AND 133 AND substr([[target_page_id]], -32) NOT GLOB '*[^0-9a-f]*'
	`) {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativePageLinkTargetsSchema(app)
}

// validateNativePageLinkTargetsSchema says each of them reads a page's
// address in both forms, and its ID by its digits: of the relation
// property's trigger, until its own migration remade it to read no link
// (relation_backlinks_two_way_schema.go).
func validateNativePageLinkTargetsSchema(app core.App) error {
	remade, err := productMigrationRecorded(app, nativeRelationBacklinksTwoWayVersion, nativeRelationBacklinksTwoWayName)
	if err != nil {
		return err
	}
	held := []struct {
		Name string `db:"name"`
		SQL  string `db:"sql"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[name]], [[sql]] FROM [[sqlite_master]] WHERE [[type]] IN ('view', 'trigger')`).All(&held); err != nil {
		return err
	}
	reads := map[string]bool{}
	for _, object := range held {
		reads[object.Name] = strings.Contains(object.SQL, "'/p/'") && strings.Contains(object.SQL, "'/pages/'") &&
			strings.Contains(object.SQL, "'*[^0-9a-f]*'")
	}
	for _, name := range append([]string{pageReferenceSourceView}, pageLinkTargetTriggers...) {
		if !reads[name] && !(remade && name == relationPropertyBacklinksTrigger) {
			return fmt.Errorf("%w: %s doesn't read a page's address under /pages/ and by its digits", errors.New(errorCodeSchemaMigrationHistoryInvalid), name)
		}
	}
	return nil
}

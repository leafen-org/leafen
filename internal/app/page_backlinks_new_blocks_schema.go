package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A block written new gives the reference table the pages it links to,
// mentions or stands for (leafen_page_backlinks_block_insert). Most name
// none: a block's own words are its page's document's, and only one that
// carries words or a caption in its content, a page's block or link, or one
// whose words' links are noted already (leafen_block_text_page_references)
// has any to give. Until this migration every block written read for them
// all the same, which took more than the rest of its write: of a long text
// put in a page at once, more than half of what held everyone's saving.
//
// The trigger asks first, in the terms its own reading goes by
// (leafen_block_page_reference_source), and reads as it did where any may be.

const (
	nativePageBacklinksNewBlocksVersion = 1029
	nativePageBacklinksNewBlocksName    = "native_page_backlinks_new_blocks"

	newBlockBacklinksTrigger = "leafen_page_backlinks_block_insert"
)

// newBlockBacklinksStatements remake the trigger that reads a new block's
// backlinks.
func newBlockBacklinksStatements() []string {
	content := `CASE WHEN json_valid(NEW.[[content]]) THEN NEW.[[content]] ELSE '{}' END`
	return []string{
		`DROP TRIGGER IF EXISTS [[` + newBlockBacklinksTrigger + `]]`,
		`CREATE TRIGGER [[` + newBlockBacklinksTrigger + `]]
		AFTER INSERT ON {{leafen_blocks}}
		WHEN NEW.[[type]] IN ('link_to_page', 'child_page')
			OR json_type(` + content + `, '$.rich') IS NOT NULL
			OR json_type(` + content + `, '$.caption') IS NOT NULL
			OR EXISTS (SELECT 1 FROM {{leafen_block_text_page_references}} WHERE [[block_id]] = NEW.[[id]])
			OR EXISTS (SELECT 1 FROM {{leafen_block_page_references}} WHERE [[block_id]] = NEW.[[id]]) BEGIN
			DELETE FROM {{leafen_block_page_references}} WHERE [[block_id]] = NEW.[[id]];
			INSERT INTO {{leafen_block_page_references}}
				([[workspace_id]], [[source_page_id]], [[block_id]], [[source_position]], [[target_page_id]])
			SELECT [[workspace_id]], [[source_page_id]], [[block_id]], [[source_position]], [[target_page_id]]
			FROM (
				SELECT [[workspace_id]], [[source_page_id]], [[block_id]], [[source_position]], [[target_page_id]]
				FROM [[` + pageReferenceSourceView + `]] WHERE [[block_id]] = NEW.[[id]]
				UNION
				SELECT NEW.[[workspace_id]] AS [[workspace_id]], NEW.[[page_id]] AS [[source_page_id]],
					NEW.[[id]] AS [[block_id]], NEW.[[position]] AS [[source_position]], [[target_page_id]]
				FROM {{leafen_block_text_page_references}} WHERE [[block_id]] = NEW.[[id]]
			)
			GROUP BY [[block_id]], [[target_page_id]];
		END`,
	}
}

func ensureNativePageBacklinksNewBlocksSchema(app core.App) error {
	for _, statement := range newBlockBacklinksStatements() {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativePageBacklinksNewBlocksSchema(app)
}

// validateNativePageBacklinksNewBlocksSchema says the trigger is there and
// asks before it reads.
func validateNativePageBacklinksNewBlocksSchema(app core.App) error {
	held := ""
	if err := app.DB().NewQuery(`SELECT [[sql]] FROM [[sqlite_master]] WHERE [[type]] = 'trigger' AND [[name]] = '` +
		newBlockBacklinksTrigger + `'`).Row(&held); err != nil {
		return err
	}
	if !strings.Contains(held, "WHEN NEW.`type` IN ('link_to_page', 'child_page')") {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
